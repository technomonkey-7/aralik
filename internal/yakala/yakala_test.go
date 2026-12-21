package yakala

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"aralik/internal/beyin"
	"aralik/internal/dns"
	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
)

var sahte = netip.MustParseAddr("198.18.7.7")

type ortam struct {
	t   *testing.T
	s   *sansurcu.Sansurcu
	y   *Yakalayici
	ctx context.Context

	mu       sync.Mutex
	gorulen  []string
	cevrilen []string // beynin bağlandığı adresler
}

func kur(t *testing.T) *ortam {
	t.Helper()
	s := sansurcu.Yeni(t, sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: sansurcu.Superonline()})
	d, err := hafiza.Ac(filepath.Join(t.TempDir(), "hafiza.json"))
	if err != nil {
		t.Fatal(err)
	}
	o := &ortam{t: t, s: s}
	cevir := func(ctx context.Context, ag, adres string) (net.Conn, error) {
		o.mu.Lock()
		o.cevrilen = append(o.cevrilen, adres)
		o.mu.Unlock()
		return s.Cevir(ctx, ag, adres)
	}
	b := &beyin.Beyin{
		T:     &teshis.Teshisci{Cevir: cevir, Sifreli: s, Kok: s.Kok(), ZararsizAd: "zararsiz.test", Sure: 300 * time.Millisecond},
		D:     d,
		Ag:    func() string { return "ev" },
		Bekle: 50 * time.Millisecond,
	}
	t.Cleanup(func() { b.Durdur(); _ = d.Kapat() })
	o.y = &Yakalayici{B: b, Haric: d.Haric, Goruldu: func(ad string) {
		o.mu.Lock()
		o.gorulen = append(o.gorulen, ad)
		o.mu.Unlock()
	}}
	ctx, iptal := context.WithCancel(context.Background())
	t.Cleanup(iptal)
	o.ctx = ctx
	return o
}

// ac karttan gelen bir bağlantıyı taklit eder: istemci ucunu ve kabul edilip
// edilmediğini bildiren kanalı verir. TCP çifti kullanılır: yarım kapatma ve
// zaman aşımı gerçek davransın.
func (o *ortam) ac(a Akis) (net.Conn, <-chan struct{}) {
	o.t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		o.t.Fatal(err)
	}
	defer l.Close()
	ist, err := net.Dial("tcp4", l.Addr().String())
	if err != nil {
		o.t.Fatal(err)
	}
	kart, err := l.Accept()
	if err != nil {
		o.t.Fatal(err)
	}
	ist.SetDeadline(time.Now().Add(10 * time.Second))
	kabul := make(chan struct{})
	var bir sync.Once
	go o.y.TCP(o.ctx, kart, func() error { bir.Do(func() { close(kabul) }); return nil }, a)
	o.t.Cleanup(func() { ist.Close(); kart.Close() })
	return ist, kabul
}

func (o *ortam) tls(c net.Conn, ad string) error {
	return tls.Client(c, &tls.Config{ServerName: ad, RootCAs: o.s.Kok()}).Handshake()
}

func (o *ortam) gercek(ad string, kapi uint16) netip.AddrPort {
	return netip.AddrPortFrom(o.s.Adresler(ad)[0], kapi)
}

func bekle(t *testing.T, ne string, f func() bool) {
	t.Helper()
	for son := time.Now().Add(15 * time.Second); !f(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(son) {
			t.Fatal("beklenen olmadı: " + ne)
		}
	}
}

func TestSahteIPEngelli(t *testing.T) {
	o := kur(t)
	c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "www.yasak.test"})
	if err := o.tls(c, "www.yasak.test"); err != nil {
		t.Fatal(err)
	}
	// Elle eklenmeden öğrenilir.
	bekle(t, "öğrenme", func() bool { _, ok := o.y.B.D.Site("ev", "www.yasak.test"); return ok })
}

