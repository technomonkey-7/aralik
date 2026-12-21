package beyin

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
	"aralik/internal/yollar"
	"aralik/internal/yontem"
)

// Deneme süreleri: cevap beklenen testlerde uzun (yük altında, -race ve paralel
// paketlerle bile cevap kaçmasın; hızlı cevap bunu beklemez), bütün denemelerin
// sessiz kalması beklenen testlerde kısa.
const (
	uzunSure = 2 * time.Second
	kisaSure = 500 * time.Millisecond
)

// ---- yardımcılar ----

type sahteSaat struct {
	mu sync.Mutex
	an time.Time
}

func (s *sahteSaat) Simdi() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.an
}

func (s *sahteSaat) Ilerle(d time.Duration) {
	s.mu.Lock()
	s.an = s.an.Add(d)
	s.mu.Unlock()
}

// cevirme kayitci'nin gördüğü tek bir bağlantı kurma isteğidir.
type cevirme struct {
	adres   string
	zaman   time.Time
	an      time.Duration // kayıtçının kuruluşundan beri
	ilkYazi int           // ilk Write'ın boyu: tam ClientHello = doğrudan, 2 = bol:2 ...
}

// kayitci bir Cevirici'yi sarar: istekleri, ilk yazı boylarını ve açık
// bağlantı sayısını tutar.
type kayitci struct {
	ic     yollar.Cevirici
	basla  time.Time
	oncesi func() // her Cevir'in başında çağrılır (nil olabilir)

	mu         sync.Mutex
	cevirmeler []cevirme
	adSorulan  []string // IP olmayan adresler: sistem DNS'i gerektirirdi
	acik       int
}

func yeniKayitci(ic yollar.Cevirici) *kayitci { return &kayitci{ic: ic, basla: time.Now()} }

func (k *kayitci) Cevir(ctx context.Context, ag, adres string) (net.Conn, error) {
	if k.oncesi != nil {
		k.oncesi()
	}
	k.mu.Lock()
	if _, err := netip.ParseAddrPort(adres); err != nil {
		k.adSorulan = append(k.adSorulan, adres)
	}
	i := len(k.cevirmeler)
	simdi := time.Now()
	k.cevirmeler = append(k.cevirmeler, cevirme{adres: adres, zaman: simdi, an: simdi.Sub(k.basla)})
	k.mu.Unlock()
	c, err := k.ic(ctx, ag, adres)
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	k.acik++
	k.mu.Unlock()
	return &izliBaglanti{Conn: c, k: k, i: i}, nil
}

func (k *kayitci) liste() []cevirme {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]cevirme(nil), k.cevirmeler...)
}

type izliBaglanti struct {
	net.Conn
	k    *kayitci
	i    int
	once sync.Once
}

func (c *izliBaglanti) Write(p []byte) (int, error) {
	c.k.mu.Lock()
	if c.k.cevirmeler[c.i].ilkYazi == 0 {
		c.k.cevirmeler[c.i].ilkYazi = len(p)
	}
	c.k.mu.Unlock()
	return c.Conn.Write(p)
}

func (c *izliBaglanti) Close() error {
	c.once.Do(func() {
		c.k.mu.Lock()
		c.k.acik--
		c.k.mu.Unlock()
	})
	return c.Conn.Close()
}

// tekIP şifreli DNS'in yalnız ilk adresi verdiği durumu taklit eder.
type tekIP struct{ s *sansurcu.Sansurcu }

func (t tekIP) Ad() string { return "tek-ip" }
func (t tekIP) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	a, err := t.s.Coz(ctx, ad)
	if len(a) > 1 {
		a = a[:1]
	}
	return a, err
}

// sayanCozucu sorgu sayısını tutar.
type sayanCozucu struct {
	ic interface {
		Coz(context.Context, string) ([]netip.Addr, error)
	}
	n atomic.Int32
}

func (s *sayanCozucu) Ad() string { return "sayan" }
func (s *sayanCozucu) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	s.n.Add(1)
	return s.ic.Coz(ctx, ad)
}

