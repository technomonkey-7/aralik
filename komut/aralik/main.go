// aralik: motor servisini yönetir; servis yokken teşhis, öğrenme ve yerel
// vekil işlerini kendisi yapar.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"aralik/internal/anlat"
	"aralik/internal/beyin"
	"aralik/internal/hafiza"
	"aralik/internal/iletisim"
	"aralik/internal/islem"
	"aralik/internal/motor"
	"aralik/internal/vekil"
)

const kullanim = `Kullanım: aralik [-yerel] [-veri klasör] <komut> [seçenekler]

  durum                       motor çalışıyor mu, kaç site açık tutuluyor
  duraklat | surdur           sanal kartı kapatır | yeniden açar
  tani <ad>                   engelin türünü bulur, açan yolu öğrenir
  ekle <ad> [örnek-ad]        adı (alt adlarıyla) listeye ekler; teşhis örnek adla yapılır
  liste                       bu ağda öğrenilenler
  unut <ad> | -hepsi          öğrenilenleri bütün ağlardan siler
  haric [<ad> | -sil <ad>]    hiç dokunulmayacak siteler
  gizlilik [dns sifreli|ag]   sağlayıcının ne gördüğü; DNS'i şifreli ya da ağın DNS'i yapar
  hat-testi                   engelli olduğu bilinen sitelerle hattın engelini dener
  iptv [ac|kapat]             engelli IPTV yayınlarını (Xtream) açar ya da onlara dokunmaz
  tara <dosya> [-json] [-ogrenme=false] [-sistem] [-es 8]
                              dosyadaki adları dener (satır başına bir ad, # yorum);
                              -sistem: sıradan bir program gibi, motoru sınamak için
  vekil [-adres 127.0.0.1:1090] [-pac]
                              engelli siteleri açan yerel vekil (Ctrl+C ile kapanır);
                              -pac: çalıştığı sürece Windows'u bu vekile yönlendirir
  pac kaldir                  çökmeden kalmış yönlendirmeyi temizler

Motor servisi çalışıyorsa işlemleri o yapar; -yerel bu kullanıcının kendi
hafızasıyla, servisi kullanmadan çalışır.
`

// servisSor isteği motor servisine yollar; testler taklit eder.
var servisSor = iletisim.Sor

func main() {
	os.Exit(calistir(os.Args[1:], os.Stdout, os.Stderr))
}

func varsayilanVeri() string {
	// Kullanıcıya özel klasör: engelli sitelerin listesi kişiseldir, başka hesaplar okuyamamalı.
	if p, err := os.UserCacheDir(); err == nil {
		return filepath.Join(p, "Aralik")
	}
	return "aralik-veri"
}

func calistir(arg []string, cik, hata io.Writer) int {
	genel := flag.NewFlagSet("aralik", flag.ContinueOnError)
	genel.SetOutput(hata)
	genel.Usage = func() { fmt.Fprint(hata, kullanim) }
	veri := genel.String("veri", varsayilanVeri(), "hafıza klasörü")
	yerel := genel.Bool("yerel", false, "servisi kullanma")
	if genel.Parse(arg) != nil {
		return 2
	}
	if genel.NArg() == 0 {
		genel.Usage()
		return 2
	}
	ctx, dur := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer dur()

	komut, kalan := genel.Arg(0), genel.Args()[1:]
	switch komut {
	case "pac":
		return pac(kalan, cik, hata)
	case "denetle": // kurulum sihirbazı çağırır
		return denetle(ctx, servisSor, kartaBak, 30*time.Second, 300*time.Millisecond)
	case "oturum-ben": // kurulum sihirbazı çağırır
		return oturumSahibiMi()
	case "oturum-sid": // kurulum sihirbazı çağırır
		s, err := oturumSID()
		if err != nil {
			fmt.Fprintln(hata, err)
			return 1
		}
		fmt.Fprintln(cik, s)
		return 0
	case "tasi": // kurulum betiği çağırır: eski hafızayı denetleyerek servisin klasörüne kopyalar
		if len(kalan) != 2 {
			fmt.Fprintln(hata, "kullanım: aralik tasi <kaynak> <hedef>")
			return 2
		}
		n, err := hafiza.Tasi(kalan[0], kalan[1])
		if err != nil {
			fmt.Fprintln(hata, err)
			return 1
		}
		fmt.Fprintf(cik, "%d site taşındı\n", n)
		return 0
	case "tara", "vekil":
		return beyinle(*veri, hata, func(b *beyin.Beyin) int {
			if komut == "tara" {
				return tara(ctx, b, kalan, cik, hata)
			}
			return vekilKos(ctx, b, kalan, cik, hata)
		})
	}
	i, ok := istek(komut, kalan)
	if !ok {
		genel.Usage()
		return 2
	}
	if !*yerel {
		c, err := servisSor(ctx, i)
		if err == nil {
			return yazdir(c, cik, hata)
		}
		if !errors.Is(err, iletisim.ErrServisYok) {
			fmt.Fprintln(hata, err)
			return 1
		}
	}
	switch i.Is {
	case "durum", "duraklat", "surdur", "hat-testi":
		fmt.Fprintln(hata, iletisim.ErrServisYok)
		return 1
	}
	return beyinle(*veri, hata, func(b *beyin.Beyin) int { return yazdir(islem.Yap(ctx, b, i), cik, hata) })
}

