package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"

	"aralik/internal/arayuz"
	"aralik/internal/iletisim"
	"aralik/internal/kume"
)

// Hizmet ön yüzün çağırdığı işlemlerdir ("main.Hizmet.<Ad>"). Karar burada ya
// da internal/arayuz'dadır; ön yüz yalnız gösterir ve isteği iletir.
type Hizmet struct {
	app                      *application.App
	y                        *arayuz.Yoklayici
	kanal                    arayuz.Istemci
	servis                   arayuz.Servis
	cikis                    *arayuz.Cikis
	ayarYolu                 string
	panel                    *application.WebviewWindow
	panelHazir, pencereHazir *hazir
	pencere                  *application.WebviewWindow
	yay                      func(olay string, veri ...any)  // iki pencereye olay yollar
	yerSor                   func(ad string) (string, error) // dosyanın kaydedileceği yeri sorar
	taniBitti                func()                          // tanı dosyasının sonucu görünsün
	tepsi                    atomic.Pointer[tepsi]           // program başlayınca kurulur
	odakGitti                atomic.Int64                    // panelin odağı son kaybettiği an (Unix ms)

	mu   sync.Mutex
	ayar arayuz.Ayar
}

func (h *Hizmet) sor(sure time.Duration, i iletisim.Istek) (iletisim.Cevap, error) {
	ctx, iptal := context.WithTimeout(context.Background(), sure)
	defer iptal()
	c, err := h.kanal.Sor(ctx, i)
	if err != nil {
		return c, err
	}
	if !c.Tamam {
		return c, errors.New(c.Hata)
	}
	return c, nil
}

// degisti iki pencereye kayıtları ve ayarları yeniden okumalarını söyler.
func (h *Hizmet) degisti() {
	h.yay("siteler")
	h.y.Uyandir()
}

// tazele ekran açılmadan hemen önce durumu ve listeyi yeniler: gizliyken seyrek
// sorulur, son kullanım sırası hiç sorulmaz. Motor cevap vermezse beklemez.
func (h *Hizmet) tazele() {
	ctx, iptal := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer iptal()
	h.y.ListeyiTazele()
	if h.y.Yokla(ctx) {
		h.yay("siteler")
	}
	h.y.Uyandir()
}

// Ekran şu anki durumdur.
func (h *Hizmet) Ekran() arayuz.Ekran { return h.y.Ekran() }

// Ac Aralık'ı açar; servis çalışmıyorsa önce başlatır (Çık'tan sonra).
func (h *Hizmet) Ac() error {
	return h.y.Ac(context.Background(), func(ctx context.Context) error {
		if err := h.servis.Baslat(ctx); err != nil {
			return fmt.Errorf("servis başlatılamadı: %w", err)
		}
		return nil
	})
}

// Kapat Aralık'ı kapatır; süren açılışı iptal eder.
func (h *Hizmet) Kapat() error { return h.y.Kapat(context.Background()) }

// Siteler kayıtlı sitelerdir (kümelenmiş, son kullanıma göre sıralı).
func (h *Hizmet) Siteler() ([]arayuz.Site, error) {
	ctx, iptal := context.WithTimeout(context.Background(), 10*time.Second)
	defer iptal()
	return h.y.Siteler(ctx)
}

// Kontrol bir adresi denetler ve engelliyse öğrenir (motorun tani'si).
func (h *Hizmet) Kontrol(ad string) (iletisim.TaniSonuc, error) {
	ctx, iptal := context.WithTimeout(context.Background(), 95*time.Second)
	defer iptal()
	c, err := h.kanal.Sor(ctx, iletisim.Istek{Is: "tani", Ad: ad})
	defer h.degisti()
	switch {
	case err != nil:
		return iletisim.TaniSonuc{}, err
	case c.Tani == nil:
		return iletisim.TaniSonuc{}, errors.New(c.Hata)
	}
	return *c.Tani, nil
}

// kumesi alanın kümesini son listeden bulur.
func (h *Hizmet) kumesi(alan string) (arayuz.Site, bool) {
	for _, s := range h.y.Liste() {
		if s.Alan == alan {
			return s, true
		}
	}
	return arayuz.Site{}, false
}

// Unut sitenin bütün kayıtlarını siler.
func (h *Hizmet) Unut(alan string) error {
	s, ok := h.kumesi(alan)
	if !ok {
		return fmt.Errorf("%s listede yok", alan)
	}
	defer h.degisti()
	for _, ad := range s.Adlar {
		if _, err := h.sor(5*time.Second, iletisim.Istek{Is: "unut", Ad: ad}); err != nil {
			return err
		}
	}
	return nil
}

