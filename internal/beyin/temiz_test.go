package beyin

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
	"aralik/internal/yollar"
)

// sniSayar bir Cevirici'den geçen el sıkışmaları ada göre sayar.
type sniSayar struct {
	ic yollar.Cevirici
	mu sync.Mutex
	n  map[string]int
}

func (s *sniSayar) Cevir(ctx context.Context, ag, adres string) (net.Conn, error) {
	c, err := s.ic(ctx, ag, adres)
	if err != nil {
		return nil, err
	}
	return &sniSayan{Conn: c, s: s}, nil
}

func (s *sniSayar) say(ad string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n[ad]
}

type sniSayan struct {
	net.Conn
	s    *sniSayar
	once sync.Once
}

func (c *sniSayan) Write(p []byte) (int, error) {
	c.once.Do(func() {
		if ad, _, _, ok := yollar.SNI(p); ok {
			c.s.mu.Lock()
			c.s.n[ad]++
			c.s.mu.Unlock()
		}
	})
	return c.Conn.Write(p)
}

func (o *ortam) sniSay() *sniSayar {
	s := &sniSayar{ic: o.k.Cevir, n: map[string]int{}}
	o.b.T.Cevir = s.Cevir
	return s
}

// sina ad'ı arka planda sınatır ve bitmesini bekler.
func (o *ortam) sina(ad string) {
	o.b.SinaArkada(ad)
	o.b.arka.Wait()
}

func TestTemizOlur(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	if o.b.Temiz("serbest.test") {
		t.Fatal("sınanmamış ad temiz sayılmamalı")
	}
	o.sina("Serbest.test.")
	if !o.b.Temiz("serbest.test") || !o.b.Temiz("SERBEST.test.") {
		t.Fatal("doğrudan açılan ad temiz olmalı")
	}
	if o.b.Temiz("alt.serbest.test") {
		t.Fatal("temizlik alt ada geçmez")
	}
	o.b.TemizSil("Serbest.test")
	if o.b.Temiz("serbest.test") {
		t.Fatal("TemizSil silmeliydi")
	}
	o.sina("serbest.test") // silinen ad soğuma beklemeden yeniden sınanır
	if !o.b.Temiz("serbest.test") {
		t.Fatal("yeniden sınanınca temiz olmalı")
	}
	hafizaBos(t, o)
}

// uyariVeren el sıkışmaya TLS uyarısıyla cevap veren sunucudur.
func uyariVeren(context.Context, string, string) (net.Conn, error) {
	a, b := net.Pipe()
	go func() {
		defer b.Close()
		if _, err := yollar.KayitOku(b); err == nil {
			b.Write([]byte{0x15, 3, 3, 0, 2, 2, 40})
		}
	}()
	return a, nil
}

func TestTemizCevapVerenler(t *testing.T) {
	t.Parallel()
	t.Run("bozuk-sertifika", func(t *testing.T) {
		t.Parallel()
		o := ogrenOrtami(t, engel)
		o.b.T.Kok = x509.NewCertPool()
		o.sina("serbest.test")
		if !o.b.Temiz("serbest.test") {
			t.Fatal("sertifikası bozuk ama engelsiz site temiz olmalı")
		}
	})
	t.Run("alarm", func(t *testing.T) {
		t.Parallel()
		o := ogrenOrtami(t, engel)
		o.b.T.Cevir = uyariVeren
		o.sina("serbest.test")
		if !o.b.Temiz("serbest.test") {
			t.Fatal("el sıkışmayı reddeden ama engelsiz site temiz olmalı")
		}
	})
}

func TestTemizDiskeYazilmaz(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	klasor := geciciKlasor(t)
	yol := filepath.Join(klasor, "hafiza.json")
	d, err := hafiza.Ac(yol)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Kapat() })
	o.b.D = d
	if err := d.SiteYaz("ev", hafiza.Site{Ad: "yasak.test", Yontem: "bol:2", Tur: "sni-sessiz", Dogrulandi: o.saat.Simdi()}); err != nil {
		t.Fatal(err)
	}
	o.b.Bitir()
	once, err := os.ReadFile(yol)
	if err != nil {
		t.Fatal(err)
	}
	o.sina("serbest.test")
	o.b.Bitir()
	if !o.b.Temiz("serbest.test") {
		t.Fatal("hazırlık: temiz olmalıydı")
	}
	sonra, err := os.ReadFile(yol)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(once, sonra) {
		t.Fatalf("hafıza dosyası değişti\nönce: %s\nsonra: %s", once, sonra)
	}
	dosyalar, err := os.ReadDir(klasor)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range dosyalar {
		if b, _ := os.ReadFile(filepath.Join(klasor, f.Name())); strings.Contains(string(b), "serbest") {
			t.Fatalf("temiz ad diske yazıldı: %s", f.Name())
		}
	}
}