// istek komut satırını servisin anladığı isteğe çevirir.
func istek(komut string, a []string) (iletisim.Istek, bool) {
	i := iletisim.Istek{Is: komut}
	switch komut {
	case "durum", "duraklat", "surdur", "liste", "hat-testi":
		return i, len(a) == 0
	case "tani", "unut":
		if len(a) != 1 {
			return i, false
		}
		if i.Ad = a[0]; a[0] != "-hepsi" {
			i.Ad = adTemizle(a[0])
		}
		return i, true
	case "ekle":
		if len(a) < 1 || len(a) > 2 {
			return i, false
		}
		i.Ad = adTemizle(a[0])
		if len(a) == 2 {
			i.Ornek = adTemizle(a[1])
		}
		return i, true
	case "haric":
		switch {
		case len(a) == 0:
			return i, true
		case len(a) == 2 && a[0] == "-sil":
			return iletisim.Istek{Is: "haric-sil", Ad: adTemizle(a[1])}, true
		case len(a) == 1 && !strings.HasPrefix(a[0], "-"):
			i.Ad = adTemizle(a[0])
			return i, true
		}
	case "gizlilik":
		switch {
		case len(a) == 0:
			return i, true
		case len(a) == 2 && a[0] == "dns" && (a[1] == "sifreli" || a[1] == "ag"):
			i.Ad = a[1]
			return i, true
		}
	case "iptv":
		switch {
		case len(a) == 0:
			return i, true
		case len(a) == 1 && a[0] == "ac":
			i.Ad = "acik"
			return i, true
		case len(a) == 1 && a[0] == "kapat":
			i.Ad = "kapali"
			return i, true
		}
	}
	return i, false
}

func yazdir(c iletisim.Cevap, cik, hata io.Writer) int {
	for _, s := range c.Satirlar {
		fmt.Fprintln(cik, s)
	}
	if !c.Tamam {
		fmt.Fprintln(hata, c.Hata)
		return 1
	}
	return 0
}

// beyinle yerel hafızayı açıp f'yi çalıştırır, sonra değişiklikleri yazar.
func beyinle(veri string, hata io.Writer, f func(*beyin.Beyin) int) int {
	d, err := hafiza.Ac(filepath.Join(veri, "hafiza.json"))
	if err != nil {
		fmt.Fprintln(hata, "hafıza açılamadı:", err)
		return 1
	}
	b := motor.BeyinKur(d, &net.Dialer{})
	defer func() {
		b.Durdur()
		if err := d.Kapat(); err != nil {
			fmt.Fprintln(hata, "hafıza yazılamadı:", err)
		}
	}()
	return f(b)
}

func adTemizle(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	s, _, _ = strings.Cut(s, "/")
	s, _, _ = strings.Cut(s, ":")
	return strings.TrimSuffix(s, ".")
}