// HaricTut sitenin bütün alan adlarını hariç tutar ve kaydını siler (liste ve
// sayaç tutarlı kalsın; geri alınırsa site bir sonraki girişte yeniden
// öğrenilir). Geri almak için yeni eklenen adları döndürür; zaten hariç olanlar
// kullanıcının eski kararıdır, aralarında sayılmaz. Yarıda kalırsa eklediklerini
// çıkarır: adlarının yalnız bir kısmı hariç olan site bozuk açılır.
func (h *Hizmet) HaricTut(alan string) (eklenen []string, err error) {
	defer h.degisti()
	c, err := h.sor(5*time.Second, iletisim.Istek{Is: "haric"})
	if err != nil {
		return nil, err
	}
	defer func() {
		if err == nil {
			return
		}
		for _, ad := range eklenen {
			_, _ = h.sor(5*time.Second, iletisim.Istek{Is: "haric-sil", Ad: ad})
		}
		eklenen = nil
	}()
	for _, ad := range kume.Alanlar(alan) {
		if slices.Contains(c.Haricler, ad) {
			continue
		}
		eklenen = append(eklenen, ad) // cevabı kaybolan istek de yapılmış olabilir
		if _, err := h.sor(5*time.Second, iletisim.Istek{Is: "haric", Ad: ad}); err != nil {
			return eklenen, err
		}
	}
	if _, ok := h.kumesi(alan); ok {
		return eklenen, h.Unut(alan)
	}
	return eklenen, nil
}

// HaricSil adları hariç listesinden çıkarır.
func (h *Hizmet) HaricSil(adlar []string) error {
	defer h.degisti()
	for _, ad := range adlar {
		if _, err := h.sor(5*time.Second, iletisim.Istek{Is: "haric-sil", Ad: ad}); err != nil {
			return err
		}
	}
	return nil
}

// Haricler hariç tutulan sitelerdir (adları siteye toplanmış).
func (h *Hizmet) Haricler() ([]arayuz.Haric, error) {
	c, err := h.sor(5*time.Second, iletisim.Istek{Is: "haric"})
	return arayuz.HaricKumele(c.Haricler), err
}

// HepsiniSil bütün kayıtlı siteleri siler.
func (h *Hizmet) HepsiniSil() error {
	defer h.degisti()
	_, err := h.sor(5*time.Second, iletisim.Istek{Is: "unut", Ad: "-hepsi"})
	return err
}

// DNS şifreli DNS'i açar ya da kapatır.
func (h *Hizmet) DNS(sifreli bool) error {
	sec := "ag"
	if sifreli {
		sec = "sifreli"
	}
	defer h.y.Uyandir()
	_, err := h.sor(5*time.Second, iletisim.Istek{Is: "gizlilik", Ad: sec})
	return err
}

// Yayinlar motorun tanıdığı IPTV sunucularıdır.
func (h *Hizmet) Yayinlar() ([]arayuz.YayinSunucu, error) {
	c, err := h.sor(5*time.Second, iletisim.Istek{Is: "iptv"})
	return arayuz.Yayinlar(c.Yayinlar), err
}

// IPTVYaz engelli yayınların açılmasını açar ya da kapatır.
func (h *Hizmet) IPTVYaz(acik bool) error {
	sec := "kapali"
	if acik {
		sec = "acik"
	}
	defer h.y.Uyandir()
	_, err := h.sor(5*time.Second, iletisim.Istek{Is: "iptv", Ad: sec})
	return err
}

// Baslangic "Bilgisayarla birlikte başlat" açık mı.
func (h *Hizmet) Baslangic() (bool, error) {
	c, err := h.sor(5*time.Second, iletisim.Istek{Is: "baslangic"})
	return c.Metin == "acik", err
}

// BaslangicYaz "Bilgisayarla birlikte başlat"ı değiştirir.
func (h *Hizmet) BaslangicYaz(acik bool) error {
	defer h.degisti()
	sec := "kapali"
	if acik {
		sec = "acik"
	}
	_, err := h.sor(5*time.Second, iletisim.Istek{Is: "baslangic", Ad: sec})
	return err
}

// Ayar arayüz ayarlarıdır.
func (h *Hizmet) Ayar() arayuz.Ayar {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ayar
}

// AyarYaz tema ve dili saklar; iki pencere ve simge menüsü de güncellenir.
func (h *Hizmet) AyarYaz(a arayuz.Ayar) error {
	h.mu.Lock()
	a.Pencere, a.IlkAcilis = h.ayar.Pencere, h.ayar.IlkAcilis
	h.ayar = a
	h.mu.Unlock()
	h.app.Event.Emit("ayar", a)
	h.zeminiYenile()
	if t := h.tepsi.Load(); t != nil {
		t.guncelle(h.y.Ekran(), a.Dil)
	}
	return arayuz.AyarYaz(h.ayarYolu, a)
}