func TestTemizAgAyri(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	o.sina("serbest.test")
	o.agYap("telefon")
	if o.b.Temiz("serbest.test") {
		t.Fatal("başka ağın temiz kaydı kullanılmamalı")
	}
	o.agYap("ev")
	if !o.b.Temiz("serbest.test") {
		t.Fatal("eski ağa dönünce kayıt durmalı")
	}
}

// Sınama sürerken ağ değişirse sonuç hiçbir ağa yazılmaz.
func TestSinarkenAgDegisti(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	c := &kapiCozucu{ic: o.s, birak: make(chan struct{})}
	o.b.T.Sifreli = c
	o.b.SinaArkada("serbest.test")
	bekle(t, func() bool { suren, _, _ := c.say(); return suren == 1 })
	o.agYap("telefon")
	close(c.birak)
	o.b.arka.Wait()
	if o.b.Temiz("serbest.test") {
		t.Fatal("eski ağdaki sınama yeni ağa yazılmamalı")
	}
	o.agYap("ev")
	if o.b.Temiz("serbest.test") {
		t.Fatal("yarıda ağı değişen sınama geçersizdir")
	}
}

func TestTemiz24Saat(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	s := o.sniSay()
	o.sina("serbest.test")
	o.saat.Ilerle(24*time.Hour - time.Second)
	if !o.b.Temiz("serbest.test") {
		t.Fatal("24 saat dolmadan düşmemeli")
	}
	o.saat.Ilerle(time.Second)
	if o.b.Temiz("serbest.test") {
		t.Fatal("24 saat dolunca düşmeli")
	}
	o.sina("serbest.test")
	if !o.b.Temiz("serbest.test") || s.say("serbest.test") != 2 {
		t.Fatalf("süresi dolan ad yeniden sınanmalı: %d el sıkışma", s.say("serbest.test"))
	}
}

func TestTemizSinir(t *testing.T) {
	t.Parallel()
	b := &Beyin{}
	an := time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC)
	b.Saat = func() time.Time { return an }
	for i := range temizEnCok + 2 {
		b.temizEkle("", fmt.Sprintf("s%d.test", i))
		an = an.Add(time.Second)
	}
	if n := len(b.temiz); n != temizEnCok {
		t.Fatalf("%d kayıt; en çok %d olmalı", n, temizEnCok)
	}
	for i, beklenen := range map[int]bool{0: false, 1: false, 2: true, temizEnCok + 1: true} {
		if b.Temiz(fmt.Sprintf("s%d.test", i)) != beklenen {
			t.Fatalf("s%d temiz mi: %v beklenirdi (en eski düşer)", i, beklenen)
		}
	}
}

func TestEngelliTemizOlmaz(t *testing.T) {
	t.Parallel()
	for tepki, tur := range map[string]teshis.Tur{
		"sessiz": teshis.SNISessiz, "rst": teshis.SNIRST, "sahte-sertifika": teshis.SahteSertifika, "ip": teshis.IPEngeli,
	} {
		t.Run(tepki, func(t *testing.T) {
			t.Parallel()
			o := ogrenOrtami(t, sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: tepki, Yakala: sansurcu.Superonline()})
			o.sina("yasak.test")
			if o.b.Temiz("yasak.test") {
				t.Fatal("engelli site temiz sayıldı")
			}
			if s, ok := o.d.Site("ev", "yasak.test"); !ok || s.Tur != string(tur) {
				t.Fatalf("engelli site öğrenilmeliydi: %+v", s)
			}
		})
	}
}

// Temizken engellenen site öğrenilince temizden düşer; kayıt silinse de geri gelmez.
func TestSiteYazilincaDuser(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, sansurcu.Kural{})
	o.sina("yasak.test")
	o.sina("elle.test")
	if !o.b.Temiz("yasak.test") || !o.b.Temiz("elle.test") {
		t.Fatal("hazırlık: temiz olmalıydı")
	}
	o.s.KuralDegis(engel)
	if _, site, err := o.b.Ogren(context.Background(), "yasak.test"); err != nil || site == nil {
		t.Fatalf("öğrenilemedi: %+v %v", site, err)
	}
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: "elle.test", Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
		t.Fatal(err)
	}
	if o.b.Temiz("elle.test") {
		t.Fatal("kayıtlıyken temiz sayıldı")
	}
	for _, ad := range []string{"yasak.test", "elle.test"} {
		if err := o.d.SiteSil("ev", ad); err != nil {
			t.Fatal(err)
		}
		if o.b.Temiz(ad) {
			t.Fatalf("%s kaydı silinince eski temiz kaydı geri geldi", ad)
		}
	}
}

