package cozucu

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func ips(s ...string) []netip.Addr {
	var r []netip.Addr
	for _, x := range s {
		r = append(r, netip.MustParseAddr(x))
	}
	return r
}

func TestZehirli(t *testing.T) {
	tablo := []struct {
		ad       string
		duz, doh []netip.Addr
		beklenen bool
	}{
		{"loopback-genel", ips("127.0.0.1"), ips("151.101.64.84"), true},
		{"btk-engel", ips("195.175.254.2"), ips("151.101.64.84"), true},
		{"btk-engel-bos-doh", ips("195.175.254.2"), nil, true},
		{"turknet-engel", ips("193.192.98.41", "193.192.98.41"), ips("162.159.138.232"), true},
		{"turknet-engel-bos-doh", ips("193.192.98.41"), nil, true},
		{"turknet-agindaki-cdn", ips("193.192.103.242"), ips("2.16.168.57"), false},
		{"sifir", ips("0.0.0.0"), ips("151.101.64.84"), true},
		{"ozel-aralik", ips("10.1.2.3"), ips("151.101.64.84"), true},
		{"cdn-farkli", ips("151.101.0.1"), ips("151.101.64.84"), false},
		{"ikisi-loopback", ips("127.0.0.1"), ips("127.0.0.1"), false},
		{"ikisi-yerel-ag", ips("192.168.1.5"), ips("192.168.1.5"), false},
		{"duz-bos-doh-dolu", nil, ips("151.101.64.84"), true},
		{"ikisi-bos", nil, nil, false},
		{"doh-bos-duz-genel", ips("151.101.0.1"), nil, false},
	}
	for _, c := range tablo {
		if got := Zehirli(c.duz, c.doh); got != c.beklenen {
			t.Errorf("%s: Zehirli=%v, beklenen %v", c.ad, got, c.beklenen)
		}
	}
}

type sahte struct {
	ad  string
	ipl []netip.Addr
	err error
	n   *int
}

func (s sahte) Ad() string { return s.ad }
func (s sahte) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	if s.n != nil {
		*s.n++
	}
	return s.ipl, s.err
}

type askida struct{ ad string }

func (a askida) Ad() string { return a.ad }
func (a askida) Coz(ctx context.Context, _ string) ([]netip.Addr, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestSiraliKisaBaglamdaYedegiDener(t *testing.T) {
	// Cevaplayıcı şifreli DNS'e 1,5 sn verir; ilk sunucu takılırsa yedek yine
	// de o süre içinde sorulmalı.
	ctx, iptal := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer iptal()
	r, err := Sirali(askida{"cloudflare"}, sahte{ad: "quad9", ipl: ips("9.9.9.9")}).Coz(ctx, "ornek.com")
	if err != nil || len(r) != 1 || r[0].String() != "9.9.9.9" {
		t.Fatalf("ilk sunucu takılınca yedek yetişmedi: %v %v", r, err)
	}
}

func TestSiraliBitmisSure(t *testing.T) {
	// Süresi bitmiş soru "ad yok" demek değildir: boş cevap değil hata dönmeli.
	ctx, iptal := context.WithCancel(context.Background())
	iptal()
	if r, err := Sirali(sahte{ad: "a", ipl: ips("1.2.3.4")}).Coz(ctx, "a.com"); err == nil {
		t.Fatalf("hata beklenir: %v", r)
	}
}

func TestSirali(t *testing.T) {
	ctx := context.Background()
	r, err := Sirali(sahte{ad: "a", err: errors.New("x")}, sahte{ad: "b", ipl: ips("1.2.3.4")}).Coz(ctx, "ornek.com")
	if err != nil || len(r) != 1 || r[0].String() != "1.2.3.4" {
		t.Fatalf("yedek kullanılmadı: %v %v", r, err)
	}
	n := 0
	r, err = Sirali(sahte{ad: "a"}, sahte{ad: "b", ipl: ips("1.2.3.4"), n: &n}).Coz(ctx, "yok.example")
	if err != nil || len(r) != 0 || n != 0 {
		t.Fatalf("NXDOMAIN hata sayılmamalı: %v %v n=%d", r, err, n)
	}
	if _, err = Sirali(sahte{err: errors.New("x")}, sahte{err: errors.New("y")}).Coz(ctx, "a.com"); err == nil {
		t.Fatal("hepsi hatalıysa hata beklenir")
	}
}

// yanit, sorguya göre DNS cevabı kurar.
func yanit(sorgu []byte, rcode dnsmessage.RCode, kayitlar func(q dnsmessage.Question) []dnsmessage.Resource) ([]byte, error) {
	var m dnsmessage.Message
	if err := m.Unpack(sorgu); err != nil {
		return nil, err
	}
	m.Header.Response = true
	m.Header.RCode = rcode
	if rcode == dnsmessage.RCodeSuccess {
		m.Answers = kayitlar(m.Questions[0])
	}
	return m.Pack()
}

func kayitSeti(q dnsmessage.Question) []dnsmessage.Resource {
	h := func(n string, t dnsmessage.Type) dnsmessage.ResourceHeader {
		return dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(n), Type: t, Class: dnsmessage.ClassINET, TTL: 60}
	}
	r := []dnsmessage.Resource{{Header: h(q.Name.String(), dnsmessage.TypeCNAME),
		Body: &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName("hedef.ornek.com.")}}}
	if q.Type == dnsmessage.TypeA {
		r = append(r,
			dnsmessage.Resource{Header: h("hedef.ornek.com.", dnsmessage.TypeA), Body: &dnsmessage.AResource{A: [4]byte{1, 2, 3, 4}}},
			dnsmessage.Resource{Header: h("hedef.ornek.com.", dnsmessage.TypeA), Body: &dnsmessage.AResource{A: [4]byte{5, 6, 7, 8}}},
			// zincir dışı kayıt yok sayılmalı
			dnsmessage.Resource{Header: h("baska.com.", dnsmessage.TypeA), Body: &dnsmessage.AResource{A: [4]byte{9, 9, 9, 9}}})
	}
	return r
}

