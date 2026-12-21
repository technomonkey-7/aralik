package motor

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"aralik/internal/ag"
	"aralik/internal/dns"
	"aralik/internal/hafiza"
	"aralik/internal/rota"
	"aralik/internal/yakala"
)

type sahteKart struct {
	o     *ortam
	acik  bool
	luid  uint64
	durak netip.Addr
	takil chan struct{} // dolu: Kapat bu kapanana kadar dönmez
}

func (k *sahteKart) Luid() uint64      { return k.luid }
func (k *sahteKart) Durak() netip.Addr { return k.durak }
func (k *sahteKart) Kapat() error {
	k.o.mu.Lock()
	takil := k.takil
	k.o.mu.Unlock()
	if takil != nil {
		<-takil
	}
	k.o.mu.Lock()
	defer k.o.mu.Unlock()
	k.acik = false
	return nil
}

// ortam dünyanın motorun gördüğü hâlidir: ağ, VPN, kart ve saat.
type ortam struct {
	t        *testing.T
	mu       sync.Mutex
	an       time.Time
	ag       ag.Arayuz
	agHata   error
	vpn      ag.VPN
	vpnHata  error
	kartHata error
	kartlar  []*sahteKart
	gunluk   []string
	ayrinti  []string
	m        *Motor
	yol      string
}

type bosTablo struct{}

func (bosTablo) Ekle(netip.Prefix) error { return nil }
func (bosTablo) Sil(netip.Prefix) error  { return nil }

func kur(t *testing.T) *ortam { t.Helper(); return kurIle(t, nil) }

// kurIle motoru kurar; once verilirse motor açılmadan hafıza yoluyla çağrılır.
func kurIle(t *testing.T, once func(yol string)) *ortam {
	t.Helper()
	o := &ortam{t: t, an: time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC), yol: filepath.Join(t.TempDir(), "hafiza.json"),
		ag: ag.Arayuz{Index: 5, Luid: 50, Ad: "Ethernet", DNS: []netip.Addr{netip.MustParseAddr("192.168.50.1")}, GecitV4: netip.MustParseAddr("192.168.50.1")}}
	if once != nil {
		once(o.yol)
	}
	m, err := Yeni(Ayar{
		VeriYolu: o.yol,
		Surum:    "deneme",
		KartAc: func(_ context.Context, a yakala.KartAyari) (yakala.KartUcu, error) {
			if a.Cevapla == nil || a.Tablo == nil || a.Yakala == nil {
				t.Error("kart eksik ayarla açıldı")
			}
			o.mu.Lock()
			defer o.mu.Unlock()
			if o.kartHata != nil {
				return nil, o.kartHata
			}
			k := &sahteKart{o: o, acik: true, luid: 99, durak: netip.MustParseAddr("172.19.0.2")}
			o.kartlar = append(o.kartlar, k)
			return k, nil
		},
		VPN:      func(uint64) (ag.VPN, error) { o.mu.Lock(); defer o.mu.Unlock(); return o.vpn, o.vpnHata },
		Fiziksel: func(uint64) (ag.Arayuz, error) { o.mu.Lock(); defer o.mu.Unlock(); return o.ag, o.agHata },
		Rota:     func(uint64, netip.Addr) rota.Tablo { return bosTablo{} },
		Saat:     func() time.Time { o.mu.Lock(); defer o.mu.Unlock(); return o.an },
		Gunluk:   func(s string) { o.mu.Lock(); defer o.mu.Unlock(); o.gunluk = append(o.gunluk, s) },
		Ayrinti:  func(s string) { o.mu.Lock(); defer o.mu.Unlock(); o.ayrinti = append(o.ayrinti, s) },
	})
	if err != nil {
		t.Fatal(err)
	}
	o.m = m
	t.Cleanup(m.kapat)
	return o
}

func (o *ortam) yap(f func()) { o.mu.Lock(); f(); o.mu.Unlock() }
func (o *ortam) gec(d time.Duration) {
	o.yap(func() { o.an = o.an.Add(d) })
	o.m.adim()
}
func (o *ortam) acik() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := 0
	for _, k := range o.kartlar {
		if k.acik {
			n++
		}
	}
	return n
}
func (o *ortam) bekle(hal Hal, acik int) {
	o.t.Helper()
	if d := o.m.Durum(); d.Hal != hal || o.acik() != acik {
		o.t.Fatalf("hal %q (%s), açık kart %d; beklenen %q, %d", d.Hal, d.Neden, o.acik(), hal, acik)
	}
}