type ortam struct {
	s    *sansurcu.Sansurcu
	k    *kayitci
	b    *Beyin
	d    *hafiza.Depo
	saat *sahteSaat
	ag   atomic.Pointer[string]
	kok  *x509.CertPool
}

func (o *ortam) agYap(ad string) { o.ag.Store(&ad) }

func kur(t *testing.T, kural sansurcu.Kural, bekle time.Duration) *ortam {
	t.Helper()
	o := &ortam{s: sansurcu.Yeni(t, kural), saat: &sahteSaat{an: time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC)}}
	o.kok = o.s.Kok()
	o.k = yeniKayitci(o.s.Cevir)
	d, err := hafiza.Ac(filepath.Join(geciciKlasor(t), "hafiza.json"))
	if err != nil {
		t.Fatal(err)
	}
	o.d = d
	o.agYap("ev")
	o.b = &Beyin{
		T:     &teshis.Teshisci{Cevir: o.k.Cevir, Sifreli: o.s, Kok: o.s.Kok(), ZararsizAd: "zararsiz.test", Sure: uzunSure},
		D:     d,
		Ag:    func() string { return *o.ag.Load() },
		Saat:  o.saat.Simdi,
		Bekle: bekle,
	}
	t.Cleanup(func() {
		o.b.Bitir()
		o.k.mu.Lock()
		defer o.k.mu.Unlock()
		if len(o.k.adSorulan) > 0 {
			t.Errorf("beyin ad ile bağlanmaya çalıştı (sistem DNS'i): %q", o.k.adSorulan)
		}
	})
	return o
}

// geciciKlasor t.TempDir gibidir ama silmeyi bir süre yeniden dener: Windows'ta
// virüs tarayıcısı yeni yazılmış dosyaları kısa süre tutabiliyor. Silinemezse
// testi düşürmez, yalnız not düşer.
func geciciKlasor(t *testing.T) string {
	t.Helper()
	k, err := os.MkdirTemp("", "beyin-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		var err error
		for bitis := time.Now().Add(3 * time.Second); time.Now().Before(bitis); time.Sleep(50 * time.Millisecond) {
			if err = os.RemoveAll(k); err == nil {
				return
			}
		}
		t.Logf("geçici klasör silinemedi (yok sayıldı): %v", err)
	})
	return k
}

// hatOgret bir yöntemi hat bilgisine n başarı olarak işler.
func (o *ortam) hatOgret(t *testing.T, tur, kimlik string, n int) {
	t.Helper()
	for range n {
		if err := o.d.HatEkle(*o.ag.Load(), tur, kimlik, true, 20*time.Millisecond, o.saat.Simdi()); err != nil {
			t.Fatal(err)
		}
	}
}

// vekilBaglanti, bir vekilin yaptığı gibi istemcinin ilk yazısını
// (ClientHello) alıp Bagla'ya verir, sonra dönen bağlantıyı kullanır.
type vekilBaglanti struct {
	ctx   context.Context
	b     *Beyin
	ad    string
	basla time.Time

	mu     sync.Mutex
	c      net.Conn
	kayit  int
	karar  Karar
	err    error
	sure   time.Duration
	kapali bool
}

func (v *vekilBaglanti) Write(p []byte) (int, error) {
	v.mu.Lock()
	c := v.c
	v.mu.Unlock()
	if c != nil {
		return c.Write(p)
	}
	c, k, err := v.b.Bagla(v.ctx, v.ad, 443, p)
	v.mu.Lock()
	defer v.mu.Unlock()
	v.kayit, v.karar, v.err, v.sure = len(p), k, err, time.Since(v.basla)
	if err != nil {
		return 0, err
	}
	if v.kapali {
		c.Close()
		return 0, net.ErrClosed
	}
	v.c = c
	return len(p), nil
}

func (v *vekilBaglanti) Read(p []byte) (int, error) {
	v.mu.Lock()
	c := v.c
	v.mu.Unlock()
	if c == nil {
		return 0, net.ErrClosed
	}
	return c.Read(p)
}

