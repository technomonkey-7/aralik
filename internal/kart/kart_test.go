package kart

import (
	"context"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"aralik/internal/dns"
	"aralik/internal/yakala"

	mdns "github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

func TestAyarGecerli(t *testing.T) {
	tablo := dns.YeniTablo(netip.MustParsePrefix("198.18.0.0/15"), nil)
	for _, a := range adaylar {
		k, err := kutuKur(context.Background(), yakala.KartAyari{Tablo: tablo, Yakala: &yakala.Yakalayici{}}, a)
		if err != nil {
			t.Fatalf("%s: %v", a, err)
		}
		_ = k.Close()
	}
}

func TestAyarKararlari(t *testing.T) {
	s := ayarMetni(adaylar[0], `"C:\\x.exe"`)
	for _, g := range []string{`"strict_route": true`, `"auto_detect_interface": false`, `"stack": "gvisor"`, `"no_drop": true`, `"disable_cache": true`, `"198.18.0.0/15"`} {
		if !strings.Contains(s, g) {
			t.Errorf("ayarda %s yok", g)
		}
	}
}

func TestAdresSec(t *testing.T) {
	p := netip.MustParsePrefix
	for _, d := range []struct {
		var_     []netip.Prefix
		beklenen string
	}{
		{nil, "172.19.0.1/30"},
		{[]netip.Prefix{p("192.168.50.208/24"), p("172.19.5.1/16")}, "10.255.255.1/30"}, // Docker'ın ağı
		{[]netip.Prefix{p("172.16.0.1/12"), p("10.0.0.5/8")}, "192.168.255.253/30"},
	} {
		if a, err := adresSec(d.var_); err != nil || a.String() != d.beklenen {
			t.Errorf("%v: %v, %v", d.var_, a, err)
		}
	}
	if _, err := adresSec(adaylar); err == nil {
		t.Error("boş adres yokken hata beklenirdi")
	}
}

func TestSahteAdaDoner(t *testing.T) {
	tablo := dns.YeniTablo(netip.MustParsePrefix("198.18.0.0/15"), nil)
	ip := tablo.Al("discord.com")
	d := sahteDepo{tablo}
	if ad, ok := d.Lookup(ip); !ok || ad != "discord.com" || !d.Contains(ip) || d.Contains(netip.MustParseAddr("1.1.1.1")) {
		t.Fatalf("%q, %v", ad, ok)
	}
}

func TestCevapTasinir(t *testing.T) {
	s := &cevapSunucu{cevapla: func(_ context.Context, b []byte) ([]byte, error) {
		q := new(mdns.Msg)
		if err := q.Unpack(b); err != nil {
			return nil, err
		}
		r := new(mdns.Msg)
		r.SetRcode(q, mdns.RcodeNameError)
		return r.Pack()
	}}
	q := new(mdns.Msg)
	q.SetQuestion("DisCord.com.", mdns.TypeA)
	r, err := s.Exchange(context.Background(), q)
	if err != nil || r.Id != q.Id || r.Rcode != mdns.RcodeNameError || r.Question[0].Name != "DisCord.com." {
		t.Fatalf("%v, %v", r, err)
	}
}

func TestDosyaBirakmaz(t *testing.T) {
	// sing-box istenmeden önbellek dosyası açabiliyor; servisin klasörü System32'dir.
	ctx := service.ContextWithDefaultRegistry(context.Background())
	k, err := kutuKur(ctx, yakala.KartAyari{Tablo: dns.YeniTablo(netip.MustParsePrefix("198.18.0.0/15"), nil), Yakala: &yakala.Yakalayici{}}, adaylar[0])
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if service.FromContext[adapter.CacheFile](ctx) != nil {
		t.Fatal("önbellek dosyası açılacak")
	}
}

func TestYarimKapatma(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("tcp4", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	u, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	// sing-box bağlantıyı kendi sarmalayıcısıyla verir.
	b := buf.New()
	b.WriteString("on")
	s := baglantiYap(bufio.NewCachedConn(c, b))
	h, ok := s.(interface{ CloseWrite() error })
	if !ok || h.CloseWrite() != nil {
		t.Fatal("sarmalanmış bağlantı yarım kapatılamıyor")
	}
	if _, err := u.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("karşı taraf kapanışı görmedi: %v", err)
	}
	if _, err := u.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	d := make([]byte, 3)
	if _, err := io.ReadFull(s, d); err != nil || string(d) != "onx" {
		t.Fatalf("okuma yönü de kapandı: %q, %v", d, err)
	}
}

func TestBekciDonguyeTakilmaz(t *testing.T) {
	// Bekçi motorun içinden bağlanır: döngü kuralı onu reddederse motor kendini kapatır.
	d := &cikis{ctx: context.Background(), dongu: true, a: yakala.KartAyari{Yakala: &yakala.Yakalayici{}}}
	sor := func(m adapter.InboundContext) string {
		c, s := net.Pipe()
		defer c.Close()
		go d.NewConnection(context.Background(), s, m, nil)
		b, _ := io.ReadAll(c)
		return string(b)
	}
	sahte := func(hedef, ad string) adapter.InboundContext {
		ap := netip.MustParseAddrPort(hedef)
		return adapter.InboundContext{FakeIP: true, OriginDestination: M.SocksaddrFromNetIP(ap), Destination: M.Socksaddr{Fqdn: ad, Port: ap.Port()}}
	}
	if b := sor(sahte("198.18.0.1:9", dns.Bekci)); b != yakala.BekciCevabi {
		t.Fatalf("bekçi döngü kuralına takıldı: %q", b)
	}
	if b := sor(sahte("198.18.0.5:443", "discord.com")); b != "" {
		t.Fatalf("motorun başka bağlantısı karttan geçti: %q", b)
	}
	if b := sor(adapter.InboundContext{Destination: M.SocksaddrFromNetIP(netip.MustParseAddrPort("172.19.0.2:9"))}); b != "" {
		t.Fatalf("durağa giden bağlantı bekçi sayıldı: %q", b)
	}
}

// TestBekciSingBoxYolundan bekçinin bağlantısını sing-box'ın kendi tun
// girişine verir: DNS ele geçirme, sahte IP çözümü ve kurallar gerçek kodla
// çalışır, yalnız kart açılmaz (PreStart tun'u açmaz, yönetici gerekmez).
func TestBekciSingBoxYolundan(t *testing.T) {
	tablo := dns.YeniTablo(netip.MustParsePrefix("198.18.0.0/15"), nil)
	ctx, iptal := context.WithCancel(context.Background())
	defer iptal()
	k, err := kutuKur(ctx, yakala.KartAyari{Tablo: tablo, Yakala: &yakala.Yakalayici{}}, adaylar[0])
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if err := k.PreStart(); err != nil {
		t.Fatal(err)
	}
	giris, _ := k.Inbound().Get("kart")
	h, ok := giris.(interface {
		NewConnectionEx(context.Context, net.Conn, M.Socksaddr, M.Socksaddr, N.CloseHandlerFunc)
	})
	if !ok {
		t.Fatalf("tun girişi bağlantı almıyor: %T", giris)
	}
	sor := func(hedef netip.AddrPort, sure time.Duration) string {
		c, s := net.Pipe()
		defer c.Close()
		go h.NewConnectionEx(ctx, s, M.SocksaddrFrom(adaylar[0].Addr(), 50000), M.SocksaddrFromNetIP(hedef), nil)
		_ = c.SetDeadline(time.Now().Add(sure))
		b, _ := io.ReadAll(c)
		return string(b)
	}
	// Durak, sing-tun'un DNS adresidir: her kapısındaki TCP, DNS akışı sayılır.
	if b := sor(netip.AddrPortFrom(adaylar[0].Addr().Next(), yakala.BekciPortu), time.Second); b == yakala.BekciCevabi {
		t.Error("durak bekçiye cevap verdi; sing-box durağı artık DNS'e ayırmıyor olabilir")
	}
	hedef := netip.AddrPortFrom(tablo.BekciAdresi(), yakala.BekciPortu)
	if b := sor(hedef, 2*time.Second); b != yakala.BekciCevabi {
		t.Fatalf("%v: bekçi cevabı = %q", hedef, b)
	}
}