func TestDoH(t *testing.T) {
	mod := "ok"
	sunucu := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/dns-message" {
			http.Error(w, "tür", 400)
			return
		}
		g, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/dns-message")
		switch mod {
		case "bozuk":
			w.Write([]byte("bu dns değil"))
		case "nx":
			b, _ := yanit(g, dnsmessage.RCodeNameError, nil)
			w.Write(b)
		case "servfail":
			b, _ := yanit(g, dnsmessage.RCodeServerFailure, nil)
			w.Write(b)
		default:
			b, _ := yanit(g, dnsmessage.RCodeSuccess, kayitSeti)
			w.Write(b)
		}
	}))
	defer sunucu.Close()
	c := DoH("test", sunucu.URL+"/dns-query", netip.MustParseAddr("127.0.0.1"), sunucu.Client())
	if c.Ad() != "test" {
		t.Fatal("ad")
	}
	ctx := context.Background()

	r, err := c.Coz(ctx, "www.ornek.com")
	if err != nil || len(r) != 2 || r[0].String() != "1.2.3.4" || r[1].String() != "5.6.7.8" {
		t.Fatalf("beklenen iki IP, gelen %v, %v", r, err)
	}
	mod = "bozuk"
	if _, err = c.Coz(ctx, "www.ornek.com"); err == nil {
		t.Fatal("bozuk gövdede hata beklenir")
	}
	mod = "nx"
	if r, err = c.Coz(ctx, "yok.ornek.com"); err != nil || len(r) != 0 {
		t.Fatalf("NXDOMAIN boş ve hatasız olmalı: %v %v", r, err)
	}
	mod = "servfail"
	if _, err = c.Coz(ctx, "www.ornek.com"); err == nil {
		t.Fatal("SERVFAIL hata olmalı")
	}
}

func TestDoHSabitler(t *testing.T) {
	// nil istemci: adı çözmeden, verilen IP'ye bağlanır; sertifika adı url'dekine göre doğrulanır.
	// Sahte sertifika güvenilmediği için hata beklenir, ama sistem DNS'ine sorulmamalı
	// ("dns.yok.invalid" çözülemez; çözmeye çalışsaydı hata metni "no such host" içerirdi).
	sunucu := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer sunucu.Close()
	ap := netip.MustParseAddrPort(strings.TrimPrefix(sunucu.URL, "https://"))
	c := DoH("t", "https://dns.yok.invalid:"+strconv.Itoa(int(ap.Port()))+"/dns-query", ap.Addr(), nil)
	ctx, iptal := context.WithTimeout(context.Background(), 3*time.Second)
	defer iptal()
	_, err := c.Coz(ctx, "a.com")
	if err == nil || strings.Contains(err.Error(), "no such host") {
		t.Fatalf("bağlantı IP'ye sabitlenmeli, sertifika hatası beklenir: %v", err)
	}
}

func TestDuz(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 1500)
		for {
			n, a, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if b, err := yanit(buf[:n], dnsmessage.RCodeSuccess, kayitSeti); err == nil {
				pc.WriteTo(b, a)
			}
		}
	}()
	c := Duz(netip.MustParseAddrPort(pc.LocalAddr().String()))
	r, err := c.Coz(context.Background(), "www.ornek.com")
	if err != nil || len(r) != 2 {
		t.Fatalf("beklenen iki IP: %v %v", r, err)
	}
}

func TestKardes(t *testing.T) {
	// Google'ın ön yüz sunucuları ailenin bütün adlarına geçerli sertifika verir.
	for _, ad := range []string{"googleapis.com", "google.com", "google.com.tr", "ggpht.com", "googleusercontent.com",
		"gstatic.com", "ytimg.com", "ampproject.org", "googletagmanager.com", "google-analytics.com"} {
		if Kardes[ad] == "" {
			t.Errorf("%s ailede olmalı", ad)
		}
	}
	// Video sunucuları bölgeseldir: kardeş adresle açılmaz.
	if _, ok := Kardes["googlevideo.com"]; ok {
		t.Error("googlevideo.com ailede olmamalı")
	}
	if Kardes["googleapis.com"] != "www.googleapis.com" {
		t.Errorf("googleapis.com kanıtlanmış kardeşini korumalı: %q", Kardes["googleapis.com"])
	}
	for ad, hedef := range Kardes {
		if hedef == ad {
			t.Errorf("%s kendi kardeşi olamaz", ad)
		}
	}
}