func (v *vekilBaglanti) Close() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.kapali = true
	if v.c != nil {
		return v.c.Close()
	}
	return nil
}

func (v *vekilBaglanti) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (v *vekilBaglanti) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (v *vekilBaglanti) SetDeadline(time.Time) error      { return nil }
func (v *vekilBaglanti) SetReadDeadline(time.Time) error  { return nil }
func (v *vekilBaglanti) SetWriteDeadline(time.Time) error { return nil }

type acilis struct {
	basla time.Time // Bagla'nın çağrıldığı an (yaklaşık)
	karar Karar
	sure  time.Duration // Bagla'nın dönmesine kadar
	kayit int           // ClientHello boyu
	err   error
}

// ac ad'a, araya Bagla koyarak gerçek bir TLS el sıkışması ve HTTP isteği
// yapar. Sertifika doğrulanır: önek baytları kaybolsaydı el sıkışma bozulurdu.
func (o *ortam) ac(t *testing.T, ad string) acilis {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), 5*time.Second)
	defer iptal()
	v := &vekilBaglanti{ctx: ctx, b: o.b, ad: ad, basla: time.Now()}
	tc := tls.Client(v, &tls.Config{ServerName: ad, RootCAs: o.kok, NextProtos: []string{"http/1.1"}})
	defer tc.Close()
	err := tc.HandshakeContext(ctx)
	if err == nil {
		fmt.Fprintf(tc, "GET / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", ad)
		govde, _ := io.ReadAll(tc)
		if !strings.Contains(string(govde), "tamam") {
			err = fmt.Errorf("beklenmeyen cevap: %q", govde)
		}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.err != nil {
		err = v.err
	}
	return acilis{basla: v.basla, karar: v.karar, sure: v.sure, kayit: v.kayit, err: err}
}

func kimlikler(ys []yontem.Yontem) []string {
	s := make([]string, len(ys))
	for i, y := range ys {
		s[i] = y.Kimlik()
	}
	return s
}

// clientHello ad için gerçek bir ClientHello kaydı üretir.
func clientHello(t *testing.T, ad string) []byte {
	t.Helper()
	a, b := net.Pipe()
	bitti := make(chan struct{})
	go func() {
		defer close(bitti)
		tls.Client(a, &tls.Config{ServerName: ad}).Handshake()
	}()
	kayit, err := yollar.KayitOku(b)
	a.Close()
	b.Close()
	<-bitti
	if err != nil {
		t.Fatal(err)
	}
	return kayit
}

var engel = sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: sansurcu.Superonline()}

// ---- testler ----

func TestSerbestDogrudan(t *testing.T) {
	o := kur(t, engel, 2*time.Second) // yük altında doğrudan cevap gecikse de aday başlamasın
	a := o.ac(t, "serbest.test")
	if a.err != nil {
		t.Fatal(a.err)
	}
	if a.karar.Yontem.Kimlik() != "dogrudan" || a.karar.Sebep != "doğrudan açıldı" || a.karar.Yeni {
		t.Fatalf("karar = %+v", a.karar)
	}
	c := o.k.liste()
	if len(c) != 1 || c[0].ilkYazi != a.kayit {
		t.Fatalf("sansürcü tek, bölünmemiş bağlantı görmeliydi: %+v (kayıt %d bayt)", c, a.kayit)
	}
}