func dnsEngelli(t *testing.T, adlar ...string) *ortam {
	t.Helper()
	o := ogrenOrtami(t, sansurcu.Kural{})
	for _, ad := range adlar {
		o.s.Zehirle(ad, netip.MustParseAddr("195.175.254.2"))
	}
	o.b.T.Duz = o.s.DuzCozucu()
	return o
}

// Yalnız DNS'i engelli site listeye girer ama doğru adresle doğrudan açıldığı
// için karttan geçmesi gerekmez.
func TestSinaDNSEngelli(t *testing.T) {
	t.Parallel()
	o := dnsEngelli(t, "zehirli.test")
	o.sina("zehirli.test")
	if s, ok := o.d.Site("ev", "zehirli.test"); !ok || s.Yontem != "dogrudan" || s.Tur != "dns" {
		t.Fatalf("site = %+v", s)
	}
	if !o.b.Temiz("zehirli.test") || !o.b.DNSEngelli("zehirli.test") {
		t.Fatalf("temiz %v, DNS engelli %v", o.b.Temiz("zehirli.test"), o.b.DNSEngelli("zehirli.test"))
	}
	o.sina("serbest.test")
	if !o.b.Temiz("serbest.test") || o.b.DNSEngelli("serbest.test") {
		t.Fatal("engelsiz site DNS engelli sayıldı")
	}
}

// Her teşhis, öğrenilen kayıtla ya da öğrenilememe nedeniyle bildirilir.
func TestSinandiBildirir(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	type olay struct {
		son  teshis.Sonuc
		site *hafiza.Site
		err  error
	}
	var mu sync.Mutex
	olaylar := map[string]olay{}
	o.b.Sinandi = func(son teshis.Sonuc, site *hafiza.Site, err error) {
		mu.Lock()
		olaylar[son.Ad] = olay{son, site, err}
		mu.Unlock()
	}
	o.sina("serbest.test")
	o.sina("yasak.test")
	o.s.Kapat("olu.test")
	_, _, _ = o.b.Ogren(context.Background(), "olu.test")
	mu.Lock()
	defer mu.Unlock()
	if e := olaylar["serbest.test"]; e.son.Tur != teshis.Acik || e.site != nil || len(e.son.Kanit) == 0 {
		t.Errorf("serbest.test: %+v", e)
	}
	if e := olaylar["yasak.test"]; e.son.Tur != teshis.SNISessiz || e.site == nil || e.site.Yontem != "bol:2" {
		t.Errorf("yasak.test: %+v", e)
	}
	if e := olaylar["olu.test"]; e.son.Tur != teshis.SiteKapali || e.site != nil {
		t.Errorf("olu.test: %+v", e)
	}
}

// Motor yeniden başlayınca ve 24 saatte bir yeniden bakılır: operatör SNI
// engeli de eklemiş olabilir.
func TestDNSEngelliYenidenSinanir(t *testing.T) {
	t.Parallel()
	o := dnsEngelli(t, "zehirli.test")
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: "zehirli.test", Yontem: "dogrudan", Tur: "dns", Dogrulandi: o.saat.Simdi()}); err != nil {
		t.Fatal(err)
	}
	if o.b.DNSEngelli("zehirli.test") {
		t.Fatal("bu çalışmada hiç bakılmamış site karttan çıkarıldı")
	}
	o.sina("zehirli.test")
	if !o.b.DNSEngelli("zehirli.test") {
		t.Fatal("yeniden sınanmadı")
	}
	say := o.sniSay()
	o.sina("zehirli.test")
	if say.say("zehirli.test") != 0 {
		t.Fatal("az önce bakılan site yeniden sınandı")
	}
	o.saat.Ilerle(temizSuresi + time.Second)
	if o.b.DNSEngelli("zehirli.test") {
		t.Fatal("24 saat sonra hâlâ karttan çıkarılıyor")
	}
}