func TestDNSEngelliOgrenilir(t *testing.T) {
	// Engel yalnız DNS'te: bağlantı doğrudan açılır, site yine de listeye girer.
	// Kaydı önceki çalışmadan kalan site de ilk bağlantıda yeniden sınanır.
	for _, kayitli := range []bool{false, true} {
		o := kur(t)
		o.s.Zehirle("dns.test", netip.MustParseAddr("195.175.254.2"))
		o.y.B.T.Duz = o.s.DuzCozucu()
		if kayitli {
			if err := o.y.B.D.SiteYaz("ev", hafiza.Site{Ad: "dns.test", Yontem: "dogrudan", Tur: "dns"}); err != nil {
				t.Fatal(err)
			}
		}
		c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "dns.test"})
		if err := o.tls(c, "dns.test"); err != nil {
			t.Fatal(err)
		}
		bekle(t, "DNS engelinin öğrenilmesi", func() bool { return o.y.B.DNSEngelli("dns.test") })
	}
}

func TestBildirir(t *testing.T) {
	// Açılan, açılamayan ve ECH'li bağlantı ile aktarılan veri bildirilir.
	o := kur(t)
	olaylar := make(chan Olay, 16)
	o.y.Acildi = func(e Olay) { olaylar <- e }
	aktarim := make(chan int64, 16)
	o.y.Aktarildi = func(ad string, kapi uint16, gelen, giden int64, _ time.Duration) {
		if ad == "temiz.test" && kapi == 443 && giden > 0 {
			aktarim <- gelen
		}
	}
	al := func() Olay {
		t.Helper()
		select {
		case e := <-olaylar:
			return e
		case <-time.After(10 * time.Second):
			t.Fatal("olay gelmedi")
			return Olay{}
		}
	}
	c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "temiz.test"})
	if err := o.tls(c, "temiz.test"); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if e := al(); e.Ad != "temiz.test" || e.Kapi != 443 || e.Yol != "dogrudan" || e.Hata != nil || e.ECH {
		t.Errorf("%+v", e)
	}
	if n := <-aktarim; n == 0 {
		t.Error("gelen veri sayılmadı")
	}
	c, _ = o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "yasak.test"})
	if err := o.tls(c, "yasak.test"); err != nil {
		t.Fatal(err)
	}
	if e := al(); e.Yol != "bol:2" {
		t.Errorf("%+v", e)
	}
	c, _ = o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "gizli.test"})
	if err := o.tls(c, "cloudflare-ech.test"); err != nil {
		t.Fatal(err)
	}
	if e := al(); e.Ad != "gizli.test" || !e.ECH {
		t.Errorf("%+v", e)
	}
	o.s.Kapat("olu.test")
	c, _ = o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "olu.test"})
	_ = o.tls(c, "olu.test")
	if e := al(); e.Ad != "olu.test" || e.Hata == nil || e.Yol != "" {
		t.Errorf("%+v", e)
	}
	o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 8443), Ad: "temiz.test"})
	if e := al(); e.Kapi != 8443 || e.Yol != "düz" {
		t.Errorf("%+v", e)
	}
}