func TestEngelliIlkDeneme(t *testing.T) {
	o := kur(t, engel, 700*time.Millisecond) // gerçekteki gibi: deneme süresi Bekle'den uzun
	// Kazanan belirlenimli olsun: yük altında sonradan başlayan bir aday önce
	// cevap alabilir; bu sunucu bol:1 ve bol:3'ü RST ile keser.
	ip := o.s.Adresler("yeni.yasak.test")[0]
	o.s.SunucuKusuru(netip.PrefixFrom(ip, 32), func(p [][]byte) bool {
		return len(p) > 1 && (len(p[0]) == 1 || len(p[0]) == 3)
	})
	o.hatOgret(t, "sni-sessiz", "bol:2", 5)
	a := o.ac(t, "yeni.yasak.test")
	if a.err != nil {
		t.Fatal(a.err)
	}
	if a.sure >= time.Second {
		t.Fatalf("1 sn içinde açılmalıydı: %v", a.sure)
	}
	if a.karar.Yontem.Kimlik() != "bol:2" || a.karar.Sebep != "bilinmeyen site; bol:2 yarışı kazandı" || !a.karar.Yeni {
		t.Fatalf("karar = %+v", a.karar)
	}
	c := o.k.liste()
	if len(c) < 2 || c[0].ilkYazi != a.kayit || c[1].ilkYazi != 2 {
		t.Fatalf("önce doğrudan, sonra bol:2 beklenirdi: %+v", c)
	}
	if c[1].an < 650*time.Millisecond {
		t.Fatalf("aday Bekle dolmadan başladı: %v", c[1].an)
	}
}

// TestBosaBeklemez: çalışan deneme kalmayınca sıradaki aday Bekle'yi beklemez
// (ör. RST hemen gelir).
func TestBosaBeklemez(t *testing.T) {
	o := kur(t, sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "rst", Yakala: sansurcu.Superonline()}, 3*time.Second)
	a := o.ac(t, "yasak.test")
	if a.err != nil {
		t.Fatal(a.err)
	}
	if a.karar.Yontem.Kimlik() != "bol:2" {
		t.Fatalf("karar = %+v", a.karar)
	}
	if a.sure > 1500*time.Millisecond {
		t.Fatalf("doğrudan RST yiyince aday Bekle'yi (3 sn) beklemeden başlamalıydı: %v", a.sure)
	}
}

func TestKayitliSite(t *testing.T) {
	o := kur(t, engel, 700*time.Millisecond)
	// İlk bağlantı: site bilinmiyor, yarış var.
	if a := o.ac(t, "yasak.test"); a.err != nil || a.karar.Yontem.Kimlik() != "bol:2" {
		t.Fatalf("ilk bağlantı: %+v", a)
	}
	// Öğrenme (Görev 8) siteyi yazmış olsun.
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: "yasak.test", Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
		t.Fatal(err)
	}
	once := len(o.k.liste())
	a := o.ac(t, "yasak.test")
	if a.err != nil {
		t.Fatal(a.err)
	}
	if a.karar.Sebep != "kayıtlı yöntem: bol:2" || a.karar.Yeni {
		t.Fatalf("karar = %+v", a.karar)
	}
	c := o.k.liste()[once:]
	if len(c) != 1 || c[0].ilkYazi != 2 {
		t.Fatalf("ikinci bağlantıda tek deneme, kayıtlı bol:2 beklenirdi: %+v", c)
	}
	if gecikme := c[0].zaman.Sub(a.basla); gecikme > 350*time.Millisecond {
		t.Fatalf("kayıtlı yöntem hemen başlamalıydı, yarış beklemesi olmamalı: %v sonra başladı", gecikme)
	}
	o.b.Bitir()
	if s := o.d.Hat("ev", "sni-sessiz")["bol:2"]; s == nil || s.Basari < 1 {
		t.Fatalf("bilinen sitede kazanan hat bilgisine işlenmeliydi: %+v", s)
	}
}

func TestBilinmeyenSiteHafizayaYazmaz(t *testing.T) {
	o := kur(t, engel, 50*time.Millisecond)
	if a := o.ac(t, "yasak.test"); a.err != nil {
		t.Fatal(a.err)
	}
	o.b.Bitir()
	if s := o.d.Siteler("ev"); len(s) != 0 {
		t.Fatalf("canlı yarış site yazmamalı: %+v", s)
	}
	for _, tur := range teshis.Turler() {
		if h := o.d.Hat("ev", string(tur)); len(h) != 0 {
			t.Fatalf("bilinmeyen sitede hat bilgisi yazılmamalı: %s %+v", tur, h)
		}
	}
}