// Üst adı DNS engelli, kendisi engelsiz alt ad da karttan çıkar.
func TestDNSEngellininAltAdi(t *testing.T) {
	t.Parallel()
	o := dnsEngelli(t, "zehirli.test")
	o.sina("zehirli.test")
	o.sina("alt.zehirli.test")
	if !o.b.Temiz("alt.zehirli.test") {
		t.Fatal("engelsiz alt ad temiz sayılmadı")
	}
	if n := len(o.d.TumAdlar()); n != 1 {
		t.Fatalf("%d kayıt: %v", n, o.d.TumAdlar())
	}
}

// Operatör sonradan SNI engeli eklerse kayıt yeni yöntemle değişir ve site
// yeniden karttan geçer.
func TestDNSEngeliSNIyeDoner(t *testing.T) {
	t.Parallel()
	o := dnsEngelli(t, "yasak.test")
	o.sina("yasak.test")
	o.s.KuralDegis(engel)
	o.saat.Ilerle(temizSuresi + time.Second)
	if a := o.ac(t, "yasak.test"); a.err != nil {
		t.Fatalf("SNI engeli gelince site açılmadı: %v", a.err)
	}
	o.b.arka.Wait()
	s, _ := o.d.Site("ev", "yasak.test")
	if s.Yontem != "bol:2" || o.b.DNSEngelli("yasak.test") || o.b.Temiz("yasak.test") {
		t.Fatalf("site = %+v, DNS engelli %v", s, o.b.DNSEngelli("yasak.test"))
	}
}

func TestSinaTekrarsiz(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	s := o.sniSay()
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o.b.SinaArkada("serbest.test")
		}()
	}
	wg.Wait()
	o.b.arka.Wait()
	o.sina("serbest.test")
	if n := s.say("serbest.test"); n != 1 {
		t.Fatalf("50 çağrıda 1 el sıkışma beklenirdi: %d", n)
	}
	if !o.b.Temiz("serbest.test") {
		t.Fatal("temiz olmalıydı")
	}
}

// Kayıtlı site (ve alt adı) sınanmaz: onu onarım ve yeniden sınama izler.
func TestKayitliSinanmaz(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: "kayitli.test", Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
		t.Fatal(err)
	}
	for _, ad := range []string{"kayitli.test", "alt.kayitli.test", "", "10.1.2.3"} {
		o.sina(ad)
	}
	if n := len(o.k.liste()); n != 0 {
		t.Fatalf("bağlantı kurulmamalıydı: %d", n)
	}
}

// bilinmiyor ve site-kapali: ne temiz ne engelli; 10 dakika yeniden sınanmaz.
func TestSinaSogur(t *testing.T) {
	t.Parallel()
	for _, tur := range []string{"site-kapali", "bilinmiyor"} {
		t.Run(tur, func(t *testing.T) {
			t.Parallel()
			o := ogrenOrtami(t, sansurcu.Kural{})
			o.b.T.Sure = 200 * time.Millisecond // her şey sessiz; cevap beklenmiyor
			const ad = "olu.test"
			if tur == "site-kapali" {
				o.s.Kapat(ad)
			} else {
				for _, ip := range o.s.Adresler(ad) {
					o.s.Engelle(ip)
				}
			}
			say := &sayanCozucu{ic: o.s}
			o.b.T.Sifreli = say
			o.sina(ad)
			o.saat.Ilerle(10*time.Minute - time.Second)
			o.sina(ad)
			if n := say.n.Load(); n != 1 {
				t.Fatalf("10 dk dolmadan yeniden sınandı: %d", n)
			}
			if o.b.Temiz(ad) {
				t.Fatal("cevap vermeyen site temiz sayıldı")
			}
			hafizaBos(t, o)
			o.saat.Ilerle(time.Second)
			o.sina(ad)
			if n := say.n.Load(); n != 2 {
				t.Fatalf("10 dk sonra yeniden sınanmalıydı: %d", n)
			}
		})
	}
}

