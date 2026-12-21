package arayuz

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"sync"
	"time"

	"aralik/internal/iletisim"
	"aralik/internal/motor"
)

const (
	acilisSuresi  = 20 * time.Second // "Açılıyor" bu sürede bitmezse "Açılamadı"
	sorSuresi     = 2 * time.Second  // tek durum sorusu
	cevapsizSinir = 3                // art arda bu kadar cevapsızlık: servis yok sayılır
)

// aralik motorun ne sıklıkla yoklanacağıdır: ekran açıkken 1, gizliyken 5 sn.
func aralik(gorunur bool) time.Duration {
	if gorunur {
		return time.Second
	}
	return 5 * time.Second
}

// Yoklayici motorun durumunu izler ve ekranın durumunu çıkarır. Yöntemleri
// eşzamanlı çağrılabilir.
type Yoklayici struct {
	Kanal        Istemci
	AcilisSuresi time.Duration    // 0: 20 sn
	Saat         func() time.Time // nil: time.Now

	mu        sync.Mutex
	son       motor.Durum
	kanalHata string // servis-yok, izin-yok
	cevapsiz  int
	acilis    time.Time // "Açılıyor" başladı; sıfırsa açılmıyor
	acNo      int       // her Ac ve Kapat artırır: geç gelen açılış cevabı yok sayılır
	acIptal   context.CancelFunc
	kapaniyor bool // "kapat" dendi, servisin kanalının açılması bekleniyor
	elle      bool // kullanıcı bu arada açtı ya da kapattı
	oturum    bool // oturumun açıldığı motora bildirildi (ya da bildiriliyor)
	hamSayi   int  // listenin alındığı andaki motor ad sayısı; -1 hiç alınmadı
	listeVar  bool
	liste     []Site
	duyurulan []Site // pencerelere en son bildirilen liste
	uyan      chan struct{}
}

func (y *Yoklayici) simdi() time.Time {
	if y.Saat != nil {
		return y.Saat()
	}
	return time.Now()
}

func (y *Yoklayici) sure() time.Duration {
	if y.AcilisSuresi > 0 {
		return y.AcilisSuresi
	}
	return acilisSuresi
}

// kanalHatasi hatanın ekrandaki karşılığıdır; "" geçici bir cevapsızlıktır.
func kanalHatasi(err error) string {
	switch {
	case errors.Is(err, iletisim.ErrServisYok):
		return "servis-yok"
	case errors.Is(err, fs.ErrPermission):
		return "izin-yok"
	}
	return ""
}

// hataYaz kanal hatasını işler; y.mu tutulurken çağrılır.
func (y *Yoklayici) hataYaz(err error) {
	if k := kanalHatasi(err); k != "" {
		y.kanalHata, y.cevapsiz = k, 0
		return
	}
	if y.cevapsiz++; y.cevapsiz >= cevapsizSinir {
		y.kanalHata = "servis-yok"
	}
}

// durumYaz motorun cevabını işler; y.mu tutulurken çağrılır.
func (y *Yoklayici) durumYaz(d motor.Durum) {
	y.son, y.kanalHata, y.cevapsiz = d, "", 0
	if !y.acilis.IsZero() && (d.Hal == motor.Calisiyor || d.Hal == motor.VPNBekliyor) {
		y.acilis = time.Time{}
	}
}

// Yokla motora bir kez durumunu sorar; ad sayısı değiştiyse ya da istendiyse
// (ListeyiTazele) listeyi de alır. Listenin son bildirilenden farklı olup
// olmadığını döndürür.
func (y *Yoklayici) Yokla(ctx context.Context) (listeDegisti bool) {
	sctx, iptal := context.WithTimeout(ctx, sorSuresi)
	c, err := y.Kanal.Sor(sctx, iletisim.Istek{Is: "durum"})
	iptal()
	y.mu.Lock()
	if err != nil || c.Durum == nil {
		if err == nil {
			err = errors.New(c.Hata)
		}
		y.hataYaz(err)
		y.mu.Unlock()
		return false
	}
	y.durumYaz(*c.Durum)
	yenile := !y.listeVar || c.Durum.Site != y.hamSayi
	y.mu.Unlock()
	if yenile {
		if _, err := y.Siteler(ctx); err != nil {
			return false
		}
	}
	y.mu.Lock()
	defer y.mu.Unlock()
	if yenile {
		y.hamSayi = c.Durum.Site
	}
	// Listeyi bildirim üzerine pencereler de alır. Onların aldığında zamanların
	// ilerlemiş olması yeni bir bildirim sayılmaz, yoksa döngü hiç bitmez.
	ayni := ayniKayit
	if yenile {
		ayni = ayniSite
	}
	if slices.EqualFunc(y.duyurulan, y.liste, ayni) {
		return false
	}
	y.duyurulan = y.liste
	return true
}

func ayniKayit(a, b Site) bool {
	return a.Alan == b.Alan && slices.Equal(a.Adlar, b.Adlar) && a.Tur == b.Tur && a.Yontem == b.Yontem && a.BuAgda == b.BuAgda
}