func TestGercekIPSNI(t *testing.T) {
	o := kur(t)
	c, _ := o.ac(Akis{Hedef: o.gercek("yasak.test", 443)})
	if err := o.tls(c, "yasak.test"); err != nil {
		t.Fatal(err)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if !slices.Contains(o.gorulen, "yasak.test") {
		t.Fatalf("görülen adlar: %v", o.gorulen)
	}
}

func TestAyniIPTemizSite(t *testing.T) {
	o := kur(t)
	uc := o.gercek("yasak.test", 443) // temiz site engelli sitenin adresini paylaşıyor
	c, _ := o.ac(Akis{Hedef: uc})
	if err := o.tls(c, "temiz.test"); err != nil {
		t.Fatal(err)
	}
	o.mu.Lock()
	ilk := o.cevrilen[0]
	o.mu.Unlock()
	if ilk != uc.String() {
		t.Fatalf("istemcinin seçtiği adres yerine %s denendi", ilk)
	}
	bekle(t, "temiz sayılma", func() bool { return o.y.B.Temiz("temiz.test") })
	if _, ok := o.y.B.D.Site("ev", "temiz.test"); ok {
		t.Fatal("temiz site hafızaya yazıldı")
	}
}

func TestECHDisAd(t *testing.T) {
	o := kur(t)
	// Gerçek ad şifreli; dış ad başka bir sunucunun adı. Bağlantı asıl adrese gitmeli.
	uc := o.gercek("gizli.test", 443)
	c, _ := o.ac(Akis{Hedef: uc})
	if err := o.tls(c, "cloudflare-ech.test"); err != nil {
		t.Fatal(err)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cevrilen[0] != uc.String() {
		t.Fatalf("ilk denenen adres %s, beklenen %s", o.cevrilen[0], uc)
	}
}

func TestECHAdiAcigaCikmaz(t *testing.T) {
	// Tarayıcı asıl adı şifreledi (ECH): motor onu kendi el sıkışmasında açık yollamamalı.
	o := kur(t)
	var mu sync.Mutex
	var gorulen []string
	o.s.Dinle(func(sni string) { mu.Lock(); gorulen = append(gorulen, sni); mu.Unlock() })
	c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "gizli.test"})
	if err := o.tls(c, "cloudflare-ech.test"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond) // sınama olsaydı bu sürede başlardı
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(gorulen, "gizli.test") {
		t.Fatalf("gizlenen ad hatta göründü: %v", gorulen)
	}
	// ECH kullanmayan program aynı siteye girince engel olabilir: ad temiz sayılmaz.
	if o.y.B.Temiz("gizli.test") {
		t.Fatal("ad ECH'li bağlantıya bakılarak temiz sayıldı")
	}
}

func TestCokKayitliAcilis(t *testing.T) {
	// Bazı istemciler ClientHello'yu birkaç TLS kaydına böler.
	o := kur(t)
	for _, ad := range []string{"temiz.test", "yasak.test"} {
		c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: ad})
		if err := o.tls(&bolen{Conn: c}, ad); err != nil {
			t.Fatalf("%s: %v", ad, err)
		}
	}
}

// bolen ilk TLS kaydını üç kayda böler.
type bolen struct {
	net.Conn
	bitti bool
}

func (b *bolen) Write(p []byte) (int, error) {
	if b.bitti || len(p) < 100 {
		return b.Conn.Write(p)
	}
	b.bitti = true
	var out []byte
	govde := p[5:]
	for _, n := range []int{30, 50, len(govde) - 80} {
		out = append(out, p[0], p[1], p[2], byte(n>>8), byte(n))
		out, govde = append(out, govde[:n]...), govde[n:]
	}
	_, err := b.Conn.Write(out)
	return len(p), err
}

func TestTLSDegil443(t *testing.T) {
	o := kur(t)
	o.s.HamSunucu("ikili.test", "")
	for _, a := range []Akis{{Hedef: o.gercek("ikili.test", 443)}, {Hedef: netip.AddrPortFrom(sahte, 443), Ad: "ikili.test"}} {
		c, _ := o.ac(a)
		ham := "\x00\x01\x02 ikili protokol"
		io.WriteString(c, ham)
		b := make([]byte, len(ham))
		if _, err := io.ReadFull(c, b); err != nil || string(b) != ham {
			t.Fatalf("%+v: %q, %v", a, b, err)
		}
	}
}

func TestSunucuOnceKonusur(t *testing.T) {
	o := kur(t)
	o.s.HamSunucu("posta.test", "220 merhaba\r\n")
	c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "posta.test"})
	r := bufio.NewReader(c)
	if s, err := r.ReadString('\n'); err != nil || s != "220 merhaba\r\n" {
		t.Fatalf("%q, %v", s, err)
	}
	io.WriteString(c, "EHLO\n")
	if s, err := r.ReadString('\n'); err != nil || s != "EHLO\n" {
		t.Fatalf("%q, %v", s, err)
	}
}

func TestGecKonusanTLS(t *testing.T) {
	// Tarayıcı bağlantıyı önden açıp el sıkışmaya sonra başlayabilir; engelli site yine açılmalı.
	o := kur(t)
	c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "yasak.test"})
	time.Sleep(ilkSoz + 300*time.Millisecond)
	if err := o.tls(c, "yasak.test"); err != nil {
		t.Fatal(err)
	}
}