func TestVPNGelinceKapanir(t *testing.T) {
	o := kur(t)
	o.m.adim()
	o.bekle(Calisiyor, 1)
	o.yap(func() { o.vpn = ag.VPN{Var: true, Ad: "CloudflareWARP"} })
	o.m.adim()
	o.bekle(VPNBekliyor, 0)
	if n := o.m.Durum().Neden; !strings.Contains(n, "CloudflareWARP") {
		t.Fatalf("hangi VPN olduğu söylenmedi: %q", n)
	}
}

func TestVPNGidinceAcilir(t *testing.T) {
	o := kur(t)
	o.yap(func() { o.vpn = ag.VPN{Var: true, Ad: "VPN"} })
	o.m.adim()
	o.bekle(VPNBekliyor, 0)
	o.yap(func() { o.vpn = ag.VPN{} })
	o.gec(0)
	o.gec(2 * time.Second)
	o.bekle(VPNBekliyor, 0)
	o.gec(time.Second)
	o.bekle(Calisiyor, 1)
}

func TestVPNYenidenBaglanirken(t *testing.T) {
	// VPN bir an kopup yeniden bağlanıyor: arada kart açılmamalı.
	o := kur(t)
	for range 4 {
		o.yap(func() { o.vpn = ag.VPN{Var: true, Ad: "VPN"} })
		o.gec(time.Second)
		o.yap(func() { o.vpn = ag.VPN{} })
		o.gec(2 * time.Second)
		o.bekle(VPNBekliyor, 0)
	}
}

func TestVPNBilinmiyorsaAcmaz(t *testing.T) {
	o := kur(t)
	o.yap(func() { o.vpnHata = errors.New("rota tablosu okunamadı") })
	o.m.adim()
	if o.acik() != 0 {
		t.Fatal("VPN olup olmadığı bilinmeden kart açıldı")
	}
	o.yap(func() { o.vpnHata = nil })
	o.m.adim()
	o.bekle(Calisiyor, 1)
	o.yap(func() { o.vpnHata = errors.New("rota tablosu okunamadı") })
	o.m.adim()
	o.bekle(Calisiyor, 1) // çalışırken tek okuma hatası kartı kapatmaz
}

func TestDuraklatVPNdenSonraKalir(t *testing.T) {
	o := kur(t)
	o.m.adim()
	if err := o.m.Duraklat(); err != nil {
		t.Fatal(err)
	}
	o.bekle(Duraklatildi, 0)
	o.yap(func() { o.vpn = ag.VPN{Var: true, Ad: "VPN"} })
	o.gec(time.Second)
	o.yap(func() { o.vpn = ag.VPN{} })
	o.gec(0)
	o.gec(10 * time.Second)
	o.bekle(Duraklatildi, 0)
	if err := o.m.Surdur(); err != nil {
		t.Fatal(err)
	}
	o.bekle(Calisiyor, 1)
}

func TestAgDegisince(t *testing.T) {
	o := kur(t)
	o.m.adim()
	a, err := o.m.fiziksel()
	if err != nil || a.Index != 5 {
		t.Fatalf("%+v, %v", a, err)
	}
	o.yap(func() {
		o.ag = ag.Arayuz{Index: 11, Luid: 110, Ad: "WiFi", DNS: []netip.Addr{netip.MustParseAddr("10.0.0.1")}}
	})
	o.m.adim()
	if a, err = o.m.fiziksel(); err != nil || a.Index != 11 {
		t.Fatalf("yeni bağlantılar hâlâ eski karttan çıkıyor: %+v, %v", a, err)
	}
	if l := o.m.agDNS(); len(l) != 1 || l[0] != netip.MustParseAddrPort("10.0.0.1:53") {
		t.Fatalf("eski ağın DNS'i kullanılıyor: %v", l)
	}
	o.bekle(Calisiyor, 1)
	if len(o.kartlar) != 1 {
		t.Fatal("ağ değişince kart kapatılıp açıldı")
	}
}