func ayniSite(a, b Site) bool {
	return ayniKayit(a, b) && a.SonKullanim.Equal(b.SonKullanim) && a.Dogrulandi.Equal(b.Dogrulandi)
}

// ListeyiTazele sonraki yoklamanın listeyi yeniden almasını ister. Son
// kullanım sırası ad sayısı değişmeden değişir; ekran açılırken çağrılır.
func (y *Yoklayici) ListeyiTazele() {
	y.mu.Lock()
	y.listeVar = false
	y.mu.Unlock()
}

// Ekran şu anki ekran durumudur.
func (y *Yoklayici) Ekran() Ekran {
	y.mu.Lock()
	defer y.mu.Unlock()
	d := y.son
	e := Ekran{GizliDNS: d.GizliDNS, IPTV: d.IPTV, Yayin: d.Yayin, YayinEngelli: d.YayinEngelli, Surum: d.Surum}
	switch {
	case y.kapaniyor:
		e.Hal = "kapali"
	case !y.acilis.IsZero() && y.kanalHata != "izin-yok" && y.simdi().Sub(y.acilis) < y.sure():
		e.Hal = "aciliyor" // servis yeni başlıyorsa kanal bir süre yoktur
	case y.kanalHata != "":
		e.Hal = y.kanalHata
	case !y.acilis.IsZero():
		e.Hal, e.Kod = "hata", "zaman-asimi"
	case d.Hal == motor.Calisiyor:
		e.Hal = "acik"
	case d.Hal == motor.VPNBekliyor:
		e.Hal, e.VPN = "vpn", d.VPN
	case d.Hal == motor.Hata && d.Kod == "ag-yok":
		e.Hal = "ag-yok"
	case d.Hal == motor.Hata:
		e.Hal, e.Kod = "hata", d.Kod
	case d.Hal == motor.Duraklatildi:
		e.Hal = "kapali"
	default:
		e.Hal = "aciliyor" // motor başladı ama kartı daha açmadı (açılış, çökmeden dönüş)
	}
	if e.Hal == "acik" || e.Hal == "vpn" {
		e.Sayi = len(y.liste)
	}
	return e
}

// acilisBasla ekrana "Açılıyor" dedirtir ve süren açılışı iptal eder.
func (y *Yoklayici) acilisBasla(ctx context.Context) (no int, actx context.Context, iptal context.CancelFunc) {
	y.mu.Lock()
	y.acNo++
	no = y.acNo
	if y.acIptal != nil {
		y.acIptal()
	}
	y.acilis = y.simdi()
	if y.acilis.IsZero() {
		y.acilis = time.Unix(1, 0)
	}
	actx, iptal = context.WithTimeout(ctx, y.sure())
	y.acIptal, y.kapaniyor = iptal, false
	y.mu.Unlock()
	y.Uyandir()
	return no, actx, iptal
}

// acilisBitti bu arada başka bir açma ya da kapama olmadıysa "Açılıyor"u bitirir.
func (y *Yoklayici) acilisBitti(no int) {
	y.mu.Lock()
	if y.acNo == no {
		y.acilis, y.acIptal = time.Time{}, nil
	}
	y.mu.Unlock()
	y.Uyandir()
}