// 443'ü olmayan sunucu (ör. posta): başka kapıda çalıştıysa temizdir.
func TestSinaBaskaKapi(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, sansurcu.Kural{})
	o.b.T.Sure = 200 * time.Millisecond
	o.b.T.Cevir = func(ctx context.Context, ag, adres string) (net.Conn, error) {
		if strings.HasSuffix(adres, ":443") {
			return nil, &net.OpError{Op: "dial", Net: ag, Err: errors.New("bağlantı reddedildi")}
		}
		return o.k.Cevir(ctx, ag, adres)
	}
	const ad = "posta.test"
	o.sina(ad)
	if o.b.Temiz(ad) {
		t.Fatal("hiçbir kapıda çalıştığı görülmeyen site temiz sayıldı")
	}
	c, err := o.b.Ham(context.Background(), ad, netip.AddrPortFrom(netip.Addr{}, 587))
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	o.sina(ad) // Ham çalışınca soğuma beklenmez
	if !o.b.Temiz(ad) {
		t.Fatal("587'de çalışan, 443'ü olmayan sunucu temiz olmalı")
	}
	o.b.TemizSil(ad)
	// 443'e TCP kurulabiliyorsa başka kapının çalışması yetmez.
	o.b.T.Cevir = o.k.Cevir
	o.s.Kapat(ad)
	o.sina(ad)
	if o.b.Temiz(ad) {
		t.Fatal("443'te cevap vermeyen site temiz sayıldı")
	}
}

// kapiCozucu birak kapanana kadar bekletir ve aynı anda kaç sorgu olduğunu tutar.
type kapiCozucu struct {
	ic interface {
		Coz(context.Context, string) ([]netip.Addr, error)
	}
	birak chan struct{}

	mu                  sync.Mutex
	suren, enCok, hepsi int
}

func (k *kapiCozucu) Ad() string { return "kapi" }
func (k *kapiCozucu) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	k.mu.Lock()
	k.suren++
	k.hepsi++
	k.enCok = max(k.enCok, k.suren)
	k.mu.Unlock()
	defer func() {
		k.mu.Lock()
		k.suren--
		k.mu.Unlock()
	}()
	select {
	case <-k.birak:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return k.ic.Coz(ctx, ad)
}

func (k *kapiCozucu) say() (suren, enCok, toplam int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.suren, k.enCok, k.hepsi
}

// bekle koşul doğru olana kadar bekler; 10 sn'de olmazsa testi düşürür.
func bekle(t *testing.T, kosul func() bool) {
	t.Helper()
	for bitis := time.Now().Add(10 * time.Second); !kosul(); time.Sleep(time.Millisecond) {
		if time.Now().After(bitis) {
			t.Fatal("beklenen durum oluşmadı")
		}
	}
}

// Aynı anda en çok 4 sınama, kuyrukta en çok 256 ad.
func TestSinaSinir(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, sansurcu.Kural{})
	o.b.T.Sure = time.Minute // kapı açılana kadar kimse zaman aşımına uğramasın
	c := &kapiCozucu{ic: kopukCozucu{}, birak: make(chan struct{})}
	o.b.T.Sifreli = c
	for i := range 4 {
		o.b.SinaArkada(fmt.Sprintf("s%d.test", i))
	}
	bekle(t, func() bool { suren, _, _ := c.say(); return suren == 4 })
	for i := range 400 {
		o.b.SinaArkada(fmt.Sprintf("s%d.test", i))
	}
	close(c.birak)
	o.b.arka.Wait()
	if _, enCok, toplam := c.say(); enCok != 4 || toplam != 4+256 {
		t.Fatalf("aynı anda %d (4 beklenirdi), toplam %d (260 beklenirdi)", enCok, toplam)
	}
	o.sina("sonraki.test")
	if _, _, toplam := c.say(); toplam != 4+256+1 {
		t.Fatalf("kuyruk boşalınca yeni ad alınmalı: %d", toplam)
	}
}

// Durdur süren ve bekleyen sınamaları keser; sızıntı kalmaz.
func TestSinaDurdur(t *testing.T) {
	o := kur(t, engel, 50*time.Millisecond)
	o.b.T.Sure = 20 * time.Second
	runtime.GC()
	baslangic := runtime.NumGoroutine()
	for i := range 20 {
		ad := fmt.Sprintf("olu%d.test", i)
		o.s.Kapat(ad)
		o.b.SinaArkada(ad)
	}
	bekle(t, func() bool { return len(o.k.liste()) >= 4 })
	basla := time.Now()
	o.b.Durdur()
	if gecen := time.Since(basla); gecen > 5*time.Second {
		t.Fatalf("Durdur sınamaları kesmeliydi: %v", gecen)
	}
	once := len(o.k.liste())
	o.b.SinaArkada("serbest.test")
	o.b.Bitir()
	if n := len(o.k.liste()); n != once || o.b.Temiz("serbest.test") {
		t.Fatal("Durdur'dan sonra sınama başlamamalı")
	}
	bekle(t, func() bool { return runtime.NumGoroutine() <= baslangic+5 })
}