func TestAgYokkenBaslar(t *testing.T) {
	o := kur(t)
	o.yap(func() { o.agHata = errors.New("varsayılan rota yok") })
	o.m.adim()
	if o.acik() != 0 || o.m.Durum().Hal != Hata {
		t.Fatalf("%+v", o.m.Durum())
	}
	o.yap(func() { o.agHata = nil })
	o.m.adim()
	o.bekle(Calisiyor, 1)
	// Çalışırken ağ bir an giderse (kablodan Wi-Fi'ye geçiş) kart kapanmaz.
	o.yap(func() { o.agHata = errors.New("varsayılan rota yok") })
	o.m.adim()
	if o.acik() != 1 {
		t.Fatal("ağ geçişinde kart kapandı")
	}
}

func TestKartAcilmazsa(t *testing.T) {
	o := kur(t)
	o.yap(func() { o.kartHata = errors.New("sürücü yüklenemedi") })
	if err := o.m.Surdur(); err == nil {
		t.Fatal("kart açılamadı ama hata dönmedi")
	}
	if d := o.m.Durum(); d.Hal != Hata || !strings.Contains(d.Neden, "sürücü yüklenemedi") {
		t.Fatalf("%+v", d)
	}
	o.yap(func() { o.kartHata = nil })
	o.gec(time.Minute)
	o.bekle(Calisiyor, 1)
}

func TestGunlukteAdYok(t *testing.T) {
	o := kur(t)
	if err := o.m.Beyin().D.SiteYaz("ev", hafiza.Site{Ad: "gizli.test", Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
		t.Fatal(err)
	}
	o.m.adim()
	o.m.Degisti()
	_ = o.m.Duraklat()
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.gunluk) == 0 {
		t.Fatal("hiç olay yazılmadı")
	}
	for _, s := range o.gunluk {
		if strings.Contains(s, "gizli.test") || strings.Contains(s, "192.168.") {
			t.Fatalf("günlükte ad ya da adres var: %q", s)
		}
	}
}

func TestKapanirkenKaydeder(t *testing.T) {
	o := kur(t)
	ctx, iptal := context.WithCancel(context.Background())
	bitti := make(chan error, 1)
	go func() { bitti <- o.m.Calistir(ctx) }()
	for son := time.Now().Add(5 * time.Second); o.acik() == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(son) {
			t.Fatal("kart açılmadı")
		}
	}
	if err := o.m.Beyin().D.SiteYaz("ev", hafiza.Site{Ad: "son.test", Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
		t.Fatal(err)
	}
	iptal()
	select {
	case err := <-bitti:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("kapanmadı")
	}
	if o.acik() != 0 {
		t.Fatal("kart açık kaldı")
	}
	if b, _ := os.ReadFile(o.yol); !strings.Contains(string(b), "son.test") {
		t.Fatal("son değişiklik diske yazılmadı")
	}
}

// ---- bekçi ----

func bekciKos(t *testing.T, sonuclar ...bool) (cikti bool) {
	t.Helper()
	ctx, iptal := context.WithCancel(context.Background())
	defer iptal()
	i := 0
	bekci(ctx, time.Millisecond, func(context.Context) error {
		if i == len(sonuclar) {
			iptal()
			return nil
		}
		i++
		if sonuclar[i-1] {
			return nil
		}
		return errors.New("cevap yok")
	}, nil, func() { cikti = true; iptal() }, func() { t.Error("kart yenilenmek istendi") })
	return cikti
}

func TestBekciKararaUyar(t *testing.T) {
	// Ağ yokken (uyku) hiçbir şey yapılmaz; motor susuyorsa süreç kapanır; ağ
	// çalışırken Windows kartı kesmişse süreç değil kart yenilenir.
	for _, d := range []struct {
		karar          bekciKarari
		cikar, yeniler bool
	}{{agYok, false, false}, {motorSusuyor, true, false}, {kartKesik, false, true}} {
		ctx, iptal := context.WithTimeout(context.Background(), 100*time.Millisecond)
		cikti, yenilendi := 0, 0
		bekci(ctx, time.Millisecond, func(context.Context) error { return errors.New("cevap yok") },
			func(context.Context, error) bekciKarari { return d.karar }, func() { cikti++ }, func() { yenilendi++ })
		iptal()
		if cikti != sayi(d.cikar) || yenilendi != sayi(d.yeniler) {
			t.Errorf("karar %d: %d kez çıktı, %d kez yeniledi", d.karar, cikti, yenilendi)
		}
	}
}