// sorBekle sorar; servis yeni başladığı için kanalı daha yoksa açılmasını
// ctx bitene dek bekler.
func (y *Yoklayici) sorBekle(ctx context.Context, i iletisim.Istek) (iletisim.Cevap, error) {
	for {
		c, err := y.Kanal.Sor(ctx, i)
		if !errors.Is(err, iletisim.ErrServisYok) {
			return c, err
		}
		select {
		case <-ctx.Done():
			return c, err
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Basla arayüz açılınca çağrılır. Windows oturumu açıldıysa servisi ayakta
// tutar ve motora haber verir: açık mı kapalı mı olacağına "Bilgisayarla
// birlikte başlat" ayarı karar verir. Bu bir kez yapılır; kullanıcı arayüzü
// Windows'tan önce açtıysa geç gelir ve o arada kendisi açıp kapattıysa
// atlanır. Kullanıcı elle açtıysa ve servis duruyorsa (Çık'tan sonra) Aralık'ı
// açar.
func (y *Yoklayici) Basla(ctx context.Context, s Servis, oturum bool) error {
	if !oturum {
		if c, err := s.Calisiyor(); err != nil || c {
			return err
		}
		return y.Ac(ctx, s.Baslat)
	}
	y.mu.Lock()
	atla := y.oturum || y.elle
	y.oturum = true
	y.mu.Unlock()
	if atla {
		return nil
	}
	no, actx, iptal := y.acilisBasla(ctx)
	defer iptal()
	defer y.acilisBitti(no)
	if err := s.Baslat(actx); err != nil {
		return err
	}
	c, err := y.sorBekle(actx, iletisim.Istek{Is: "oturum-acildi"})
	if err != nil {
		return err
	}
	y.mu.Lock()
	if y.acNo == no && c.Durum != nil {
		y.durumYaz(*c.Durum)
	}
	y.mu.Unlock()
	if !c.Tamam {
		return errors.New(c.Hata)
	}
	return nil
}

// Ac Aralık'ı açar. Cevap gelene dek (en çok 20 sn) ekran "Açılıyor" der;
// Kapat açılışı iptal eder. once (nil olabilir) motora sormadan önce yapılır:
// servis duruyorsa onu başlatmak.
func (y *Yoklayici) Ac(ctx context.Context, once func(context.Context) error) error {
	y.mu.Lock()
	y.elle = true
	y.mu.Unlock()
	no, actx, iptal := y.acilisBasla(ctx)
	defer iptal()
	sor := y.Kanal.Sor
	if once != nil {
		if err := once(actx); err != nil {
			y.acilisBitti(no)
			return err
		}
		sor = y.sorBekle
	}
	c, err := sor(actx, iletisim.Istek{Is: "surdur"})
	y.mu.Lock()
	defer y.mu.Unlock()
	if y.acNo != no {
		return nil // bu arada kapatıldı
	}
	y.acIptal = nil
	switch {
	case err != nil:
		if kanalHatasi(err) != "" {
			y.acilis = time.Time{}
			y.hataYaz(err)
		}
		return err
	case c.Durum != nil:
		y.durumYaz(*c.Durum)
		if c.Durum.Hal != motor.Duraklatildi {
			y.acilis = time.Time{}
		}
	}
	if !c.Tamam {
		return errors.New(c.Hata)
	}
	return nil
}

// Kapat Aralık'ı kapatır (duraklatır); süren açılışı iptal eder. Açılış servisi
// başlatmış olabilir: o zaman kanalının açılması beklenir, yoksa motor kalkınca
// Aralık açılırdı.
func (y *Yoklayici) Kapat(ctx context.Context) error {
	ctx, iptal := context.WithTimeout(ctx, y.sure())
	defer iptal()
	sor := y.Kanal.Sor
	y.mu.Lock()
	y.elle = true
	y.acNo++
	no := y.acNo
	y.acilis = time.Time{}
	if y.acIptal != nil {
		y.acIptal()
		y.kapaniyor = true
		sor = y.sorBekle
	}
	y.acIptal = iptal
	y.mu.Unlock()
	y.Uyandir()
	defer y.Uyandir()
	c, err := sor(ctx, iletisim.Istek{Is: "duraklat"})
	y.mu.Lock()
	defer y.mu.Unlock()
	if y.acNo != no {
		return nil // bu arada yeniden açıldı
	}
	y.acIptal, y.kapaniyor = nil, false
	if err != nil {
		y.hataYaz(err)
		return err
	}
	if c.Durum != nil {
		y.durumYaz(*c.Durum)
	}
	if !c.Tamam {
		return errors.New(c.Hata)
	}
	return nil
}

// Siteler motordan listeyi alır, kümeler ve saklar.
func (y *Yoklayici) Siteler(ctx context.Context) ([]Site, error) {
	c, err := y.Kanal.Sor(ctx, iletisim.Istek{Is: "liste"})
	if err != nil {
		return nil, err
	}
	if !c.Tamam {
		return nil, errors.New(c.Hata)
	}
	l := siteler(c.Siteler)
	y.mu.Lock()
	y.liste, y.listeVar = l, true
	y.mu.Unlock()
	return slices.Clone(l), nil
}

// Liste en son alınan listedir (motora sormaz).
func (y *Yoklayici) Liste() []Site {
	y.mu.Lock()
	defer y.mu.Unlock()
	return slices.Clone(y.liste)
}

// Uyandir yoklama döngüsünü beklemeden bir tur attırır.
func (y *Yoklayici) Uyandir() {
	y.mu.Lock()
	if y.uyan == nil {
		y.uyan = make(chan struct{}, 1)
	}
	u := y.uyan
	y.mu.Unlock()
	select {
	case u <- struct{}{}:
	default:
	}
}

// Dongu ctx bitene dek motoru yoklar. Ekran değişince yayinla, liste
// değişince sitelerDegisti çağrılır. Ekran açıkken 1, gizliyken 5 sn bekler.
func (y *Yoklayici) Dongu(ctx context.Context, gorunur func() bool, yayinla func(Ekran), sitelerDegisti func()) {
	y.Uyandir()
	var onceki Ekran
	ilk := true
	for {
		degisti := y.Yokla(ctx)
		if e := y.Ekran(); ilk || e != onceki {
			onceki, ilk = e, false
			yayinla(e)
		}
		if degisti && sitelerDegisti != nil {
			sitelerDegisti()
		}
		y.mu.Lock()
		u := y.uyan
		y.mu.Unlock()
		t := time.NewTimer(aralik(gorunur()))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-u:
		case <-t.C:
		}
		t.Stop()
	}
}