func TestGecKonusanBaskaProtokol(t *testing.T) {
	// İstemci geç konuşur ve TLS değildir; sunucunun ilk cevabı istemciyi dinlemeyi kesmemeli.
	o := kur(t)
	o.s.HamSunucu("ikili.test", "")
	c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "ikili.test"})
	time.Sleep(ilkSoz + 300*time.Millisecond)
	r := bufio.NewReader(c)
	for i := range 5 {
		fmt.Fprintf(c, "satır %d\n", i)
		if s, err := r.ReadString('\n'); err != nil || s != fmt.Sprintf("satır %d\n", i) {
			t.Fatalf("%d: %q, %v", i, s, err)
		}
	}
}

func TestKapaliKapi(t *testing.T) {
	o := kur(t)
	o.s.KapaliKapi("temiz.test", 8443)
	c, kabul := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 8443), Ad: "temiz.test"})
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("veri beklenmezdi")
	}
	select {
	case <-kabul:
		t.Fatal("kapalı kapıda bağlantı kabul edildi")
	default:
	}
}

func TestBaskaKapi(t *testing.T) {
	o := kur(t)
	o.s.HamSunucu("oyun.test", "selam")
	c, kabul := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 5222), Ad: "oyun.test"})
	b := make([]byte, 5)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "selam" {
		t.Fatalf("%q, %v", b, err)
	}
	<-kabul
	o.acigaCikmadi("oyun.test")
}

// acigaCikmadi beynin ada kendiliğinden TLS bağlantısı açmadığını denetler: ad
// sağlayıcıya görünmeyen bir yoldan (SSH, posta, UDP) kullanılmış olabilir,
// sınama onu açık SNI ile gösterirdi.
func (o *ortam) acigaCikmadi(ad string) {
	o.t.Helper()
	time.Sleep(500 * time.Millisecond)
	o.mu.Lock()
	defer o.mu.Unlock()
	if slices.Contains(o.cevrilen, o.gercek(ad, 443).String()) {
		o.t.Fatalf("%s adı sınamayla açığa çıktı: %v", ad, o.cevrilen)
	}
}

func TestHaricYarismaz(t *testing.T) {
	o := kur(t)
	if err := o.y.B.D.HaricEkle("yasak.test"); err != nil {
		t.Fatal(err)
	}
	c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "www.yasak.test"})
	c.SetDeadline(time.Now().Add(time.Second))
	if err := o.tls(c, "www.yasak.test"); err == nil {
		t.Fatal("hariç tutulan engelli site açılmamalıydı")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.cevrilen) != 1 {
		t.Fatalf("hariç adda %d bağlantı açıldı: %v", len(o.cevrilen), o.cevrilen)
	}
}

// ---- düz HTTP ----

func (o *ortam) http(a Akis, istek string) (*http.Response, error) {
	c, _ := o.ac(a)
	if _, err := io.WriteString(c, istek); err != nil {
		return nil, err
	}
	return http.ReadResponse(bufio.NewReader(c), nil)
}

func TestHTTPEngelli(t *testing.T) {
	o := kur(t)
	if _, _, err := o.y.B.Ogren(o.ctx, "yasak.test"); err != nil {
		t.Fatal(err)
	}
	for ad, a := range map[string]Akis{
		"sahte IP":  {Hedef: netip.AddrPortFrom(sahte, 80), Ad: "yasak.test"},
		"gerçek IP": {Hedef: o.gercek("yasak.test", 80)},
	} {
		r, err := o.http(a, "GET /a?b=1 HTTP/1.1\r\nHost: yasak.test\r\n\r\n")
		if err != nil || r.StatusCode != 301 || r.Header.Get("Location") != "https://yasak.test/a?b=1" {
			t.Fatalf("%s: %+v, %v", ad, r, err)
		}
	}
}