func TestKusurluSunucu(t *testing.T) {
	o := kur(t, engel, 50*time.Millisecond)
	ip := o.s.Adresler("yasak.test")[0]
	// archive.ph gibi: 1 bayta RST veren sunucu.
	o.s.SunucuKusuru(netip.PrefixFrom(ip, 32), func(p [][]byte) bool { return len(p) > 1 && len(p[0]) == 1 })
	o.hatOgret(t, "sni-sessiz", "bol:1", 10) // kusur bilinmeseydi ilk aday bu olurdu
	if got := kimlikler(o.b.Adaylar("ev", "yasak.test", ip, "")); got[0] != "bol:1" {
		t.Fatalf("hazırlık: kusursuz önekte bol:1 önde olmalı: %v", got)
	}
	if err := o.d.KusurYaz("ev", ip, "bol:1"); err != nil {
		t.Fatal(err)
	}
	got := kimlikler(o.b.Adaylar("ev", "yasak.test", ip, ""))
	if fmt.Sprint(got) != "[bol:2 bol:3]" {
		t.Fatalf("kusurlu önekte adaylar = %v", got)
	}
	baska := netip.MustParseAddr("10.250.0.1")
	if got := kimlikler(o.b.Adaylar("ev", "yasak.test", baska, "")); !contains(got, "bol:1") {
		t.Fatalf("başka önekte bol:1 aday olmalı: %v", got)
	}
	a := o.ac(t, "yasak.test")
	if a.err != nil {
		t.Fatal(a.err)
	}
	for _, c := range o.k.liste() {
		if c.ilkYazi == 1 {
			t.Fatalf("kusurlu yöntem denendi: %+v", o.k.liste())
		}
	}
}

func contains(s []string, x string) bool {
	for _, v := range s {
		if v == x {
			return true
		}
	}
	return false
}

func TestAgDegisti(t *testing.T) {
	o := kur(t, engel, 50*time.Millisecond)
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: "yasak.test", Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
		t.Fatal(err)
	}
	o.hatOgret(t, "sni-sessiz", "bol:1,40", 10)
	ip := o.s.Adresler("yasak.test")[0]

	o.agYap("telefon")
	if got := kimlikler(o.b.Adaylar("telefon", "yasak.test", ip, "")); fmt.Sprint(got) != "[bol:2 bol:1 bol:3]" {
		t.Fatalf("yeni ağda eski hat bilgisi kullanıldı: %v", got)
	}
	a := o.ac(t, "yasak.test")
	if a.err != nil {
		t.Fatal(a.err)
	}
	if !strings.HasPrefix(a.karar.Sebep, "bilinmeyen site") {
		t.Fatalf("yeni ağda site bilinmiyor sayılmalı: %+v", a.karar)
	}
	if c := o.k.liste(); c[0].ilkYazi != a.kayit {
		t.Fatalf("yeni ağda ilk deneme doğrudan olmalı: %+v", c)
	}

	o.agYap("ev")
	once := len(o.k.liste())
	a = o.ac(t, "yasak.test")
	if a.err != nil || a.karar.Sebep != "kayıtlı yöntem: bol:2" {
		t.Fatalf("eski ağa dönünce kayıt kullanılmalı: %+v", a)
	}
	if c := o.k.liste()[once]; c.ilkYazi != 2 {
		t.Fatalf("eski ağda ilk deneme bol:2 olmalı: %+v", c)
	}
}