func tara(ctx context.Context, b *beyin.Beyin, arg []string, cik, hata io.Writer) int {
	f := flag.NewFlagSet("tara", flag.ContinueOnError)
	f.SetOutput(hata)
	js := f.Bool("json", false, "satır başına JSON")
	ogrenme := f.Bool("ogrenme", true, "önce teşhis edip öğren")
	es := f.Int("es", 8, "aynı anda kaç site")
	sistem := f.Bool("sistem", false, "Windows'un DNS'i ve sıradan bağlantıyla dene")
	var dosya string
	if len(arg) > 0 && !strings.HasPrefix(arg[0], "-") { // dosya adı seçeneklerden önce de gelebilir
		dosya, arg = arg[0], arg[1:]
	}
	if f.Parse(arg) != nil {
		return 2
	}
	if dosya == "" {
		dosya = f.Arg(0)
	}
	dsy, err := os.Open(dosya)
	if err != nil {
		fmt.Fprintln(hata, err)
		return 1
	}
	defer dsy.Close()
	type satir struct {
		Ad  string `json:"ad"`
		Tur string `json:"tur,omitempty"`
		islem.AcSonuc
	}
	var isler []string
	for o := bufio.NewScanner(dsy); o.Scan(); {
		s, _, _ := strings.Cut(o.Text(), "#")
		if s = adTemizle(s); s != "" {
			isler = append(isler, s)
		}
	}
	var mu sync.Mutex
	var acik int
	var wg sync.WaitGroup
	sira := make(chan struct{}, max(1, *es))
	for _, ad := range isler {
		if ctx.Err() != nil {
			break
		}
		sira <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sira; wg.Done() }()
			r := satir{Ad: ad}
			if *ogrenme && !*sistem {
				s, _, _ := b.Ogren(ctx, ad)
				r.Tur = string(s.Tur)
			}
			if *sistem {
				r.AcSonuc = islem.SistemYeni().Dene(ctx, ad)
			} else {
				r.AcSonuc = islem.AcDene(ctx, b, ad)
			}
			mu.Lock()
			defer mu.Unlock()
			if r.Acik {
				acik++
			}
			if *js {
				_ = json.NewEncoder(cik).Encode(r)
				return
			}
			durum := "AÇIK   "
			if !r.Acik {
				durum = "KAPALI "
			}
			fmt.Fprintf(cik, "%s%-40s %6d ms  %-28s %s\n", durum, ad, r.SureMs, anlat.Yontem(r.Yontem), r.Hata)
		}()
	}
	wg.Wait()
	if !*js {
		fmt.Fprintf(cik, "toplam %d, açık %d\n", len(isler), acik)
	}
	return 0
}

func vekilKos(ctx context.Context, b *beyin.Beyin, arg []string, cik, hata io.Writer) int {
	f := flag.NewFlagSet("vekil", flag.ContinueOnError)
	f.SetOutput(hata)
	adres := f.String("adres", "127.0.0.1:1090", "dinlenecek adres")
	yonlendir := f.Bool("pac", false, "çalıştığı sürece Windows vekil ayarını yap")
	if f.Parse(arg) != nil {
		return 2
	}
	adlar := b.D.TumAdlar // bütün ağların listesi: laptop başka ağa geçince boşalmasın
	go func() {           // öğrenilenleri günde bir yeniden sına; engel kalkmışsa doğrudan yola dön
		for t := time.NewTicker(time.Hour); ; {
			select {
			case <-t.C:
				b.YenidenSina(ctx)
			case <-ctx.Done():
				t.Stop()
				return
			}
		}
	}()
	go func() { // vekil çalışırken komut satırıyla eklenen ya da unutulan siteler
		for t := time.NewTicker(3 * time.Second); ; {
			select {
			case <-t.C:
				b.D.Tazele()
			case <-ctx.Done():
				t.Stop()
				return
			}
		}
	}()
	fmt.Fprintf(cik, "vekil %s, %d site\n", *adres, len(adlar()))
	var k vekil.Kancalar
	if *yonlendir {
		pctx, dur := context.WithCancel(ctx)
		var izleyen sync.WaitGroup
		var bir sync.Once
		yazdik := false
		k.Hazir = func() { // yalnız kapı bizim olduktan sonra
			yazdik = true
			izleyen.Add(1)
			go func() { defer izleyen.Done(); pacIzle(pctx, *adres, adlar, hata) }()
		}
		// Kapı bırakılmadan önce (vekil çağırır); yedek olarak çıkışta da.
		// Kapı dinlenemediyse ayar başka bir kopyanındır: dokunulmaz.
		k.Kapanirken = func() {
			bir.Do(func() {
				dur()
				izleyen.Wait() // kaldırdıktan sonra yeniden yazmasın
				if !yazdik {
					return
				}
				if err := vekil.PacKaldir(); err != nil {
					fmt.Fprintln(hata, err)
				}
			})
		}
		defer k.Kapanirken()
	}
	if err := vekil.Calistir(ctx, *adres, b, adlar, k); err != nil && ctx.Err() == nil {
		fmt.Fprintln(hata, err)
		return 1
	}
	return 0
}

// pacIzle Windows ayarını yapar ve site listesi değiştikçe tazeler (tarayıcılar betiği önbellekler).
func pacIzle(ctx context.Context, adres string, adlar func() []string, hata io.Writer) {
	son, ilk := "", true
	for {
		if s := strings.Join(adlar(), ","); ilk || s != son {
			if err := vekil.PacAyarla(adres); err != nil {
				fmt.Fprintln(hata, err)
				return
			}
			son, ilk = s, false
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func pac(arg []string, cik, hata io.Writer) int {
	if len(arg) != 1 || arg[0] != "kaldir" {
		fmt.Fprintln(hata, "kullanım: aralik pac kaldir")
		return 2
	}
	if err := vekil.PacKaldir(); err != nil {
		fmt.Fprintln(hata, err)
		return 1
	}
	fmt.Fprintln(cik, "tamam")
	return 0
}