func TestHTTPBilinmeyenEngelli(t *testing.T) {
	o := kur(t)
	r, err := o.http(Akis{Hedef: netip.AddrPortFrom(sahte, 80), Ad: "yeni.yasak.test"}, "GET / HTTP/1.1\r\nHost: yeni.yasak.test\r\n\r\n")
	if err != nil || r.StatusCode != 301 {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestHTTPTemiz(t *testing.T) {
	o := kur(t)
	r, err := o.http(Akis{Hedef: netip.AddrPortFrom(sahte, 80), Ad: "temiz.test"}, "GET / HTTP/1.1\r\nHost: temiz.test\r\n\r\n")
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("%+v, %v", r, err)
	}
	if n := o.s.Istekler("temiz.test"); n != 1 {
		t.Fatalf("sunucu %d istek gördü", n)
	}
}

func TestHTTPEngelSayfasi(t *testing.T) {
	// Sağlayıcı düz HTTP'de kendi engel sayfasına yolluyor; onun yerine sitenin
	// https'sine gidilmeli.
	o := kur(t)
	o.s.KuralDegis(sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "engel-sayfasi"})
	r, err := o.http(Akis{Hedef: netip.AddrPortFrom(sahte, 80), Ad: "www.yasak.test"}, "GET /a HTTP/1.1\r\nHost: www.yasak.test\r\n\r\n")
	if err != nil || r.StatusCode != 301 || r.Header.Get("Location") != "https://www.yasak.test/a" {
		t.Fatalf("%+v, %v", r, err)
	}
	// Tekrarlanamayan istekte sağlayıcının cevabı olduğu gibi geçer.
	r, err = o.http(Akis{Hedef: netip.AddrPortFrom(sahte, 80), Ad: "www.yasak.test"}, "POST /a HTTP/1.1\r\nHost: www.yasak.test\r\nContent-Length: 0\r\n\r\n")
	if err != nil || r.StatusCode != 307 {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestPOSTTekKez(t *testing.T) {
	o := kur(t)
	o.s.Yavaslat("yavas.test", 700*time.Millisecond)
	r, err := o.http(Akis{Hedef: netip.AddrPortFrom(sahte, 80), Ad: "yavas.test"}, "POST /siparis HTTP/1.1\r\nHost: yavas.test\r\nContent-Length: 3\r\n\r\nbir")
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("%+v, %v", r, err)
	}
	if n := o.s.Istekler("yavas.test"); n != 1 {
		t.Fatalf("sipariş %d kez verildi", n)
	}
}

func TestHTTPDegil80(t *testing.T) {
	o := kur(t)
	o.s.HamSunucu("ikili.test", "")
	c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 80), Ad: "ikili.test"})
	ham := "\x05\x01ikili"
	io.WriteString(c, ham)
	b := make([]byte, len(ham))
	if _, err := io.ReadFull(c, b); err != nil || string(b) != ham {
		t.Fatalf("%q, %v", b, err)
	}
}

// ---- UDP ----

func TestUDPGidisDonus(t *testing.T) {
	sunucu, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sunucu.Close()
	go func() {
		b := make([]byte, 1500)
		for {
			n, kim, err := sunucu.ReadFrom(b)
			if err != nil {
				return
			}
			sunucu.WriteTo([]byte("cevap:"+string(b[:n])), kim)
		}
	}()
	o := kur(t)
	var istenen string
	o.y.UDP = func(ctx context.Context, ag, adres string) (net.Conn, error) {
		istenen = ag + " " + adres
		return net.Dial("udp4", sunucu.LocalAddr().String())
	}
	kart, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ist, err := net.Dial("udp4", kart.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer ist.Close()
	bitti := make(chan struct{})
	ctx, iptal := context.WithCancel(o.ctx)
	go func() {
		defer close(bitti)
		o.y.PaketAl(ctx, kart, Akis{Hedef: netip.AddrPortFrom(sahte, 3478), Ad: "oyun.test"})
	}()
	ist.SetDeadline(time.Now().Add(5 * time.Second))
	for i := range 3 {
		fmt.Fprintf(ist, "paket %d", i)
		b := make([]byte, 64)
		n, err := ist.Read(b)
		if err != nil || string(b[:n]) != fmt.Sprintf("cevap:paket %d", i) {
			t.Fatalf("%q, %v", b[:n], err)
		}
	}
	if want := "udp " + o.gercek("oyun.test", 3478).String(); istenen != want {
		t.Fatalf("bağlanılan %q, beklenen %q", istenen, want)
	}
	if l := o.y.UDPAdlari(); !slices.Equal(l, []string{"oyun.test"}) {
		t.Fatalf("konuşan UDP adları: %v", l)
	}
	o.acigaCikmadi("oyun.test")
	iptal()
	select {
	case <-bitti:
	case <-time.After(2 * time.Second):
		t.Fatal("iptalden sonra kapanmadı")
	}
	if l := o.y.UDPAdlari(); len(l) != 0 {
		t.Fatalf("kapanan oturum listede: %v", l)
	}
}

// ---- yaşam ----

func TestIptalKapatir(t *testing.T) {
	o := kur(t)
	o.s.HamSunucu("acik.test", "")
	ctx, iptal := context.WithCancel(context.Background())
	o.ctx = ctx
	var l []net.Conn
	for _, kapi := range []uint16{80, 443, 5222} { // susan istemciler dahil
		c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, kapi), Ad: "acik.test"})
		l = append(l, c)
	}
	iptal()
	for i, c := range l {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := c.Read(make([]byte, 1)); err == nil || strings.Contains(err.Error(), "timeout") {
			t.Fatalf("%d. bağlantı kapanmadı: %v", i, err)
		}
	}
}