func TestTunelSonCare(t *testing.T) {
	// Sansürcü adı her parçada görüyor: hiçbir bölme geçmez.
	hepsiniGorur := sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz"}

	t.Run("tünel yok", func(t *testing.T) {
		t.Parallel()
		o := kur(t, hepsiniGorur, 50*time.Millisecond)
		o.b.T.Sure = kisaSure
		a := o.ac(t, "yasak.test")
		if a.err == nil || a.err.Error() != "hiçbir yol açmadı; tünel kurulu değil" {
			t.Fatalf("hata = %v", a.err)
		}
		if a.karar.Sebep != "hiçbir yol açmadı; tünel kurulu değil" {
			t.Fatalf("sebep = %q", a.karar.Sebep)
		}
	})
	t.Run("tünel en son", func(t *testing.T) {
		t.Parallel()
		o := kur(t, hepsiniGorur, 50*time.Millisecond)
		o.b.T.Sure = kisaSure // tünel denemesi bunun iki katını bekler
		cikis := sansurcu.Yeni(t, sansurcu.Kural{})
		o.kok = cikis.Kok()
		acikIken := -1
		tk := yeniKayitci(cikis.Cevir)
		tk.oncesi = func() {
			o.k.mu.Lock()
			acikIken = o.k.acik
			o.k.mu.Unlock()
		}
		o.b.Tunel = tk.Cevir
		a := o.ac(t, "yasak.test")
		if a.err != nil {
			t.Fatal(a.err)
		}
		if a.karar.Yontem.Tasima != "tunel" || a.karar.Sebep != "hiçbir yol açmadı; tünelden açıldı" || !a.karar.Yeni {
			t.Fatalf("karar = %+v", a.karar)
		}
		if n := len(o.k.liste()); n != 4 {
			t.Fatalf("tünelden önce doğrudan ve 3 aday denenmeliydi: %d", n)
		}
		if acikIken != 0 {
			t.Fatalf("tünel, diğer denemeler bitmeden başladı (açık %d)", acikIken)
		}
	})
	t.Run("aday açarsa tünel yok", func(t *testing.T) {
		t.Parallel()
		o := kur(t, engel, 50*time.Millisecond)
		tk := yeniKayitci(o.s.Cevir)
		o.b.Tunel = tk.Cevir
		if a := o.ac(t, "yasak.test"); a.err != nil || a.karar.Yontem.Kimlik() != "bol:2" {
			t.Fatalf("%+v", a)
		}
		if n := len(tk.liste()); n != 0 {
			t.Fatalf("tünel gereksiz yere denendi: %d", n)
		}
	})
}

func TestKardesYolu(t *testing.T) {
	const ad = "oauth2.googleapis.com"
	o := kur(t, sansurcu.Kural{Yasak: []string{ad}, Tepki: "ip"}, 50*time.Millisecond)
	o.b.T.Sifreli = tekIP{o.s}
	o.hatOgret(t, "ip", "kardes", 5)
	for _, ad := range []string{"x.googleapis.com", "y.googleapis.com", "z.googleapis.com"} {
		o.d.Dogrula("ev", "kardes", ad)
	}
	if got := kimlikler(o.b.Adaylar("ev", "baska.test", netip.MustParseAddr("10.0.0.1"), "")); contains(got, "kardes") {
		t.Fatalf("kardeşi olmayan ad için kardes aday olmamalı: %v", got)
	}
	a := o.ac(t, ad)
	if a.err != nil {
		t.Fatal(a.err)
	}
	if a.karar.Yontem.Kimlik() != "kardes" {
		t.Fatalf("karar = %+v", a.karar)
	}
	hedef := netip.AddrPortFrom(o.s.Adresler("www.googleapis.com")[0], 443).String()
	var gordu bool
	for _, c := range o.k.liste() {
		gordu = gordu || c.adres == hedef
	}
	if !gordu {
		t.Fatalf("kardeş adresin IP'sine bağlanılmadı: %+v", o.k.liste())
	}
}