func sayi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestBekciTakilmadaCikar(t *testing.T) {
	if !bekciKos(t, true, false, false, false) {
		t.Fatal("art arda 3 cevapsızda çıkmadı")
	}
}

func TestBekciTekKacakta(t *testing.T) {
	if bekciKos(t, false, true, false, false, true, false) {
		t.Fatal("art arda 3 cevapsız yokken çıktı")
	}
}

func TestBekciSorar(t *testing.T) {
	s, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	go func() {
		b := make([]byte, 512)
		for {
			n, kim, err := s.ReadFrom(b)
			if err != nil {
				return
			}
			b[2] |= 0x80
			s.WriteTo(b[:n], kim)
		}
	}()
	if err := kartiSor(context.Background(), s.LocalAddr().String()); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if err := kartiSor(context.Background(), s.LocalAddr().String()); err == nil {
		t.Fatal("susan kart cevap verdi sayıldı")
	}
}

func TestTeshisAginDNSineSorar(t *testing.T) {
	// Karşılaştırma bilgisayarın Aralık'sız kullanacağı DNS iledir, 8.8.8.8 ile
	// değil: operatör yalnız kendi DNS'inin cevabını değiştiriyor olabilir.
	o := kur(t)
	o.yap(func() { o.ag.DNS = []netip.Addr{netip.MustParseAddr("127.0.0.53")} })
	o.m.adim()
	if !o.m.d.GizliDNS() {
		t.Fatal("şifreli DNS açık başlamalı")
	}
	if _, err := o.m.b.T.Duz.Coz(context.Background(), "a.test"); err == nil || !strings.Contains(err.Error(), "127.0.0.53:53") {
		t.Fatalf("ağın DNS'ine sorulmadı: %v", err)
	}
}

func TestDNSEngelliKarttanGecmez(t *testing.T) {
	// Kayıt sayaçta ve listede görünür ama gerçek adresine rota yazılmaz. Adres
	// bu çalışmada sınanana dek sahtedir: ilk bağlantı karttan geçsin.
	o := kur(t)
	if err := o.m.d.SiteYaz(o.m.b.Ag(), hafiza.Site{Ad: "dns.test", Yontem: "dogrudan", Tur: "dns"}); err != nil {
		t.Fatal(err)
	}
	if o.m.Durum().Site != 1 || !o.m.rotaTemiz("dns.test") || !o.m.rotaTemiz("alt.dns.test") {
		t.Fatal("sayılmıyor ya da karta yönlendiriliyor")
	}
	if ip := aSor(t, o.m, "dns.test"); !sahteAralik.Contains(ip) {
		t.Fatalf("sınanmadan gerçek adres verildi: %v", ip)
	}
	o.m.b.TemizEkle("dns.test")
	if !o.m.dnsEngelli("dns.test") {
		t.Fatal("sınanan site karttan geçmeye devam ediyor")
	}
	if o.m.SonKullanim()["dns.test"].IsZero() {
		t.Fatal("son kullanım yazılmadı")
	}
	if err := o.m.d.YayinYaz(o.m.b.Ag(), "dns.test", o.an); err != nil {
		t.Fatal(err)
	}
	if o.m.dnsEngelli("dns.test") || o.m.rotaTemiz("dns.test") {
		t.Fatal("yayın sunucusu karttan çıktı")
	}
}