// HatTesti hattın engelini bilinen sitelerle dener; sonuç tanı dosyasına da girer.
func (h *Hizmet) HatTesti() ([]iletisim.HatSonucu, error) {
	c, err := h.sor(95*time.Second, iletisim.Istek{Is: "hat-testi"})
	return c.Hat, err
}

// TaniKaydet tanı dosyasını kullanıcının seçtiği yere yazar; vazgeçilirse "".
func (h *Hizmet) TaniKaydet(siteler bool) (string, error) {
	i := iletisim.Istek{Is: "tani-dosyasi"}
	if siteler {
		i.Ad = "siteler"
	}
	c, err := h.sor(10*time.Second, i)
	if err != nil {
		return "", err
	}
	defer h.taniBitti()
	yol, err := h.yerSor("aralik-tani-" + time.Now().Format("20060102-1504") + ".txt")
	if err != nil {
		if strings.Contains(err.Error(), vazgecildi) {
			return "", nil
		}
		return "", err
	}
	if err := os.WriteFile(yol, []byte(c.Metin), 0o600); err != nil {
		return "", err
	}
	return yol, nil
}

// vazgecildi kaydetme penceresi kapatılınca Wails'in döndürdüğü hatadır (dışa
// açık bir değişkeni yok).
const vazgecildi = "cancelled by user"

// kayitYeri Windows'un "Farklı Kaydet" penceresini açar.
func (h *Hizmet) kayitYeri(ad string) (string, error) {
	return h.app.Dialog.SaveFile().
		SetFilename(ad).
		SetDirectory(kayitKlasoru(masaustu, belgeler, os.UserHomeDir)).
		AddFilter("Metin", "*.txt").
		PromptForSingleSelection()
}

// sonucuGoster: kaydetme penceresi odağı alınca panel gizlenir, yeniden açılır.
func (h *Hizmet) sonucuGoster() {
	if !h.pencere.IsVisible() {
		h.paneliAc()
	}
}

// Masaüstü ve Belgeler OneDrive'a taşınmış olabilir: yerleri Windows'a sorulur.
func masaustu() (string, error) { return windows.KnownFolderPath(windows.FOLDERID_Desktop, 0) }
func belgeler() (string, error) { return windows.KnownFolderPath(windows.FOLDERID_Documents, 0) }

// kayitKlasoru kaydetme penceresinin açılacağı klasördür: adaylardan var olan
// ilki. Olmayan klasör verilirse pencere hiç açılmıyor, klasör verilmezse
// kullanıcının yazamadığı program klasöründe açılıyor.
func kayitKlasoru(adaylar ...func() (string, error)) string {
	for _, bul := range adaylar {
		yol, err := bul()
		if err != nil {
			continue
		}
		if b, err := os.Stat(yol); err == nil && b.IsDir() {
			return yol
		}
	}
	return ""
}

// TamPencere tam pencereyi açar, paneli kapatır; sekme boş değilse o sekmede
// ("ayarlar:iptv" gibi bir sayfa da olabilir).
func (h *Hizmet) TamPencere(sekme string) {
	h.panel.Hide()
	h.pencereyiAc()
	if sekme != "" {
		h.app.Event.Emit("pencere-git", sekme)
	}
}

// PaneleDon tam pencereyi gizler, paneli simgenin yanında açar.
func (h *Hizmet) PaneleDon() {
	h.pencereYeriniSakla()
	h.pencere.Hide()
	h.paneliAc()
}

// PaneliKapat paneli gizler (Esc).
func (h *Hizmet) PaneliKapat() { h.panel.Hide() }

// Cik motoru durdurur ve arayüzü kapatır.
func (h *Hizmet) Cik() error {
	if h.pencere.IsVisible() {
		h.pencereYeriniSakla()
	}
	return h.cikis.Cik(context.Background())
}

// gorunur panel ya da pencere açık mı (yoklama aralığı için).
func (h *Hizmet) gorunur() bool { return h.panel.IsVisible() || h.pencere.IsVisible() }

// kapan Çık'ın sonudur: hata varsa ekran 4 sn söyler, sonra program biter.
func (h *Hizmet) kapan(err error) {
	if err != nil {
		h.paneliAc()
		h.app.Event.Emit("cikis-hatasi", err.Error())
		time.Sleep(4 * time.Second)
	}
	h.app.Quit()
}