func TestAdaylar(t *testing.T) {
	o := kur(t, sansurcu.Kural{}, 50*time.Millisecond)
	ip := netip.MustParseAddr("10.1.2.3")
	if got := kimlikler(o.b.Adaylar("ev", "a.test", ip, "")); fmt.Sprint(got) != "[bol:2 bol:1 bol:3]" {
		t.Fatalf("boş hat: %v", got)
	}
	o.hatOgret(t, "sni-rst", "bol:3", 5)
	o.hatOgret(t, "sni-rst", "tunel", 50)
	o.hatOgret(t, "sni-rst", "dogrudan", 50)
	o.hatOgret(t, "sni-rst", "gecersiz;;", 50)
	o.hatOgret(t, "sni-sessiz", "sni:0", 3)
	if got := kimlikler(o.b.Adaylar("ev", "a.test", ip, "sni-rst")); fmt.Sprint(got) != "[bol:3 bol:2 bol:1]" {
		t.Fatalf("sni-rst: %v", got)
	}
	// sni:0 temel üçlüden değil: 3 farklı sitede doğrulanmadan aday olmaz.
	if got := kimlikler(o.b.Adaylar("ev", "a.test", ip, "")); fmt.Sprint(got) != "[bol:3 bol:2 bol:1]" {
		t.Fatalf("doğrulanmamış sni:0 ile birleşik: %v", got)
	}
	for _, ad := range []string{"x.test", "y.test", "z.test"} {
		o.d.Dogrula("ev", "sni:0", ad)
	}
	if got := kimlikler(o.b.Adaylar("ev", "a.test", ip, "")); fmt.Sprint(got) != "[bol:3 sni:0 bol:2]" {
		t.Fatalf("birleşik: %v", got)
	}
}

func TestIPOnbellek(t *testing.T) {
	o := kur(t, sansurcu.Kural{}, 50*time.Millisecond)
	say := &sayanCozucu{ic: o.s}
	o.b.T.Sifreli = say
	kayit := clientHello(t, "a.test")
	bagla := func() {
		t.Helper()
		c, _, err := o.b.Bagla(context.Background(), "a.test", 443, kayit)
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
	bagla()
	bagla()
	if n := say.n.Load(); n != 1 {
		t.Fatalf("5 dk içinde tek sorgu beklenirdi: %d", n)
	}
	o.saat.Ilerle(6 * time.Minute)
	bagla()
	if n := say.n.Load(); n != 2 {
		t.Fatalf("süresi dolunca yeniden sorulmalı: %d", n)
	}
}

func TestTLSDegil(t *testing.T) {
	o := kur(t, sansurcu.Kural{}, 50*time.Millisecond)
	_, _, err := o.b.Bagla(context.Background(), "a.test", 443, []byte("GET / HTTP/1.1\r\n\r\n"))
	if !errors.Is(err, yollar.ErrTLSDegil) {
		t.Fatalf("hata = %v", err)
	}
	if n := len(o.k.liste()); n != 0 {
		t.Fatalf("bağlantı kurulmamalıydı: %d", n)
	}
}

func TestSizintiYok(t *testing.T) {
	o := kur(t, engel, 10*time.Millisecond)
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: "kayitli.yasak.test", Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
		t.Fatal(err)
	}
	adlar := []string{"yasak.test", "serbest.test", "kayitli.yasak.test", "baska.yasak.test"}
	kayitlar := map[string][]byte{}
	for _, ad := range adlar {
		kayitlar[ad] = clientHello(t, ad)
	}
	runtime.GC()
	baslangic := runtime.NumGoroutine()

	var wg sync.WaitGroup
	var hata atomic.Value
	for w := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 20 {
				ad := adlar[(w+i)%len(adlar)]
				c, _, err := o.b.Bagla(context.Background(), ad, 443, kayitlar[ad])
				if err != nil {
					hata.Store(fmt.Errorf("%s: %w", ad, err))
					return
				}
				c.Close()
			}
		}()
	}
	wg.Wait()
	if e := hata.Load(); e != nil {
		t.Fatal(e)
	}
	o.b.Bitir()
	son := 0
	for bitis := time.Now().Add(2 * time.Second); time.Now().Before(bitis); time.Sleep(20 * time.Millisecond) {
		if son = runtime.NumGoroutine(); son <= baslangic+5 {
			break
		}
	}
	if son > baslangic+5 {
		buf := make([]byte, 1<<16)
		n := runtime.Stack(buf, true)
		t.Fatalf("goroutine sızıntısı: başta %d, sonda %d\n%s", baslangic, son, buf[:n])
	}
	o.k.mu.Lock()
	defer o.k.mu.Unlock()
	if o.k.acik != 0 {
		t.Fatalf("kapatılmamış bağlantı: %d", o.k.acik)
	}
}