func TestVPNVarkenDisariCikmaz(t *testing.T) {
	// VPN açıkken arka plandaki sınamalar fiziksel karttan çıkmamalı; önceden
	// açılmış bağlantılar da kapanmalı.
	o := kur(t)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			if _, err := l.Accept(); err != nil {
				return
			}
		}
	}()
	o.m.adim()
	c, err := o.m.b.T.Cevir(context.Background(), "tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.(interface{ CloseWrite() error }); !ok {
		t.Fatal("bağlantı yarım kapatmayı bilmiyor")
	}
	o.yap(func() { o.vpn = ag.VPN{Var: true, Ad: "VPN"} })
	o.m.adim()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil || strings.Contains(err.Error(), "timeout") {
		t.Fatalf("açık bağlantı VPN gelince kapanmadı: %v", err)
	}
	if _, err := o.m.b.T.Cevir(context.Background(), "tcp", l.Addr().String()); err == nil {
		t.Fatal("VPN varken bağlantı açıldı")
	}
	if _, err := o.m.b.T.Sifreli.Coz(context.Background(), "a.test"); !errors.Is(err, errHatKapali) {
		t.Fatalf("VPN varken DNS soruldu: %v", err)
	}
	o.yap(func() { o.vpn = ag.VPN{} })
	o.gec(0)
	o.gec(3 * time.Second)
	if c, err := o.m.b.T.Cevir(context.Background(), "tcp", l.Addr().String()); err != nil {
		t.Fatalf("VPN gidince yol açılmadı: %v", err)
	} else {
		c.Close()
	}
}

func TestKapanisTakilirsaCikar(t *testing.T) {
	o := kur(t)
	o.m.adim()
	birak := make(chan struct{})
	defer close(birak)
	o.yap(func() { o.kartlar[0].takil = birak })
	cikti := make(chan struct{})
	o.m.a.Cik = func() { close(cikti) }
	o.m.kapanisSuresi = 100 * time.Millisecond
	go o.m.Duraklat()
	select {
	case <-cikti:
	case <-time.After(5 * time.Second):
		t.Fatal("kart kapanırken takıldı, süreç çıkmadı: internet DNS'siz kalırdı")
	}
}

func TestVPNUcuGeciciHaric(t *testing.T) {
	// VPN sunucusuna adla bağlandı ve sahte IP aldı. VPN açılınca kart kapanır;
	// yeniden bağlanırken gerçek IP almalı.
	o := kur(t)
	o.m.adim()
	o.m.udpAdlari = func() []string { return []string{"vpn.ornek.test"} }
	if o.m.haric("vpn.ornek.test") {
		t.Fatal("baştan hariç")
	}
	o.yap(func() { o.vpn = ag.VPN{Var: true, Ad: "wg0"} })
	o.m.adim()
	if !o.m.haric("vpn.ornek.test") {
		t.Fatal("VPN'in sunucu adı hariç tutulmadı")
	}
	if len(o.m.d.Haricler()) != 0 {
		t.Fatal("geçici ad diske yazıldı")
	}
	if n := o.m.Durum().Neden; !strings.Contains(n, "yeniden bağlan") {
		t.Fatalf("kullanıcıya ne yapacağı söylenmedi: %q", n)
	}
}

type ileticiIslevi func(context.Context, []byte) ([]byte, error)

func (f ileticiIslevi) Ilet(ctx context.Context, q []byte) ([]byte, error) { return f(ctx, q) }

// agDNSi ağın kendi DNS'ini taklit eder: açıkken cevap verir.
func agDNSi(acik *atomic.Bool) ileticiIslevi {
	return func(_ context.Context, q []byte) ([]byte, error) {
		if !acik.Load() {
			return nil, errors.New("i/o timeout")
		}
		return q, nil
	}
}

func TestKararVer(t *testing.T) {
	// Pilde uykuda Windows Wi-Fi'yi bağlı gösterir, motorun kartını duraklatır
	// (18.12 03:47). Kart uyanınca da kesik kalırsa kart açıkken konan kural
	// bütün programların DNS'ini keser: fark, ağın gerçekten cevap vermesidir.
	var kayit []string
	var agAcik atomic.Bool
	agAcik.Store(true)
	bagli, fizHata := true, error(nil)
	m := &Motor{cevap: &dns.Cevaplayici{Ag: agDNSi(&agAcik)}, a: Ayar{
		Gunluk:    func(s string) { kayit = append(kayit, s) },
		Fiziksel:  func(uint64) (ag.Arayuz, error) { return ag.Arayuz{}, fizHata },
		KartBagli: func(uint64) (bool, error) { return bagli, nil },
	}}
	karar := m.kararVer(7)
	bak := func(ne string, beklenen bekciKarari) {
		t.Helper()
		if k := karar(context.Background(), errors.New("i/o timeout")); k != beklenen {
			t.Errorf("%s: karar %d, beklenen %d", ne, k, beklenen)
		}
	}
	bak("kart bağlı, ağ var", motorSusuyor)
	bagli = false
	bak("kart kesik, ağ var", kartKesik)
	agAcik.Store(false)
	bak("kart kesik, ağ cevapsız (uyku)", agYok)
	kayit = nil
	bak("kart kesik, ağ cevapsız (uyku)", agYok)
	if len(kayit) != 0 {
		t.Errorf("aynı durum bir kez kayda geçmeli: %q", kayit)
	}
	bagli, fizHata = true, errors.New("bağlı kart yok")
	bak("fiziksel kart yok", agYok)
	fizHata = nil
	bak("ağ döndü", motorSusuyor)
}