func TestSizintiYok(t *testing.T) {
	o := kur(t)
	tur := func() {
		c, _ := o.ac(Akis{Hedef: netip.AddrPortFrom(sahte, 443), Ad: "temiz.test"})
		if err := o.tls(c, "temiz.test"); err != nil {
			t.Error(err)
		}
		c.Close()
	}
	tur()
	bekle(t, "temiz sayılma", func() bool { return o.y.B.Temiz("temiz.test") })
	bas := runtime.NumGoroutine()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 25 {
				tur()
			}
		})
	}
	wg.Wait()
	for son := time.Now().Add(15 * time.Second); runtime.NumGoroutine() > bas+5; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(son) {
			var b strings.Builder
			_ = pprof.Lookup("goroutine").WriteTo(&b, 1)
			t.Fatalf("başta %d, sonda %d goroutine:\n%s", bas, runtime.NumGoroutine(), b.String())
		}
	}
}

func TestBekciBaglantisi(t *testing.T) {
	// Bekçi sahte aralıktaki bekçi adresine bağlanır; motor beyne ve dışarıya uğramadan cevap verir.
	gorulen := ""
	y := &Yakalayici{Goruldu: func(ad string) { gorulen = ad }} // B yok: dışarı çıkmaya kalkarsa test çöker
	c, s := net.Pipe()
	defer c.Close()
	go y.TCP(context.Background(), s, func() error { return nil }, Akis{Hedef: netip.MustParseAddrPort("198.18.0.1:9"), Ad: dns.Bekci})
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	b, err := io.ReadAll(c)
	if err != nil || string(b) != BekciCevabi {
		t.Fatalf("bekçi cevabı = %q, %v", b, err)
	}
	if gorulen != "" {
		t.Fatalf("bekçinin adı görülen adlara karıştı: %q", gorulen)
	}
}

func TestBekciAkisi(t *testing.T) {
	// Bekçi yalnız sahte IP tablosunun verdiği bekçi adıyla tanınır; durağa ya da
	// başka bir özel adrese giden 9. kapı bekçi değildir.
	ap := netip.MustParseAddrPort
	for _, d := range []struct {
		a     Akis
		bekci bool
	}{
		{Akis{Hedef: ap("198.18.0.1:9"), Ad: dns.Bekci}, true},
		{Akis{Hedef: ap("172.19.0.2:9")}, false},
		{Akis{Hedef: ap("10.0.0.5:9")}, false},
		{Akis{Hedef: ap("198.18.0.1:443"), Ad: dns.Bekci}, false},
		{Akis{Hedef: ap("198.18.4.7:9"), Ad: "discord.com"}, false},
	} {
		if d.a.Bekci() != d.bekci {
			t.Errorf("%+v: bekçi = %v", d.a, !d.bekci)
		}
	}
}