func TestKesikKartYenilenir(t *testing.T) {
	o := kur(t)
	o.m.adim()
	iste := func() {
		o.m.mu.Lock()
		k := o.m.acik
		o.m.mu.Unlock()
		o.m.yenileIste(k, "deneme")
	}
	iste()
	o.m.adim()
	o.bekle(Hata, 0) // kart kapandı: Windows'un DNS kuralı kalktı
	o.m.adim()
	o.bekle(Calisiyor, 1) // ilk yenileme beklemez
	// Yine olmadı: arada kart kapalı kalsın, internet normal çalışsın.
	iste()
	o.m.adim()
	o.gec(59 * time.Second)
	o.bekle(Hata, 0)
	o.gec(time.Second)
	o.bekle(Calisiyor, 1)
	iste()
	o.m.adim()
	o.gec(4 * time.Minute)
	o.bekle(Hata, 0)
	o.yap(func() { o.ag.Index = 6 }) // ağ değişti: beklemeye gerek yok
	o.gec(time.Second)
	o.bekle(Calisiyor, 1)
	o.gec(11 * time.Minute) // uzun süre sağlam çalıştı: sayaç baştan
	iste()
	o.m.adim()
	o.m.adim()
	o.bekle(Calisiyor, 1)
}

func TestWindowsKartiKullanmazsaYenilenir(t *testing.T) {
	// 18.12 01:59'daki kesinti: bekçi doğrudan karta sorup cevap alıyordu ama
	// Windows'un DNS'i kartı kullanmıyordu; 3 dk hiçbir program ad çözemedi.
	yok := errors.New("zaman aşımı")
	for _, d := range []struct {
		ad          string
		agVar       bool
		sor         func(kacinci int32) error
		yenilenmeli bool
	}{
		{"hiç cevap yok", true, func(int32) error { return yok }, true},
		{"çalışırken kesildi", true, func(n int32) error {
			if n <= 3 {
				return nil
			}
			return yok
		}, true},
		{"arada bir kaçırıyor", true, func(n int32) error {
			if n%3 == 0 {
				return nil
			}
			return yok
		}, false},
		{"ağ da yok", false, func(int32) error { return yok }, false},
		{"soru hiç dönmüyor", true, func(int32) error { time.Sleep(time.Second); return nil }, true},
	} {
		t.Run(d.ad, func(t *testing.T) {
			o := kur(t)
			var agAcik atomic.Bool
			agAcik.Store(d.agVar)
			o.m.cevap.Ag = agDNSi(&agAcik)
			o.m.windows = windowsSureleri{aralik: 10 * time.Millisecond, tekrar: 10 * time.Millisecond, sure: 40 * time.Millisecond}
			var n atomic.Int32
			o.m.a.WindowsSor = func(ad string) error {
				// Kart tam o sırada kapanırsa ad modeme kaçabilir: programı ele vermesin.
				if ad != o.m.cevap.Yoklama || !strings.HasSuffix(ad, ".internal") || strings.Contains(ad, "aralik") || strings.Contains(ad, "bekci") {
					t.Errorf("Windows'a %q soruldu", ad)
				}
				return d.sor(n.Add(1))
			}
			o.m.adim()
			time.Sleep(400 * time.Millisecond)
			o.m.adim()
			o.m.adim()
			o.mu.Lock()
			k := len(o.kartlar)
			o.mu.Unlock()
			if (k > 1) != d.yenilenmeli {
				t.Fatalf("%d kart açıldı, yenilenmeli=%v (%d soru)", k, d.yenilenmeli, n.Load())
			}
		})
	}
}

func TestKimlikTakilinceKisaBekletir(t *testing.T) {
	// Kimlik boşken (yeni açılış, ağ değişimi) ağ geçidi ARP'a cevap vermezse ilk
	// soranlar kısa bekler, sonrakiler hiç beklemez: her DNS sorusu saniyelerce
	// takılmamalı.
	birak := make(chan struct{})
	defer close(birak)
	k := &agKimligi{oku: func() (string, error) { <-birak; return "ev", nil }}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if a := k.Al(); a != bilinmeyenAg {
				t.Errorf("kimlik = %q", a)
			}
		})
	}
	bitti := make(chan struct{})
	go func() { wg.Wait(); close(bitti) }()
	select {
	case <-bitti:
	case <-time.After(3500 * time.Millisecond):
		t.Fatal("takılan okuma soranları bekletmeye devam ediyor")
	}
	bas := time.Now()
	if a := k.Al(); a != bilinmeyenAg || time.Since(bas) > 100*time.Millisecond {
		t.Fatalf("sonraki soru %q, %v bekledi", a, time.Since(bas))
	}
}

func TestKimlikOkumasiPaylasilirVeHataBellekteKalir(t *testing.T) {
	// Aynı anda gelen sorular tek okumayı bekler; okuma hata verince hemen
	// ardından gelen soru yeniden ARP'a gitmez.
	var cagri atomic.Int32
	girdi, birak := make(chan struct{}), make(chan struct{})
	k := &agKimligi{oku: func() (string, error) {
		if cagri.Add(1) == 1 {
			close(girdi)
		}
		<-birak
		return "", errors.New("ARP zaman aşımı")
	}}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if a := k.Al(); a != bilinmeyenAg {
				t.Errorf("kimlik = %q", a)
			}
		})
	}
	<-girdi
	time.Sleep(10 * time.Millisecond)
	close(birak)
	wg.Wait()
	if n := cagri.Load(); n != 1 {
		t.Fatalf("20 eşzamanlı soru %d okuma yaptı", n)
	}
	if a := k.Al(); a != bilinmeyenAg || cagri.Load() != 1 {
		t.Fatalf("hatalı okuma bellekte kalmadı: %q, %d okuma", a, cagri.Load())
	}
}

func TestKimlikBekletmez(t *testing.T) {
	// Ağ geçidi cevap vermezse kimlik okuma saniyeler sürer; bağlantılar beklememeli.
	var n atomic.Int32
	birak := make(chan struct{})
	k := &agKimligi{oku: func() (string, error) {
		if n.Add(1) > 1 {
			<-birak
			return "yeni", nil
		}
		return "ev", nil
	}, tazelik: time.Millisecond}
	if a := k.Al(); a != "ev" {
		t.Fatal(a)
	}
	time.Sleep(5 * time.Millisecond)
	bas := time.Now()
	for range 100 {
		if a := k.Al(); a != "ev" {
			t.Fatal(a)
		}
	}
	if time.Since(bas) > time.Second {
		t.Fatalf("%v sürdü", time.Since(bas))
	}
	for son := time.Now().Add(5 * time.Second); n.Load() < 2; time.Sleep(time.Millisecond) {
		if time.Now().After(son) {
			t.Fatal("eskiyen kimlik tazelenmedi")
		}
	}
	close(birak)
	for son := time.Now().Add(5 * time.Second); k.Al() != "yeni"; time.Sleep(time.Millisecond) {
		if time.Now().After(son) {
			t.Fatal("yeni kimlik görülmedi")
		}
	}
}

func TestBekciYolSorar(t *testing.T) {
	// DNS cevap verse de bağlantı yolu takılmışsa bekçi bunu görmeli.
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	cevapla := make(chan bool, 1)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			if <-cevapla {
				_, _ = c.Write([]byte(yakala.BekciCevabi))
				c.Close()
			} // cevap yoksa bağlantı açık bekler: takılmış yol
		}
	}()
	cevapla <- true
	if err := yoluSor(context.Background(), l.Addr().String()); err != nil {
		t.Fatalf("cevap veren yol: %v", err)
	}
	cevapla <- false
	bas := time.Now()
	if err := yoluSor(context.Background(), l.Addr().String()); err == nil {
		t.Fatal("takılmış yol cevaplı sayıldı")
	}
	if time.Since(bas) > bekciSuresi+time.Second {
		t.Fatal("bekçi takılan yolda süresinden uzun bekledi")
	}
}

func TestTakilinceIzBirakir(t *testing.T) {
	o := kur(t)
	cikti := false
	o.m.a.Cik = func() { cikti = true }
	o.m.takildi("deneme takılması")
	if !cikti {
		t.Fatal("çıkmadı")
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(o.m.a.VeriYolu), "takilma.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "goroutine") || !strings.Contains(string(b), "TestTakilinceIzBirakir") {
		t.Fatalf("iz bütün işlerin yığınını içermiyor: %.200s", b)
	}
}

func TestBekciYoluHicCalismadiysaSaymaz(t *testing.T) {
	// Bu bilgisayarda yol yoklaması hiç cevap almadıysa motor kendini kapatmamalı.
	var kayit []string
	hep := errors.New("cevap yok")
	sor := bekciSorusu(func(context.Context) error { return nil }, func(context.Context) error { return hep }, func(s string) { kayit = append(kayit, s) }, true)
	for range 5 {
		if err := sor(context.Background()); err != nil {
			t.Fatalf("hiç çalışmamış yol yoklaması sayıldı: %v", err)
		}
	}
	if len(kayit) != 1 {
		t.Fatalf("bir kez kayda geçmeli: %v", kayit)
	}
}

func TestBekciYoluCalistiktanSonraSayar(t *testing.T) {
	var yolHata error
	sor := bekciSorusu(func(context.Context) error { return nil }, func(context.Context) error { return yolHata }, nil, true)
	if err := sor(context.Background()); err != nil {
		t.Fatal(err)
	}
	yolHata = errors.New("takıldı")
	if err := sor(context.Background()); err == nil {
		t.Fatal("çalışmış yol takılınca sayılmadı")
	}
	dnsHata := bekciSorusu(func(context.Context) error { return errors.New("dns") }, func(context.Context) error { return nil }, nil, true)
	if err := dnsHata(context.Background()); err == nil {
		t.Fatal("DNS hatası sayılmadı")
	}
}

func TestBekciYoluSimdilikYalnizYazar(t *testing.T) {
	// Kapatma açılmadan önce yol hataları motoru kapatmaz: düşüş ve dönüş birer
	// kez kayda geçer, DNS hatası yine sayılır.
	var kayit []string
	var yolHata, dnsHata error
	sor := bekciSorusu(func(context.Context) error { return dnsHata }, func(context.Context) error { return yolHata }, func(s string) { kayit = append(kayit, s) }, false)
	if err := sor(context.Background()); err != nil {
		t.Fatal(err)
	}
	yolHata = errors.New("takıldı")
	for range 4 {
		if err := sor(context.Background()); err != nil {
			t.Fatalf("yol hatası motoru kapatacak: %v", err)
		}
	}
	yolHata = nil
	if err := sor(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(kayit) != 2 || !strings.Contains(kayit[0], "takıldı") || !strings.Contains(kayit[1], "yeniden") {
		t.Fatalf("düşüş ve dönüş birer kez yazılmalı: %q", kayit)
	}
	dnsHata = errors.New("dns")
	if err := sor(context.Background()); err == nil {
		t.Fatal("DNS hatası sayılmadı")
	}
}

func TestGercekIsteyenSinanir(t *testing.T) {
	// Sahte IP'yi reddeden program karta hiç gelmez: engel, ad sorulunca
	// öğrenilmeli. Sorulmadan hiçbir yere bağlanılmaz.
	o := kur(t)
	sinanan := make(chan string, 8)
	o.m.sina = func(ad string) { sinanan <- ad }
	o.m.adim()
	for _, ad := range []string{"proton.me", "baska.test"} {
		if o.m.gercekIster(ad) {
			t.Errorf("%s sahte IP almalı", ad)
		}
	}
	if len(sinanan) != 0 {
		t.Fatal("ad sorulmadan sınandı")
	}
	if !o.m.gercekIster("vpn-api.proton.me") {
		t.Fatal("Proton VPN'e sahte IP verilir")
	}
	if len(sinanan) != 1 || <-sinanan != "vpn-api.proton.me" {
		t.Fatal("Proton VPN'in adresi sınanmadı")
	}
	if o.m.cevap.GercekIster == nil {
		t.Fatal("DNS cevabına bağlanmadı")
	}
}
