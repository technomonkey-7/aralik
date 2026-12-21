package sansurcu

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"testing"
	"time"
)

// bolenBaglanti ilk Write'ı verilen noktalardan ayrı Write'lara böler;
// net.Pipe parça sınırlarını koruduğu için sansürcü bunları ayrı parça görür.
type bolenBaglanti struct {
	net.Conn
	kesim []int
	bitti bool
}

func (b *bolenBaglanti) Write(p []byte) (int, error) {
	if b.bitti || len(b.kesim) == 0 {
		return b.Conn.Write(p)
	}
	b.bitti = true
	onceki, toplam := 0, 0
	for _, k := range append(append([]int{}, b.kesim...), len(p)) {
		if k > len(p) || k <= onceki {
			continue
		}
		n, err := b.Conn.Write(p[onceki:k])
		toplam += n
		if err != nil {
			return toplam, err
		}
		onceki = k
	}
	return toplam, nil
}

// el sıkışma bağlanıp TLS el sıkışmasını dener.
func elSikisma(t *testing.T, s *Sansurcu, ad, sni string, ip int, sure time.Duration, kesim ...int) error {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), sure)
	defer iptal()
	c, err := s.Cevir(ctx, "tcp", net.JoinHostPort(s.Adresler(ad)[ip].String(), "443"))
	if err != nil {
		return err
	}
	defer c.Close()
	tc := tls.Client(&bolenBaglanti{Conn: c, kesim: kesim}, &tls.Config{ServerName: sni, RootCAs: s.Kok()})
	return tc.HandshakeContext(ctx)
}

func TestSansurcu(t *testing.T) {
	const sure = 300 * time.Millisecond
	s := Yeni(t, Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: Superonline()})

	t.Run("tek parça sessiz", func(t *testing.T) {
		t.Parallel()
		err := elSikisma(t, s, "yasak.test", "yasak.test", 0, sure)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("cevap gelmemeliydi, hata = %v", err)
		}
	})
	t.Run("1 bayt bölme geçer", func(t *testing.T) {
		t.Parallel()
		if err := elSikisma(t, s, "yasak.test", "yasak.test", 0, 2*sure, 1); err != nil {
			t.Fatalf("el sıkışma başarısız: %v", err)
		}
	})
	t.Run("5 bayt bölme geçmez", func(t *testing.T) {
		t.Parallel()
		err := elSikisma(t, s, "yasak.test", "yasak.test", 0, sure, 5)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("cevap gelmemeliydi, hata = %v", err)
		}
	})
	t.Run("serbest ad açık", func(t *testing.T) {
		t.Parallel()
		for _, kesim := range [][]int{nil, {1}, {5}} {
			if err := elSikisma(t, s, "serbest.test", "serbest.test", 0, 2*sure, kesim...); err != nil {
				t.Fatalf("kesim %v: %v", kesim, err)
			}
		}
	})
	t.Run("alt alan yasak", func(t *testing.T) {
		t.Parallel()
		err := elSikisma(t, s, "www.yasak.test", "www.yasak.test", 0, sure)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("hata = %v", err)
		}
	})
	t.Run("zararsız ad yasak IP'de açık", func(t *testing.T) {
		t.Parallel()
		// aynı IP, başka SNI: sertifika o ada üretilir, kök geçerli.
		if err := elSikisma(t, s, "yasak.test", "zararsiz.test", 0, 2*sure); err != nil {
			t.Fatalf("hata = %v", err)
		}
	})
}

func TestSahteSertifika(t *testing.T) {
	s := Yeni(t, Kural{Yasak: []string{"yasak.test"}, Tepki: "sahte-sertifika"})
	err := elSikisma(t, s, "yasak.test", "yasak.test", 0, time.Second)
	if err == nil {
		t.Fatal("ad uyuşmazlığı hatası bekleniyordu")
	}
	if !strings.Contains(err.Error(), "btk.gov.tr") {
		t.Fatalf("hata sertifika adını taşımalı: %v", err)
	}
	// sertifika yine de test kökünden imzalı: yalnız ad hatası var.
	if strings.Contains(err.Error(), "unknown authority") {
		t.Fatalf("zincir geçerli olmalıydı: %v", err)
	}
}

func TestRST(t *testing.T) {
	s := Yeni(t, Kural{Yasak: []string{"yasak.test"}, Tepki: "rst"})
	err := elSikisma(t, s, "yasak.test", "yasak.test", 0, time.Second)
	if !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("ECONNRESET bekleniyordu: %v", err)
	}
	if err := elSikisma(t, s, "serbest.test", "serbest.test", 0, time.Second); err != nil {
		t.Fatalf("serbest ad: %v", err)
	}
}

func TestIPEngeli(t *testing.T) {
	s := Yeni(t, Kural{Yasak: []string{"yasak.test"}, Tepki: "ip"})
	ctx, iptal := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer iptal()
	basla := time.Now()
	_, err := s.Cevir(ctx, "tcp", net.JoinHostPort(s.Adresler("yasak.test")[0].String(), "443"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("zaman aşımı bekleniyordu: %v", err)
	}
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("net.Error zaman aşımı bekleniyordu: %v", err)
	}
	if time.Since(basla) < 150*time.Millisecond {
		t.Fatal("ctx bitene kadar beklemeliydi")
	}
	// ikinci IP çalışır.
	if err := elSikisma(t, s, "yasak.test", "yasak.test", 1, time.Second); err != nil {
		t.Fatalf("ikinci IP: %v", err)
	}
}

func TestKapat(t *testing.T) {
	s := Yeni(t, Kural{})
	s.Kapat("olu.test")
	for ip := 0; ip < 2; ip++ {
		for _, sni := range []string{"olu.test", "zararsiz.test"} {
			err := elSikisma(t, s, "olu.test", sni, ip, 200*time.Millisecond)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("ip %d sni %s: hata = %v", ip, sni, err)
			}
		}
	}
	if err := elSikisma(t, s, "diri.test", "diri.test", 0, time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestKuralDegis(t *testing.T) {
	s := Yeni(t, Kural{Yasak: []string{"x.test"}, Tepki: "rst"})
	if err := elSikisma(t, s, "x.test", "x.test", 0, time.Second); !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("önce rst: %v", err)
	}
	s.KuralDegis(Kural{})
	if err := elSikisma(t, s, "x.test", "x.test", 0, time.Second); err != nil {
		t.Fatalf("kural kalkınca açık olmalı: %v", err)
	}
}

func TestSunucuKusuru(t *testing.T) {
	s := Yeni(t, Kural{})
	ip := s.Adresler("archive.test")[0]
	s.SunucuKusuru(netip.PrefixFrom(ip, 32), func(p [][]byte) bool { return len(p) > 1 && len(p[0]) == 1 })
	if err := elSikisma(t, s, "archive.test", "archive.test", 0, time.Second, 1); !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("1 bayt bölünce RST bekleniyordu: %v", err)
	}
	if err := elSikisma(t, s, "archive.test", "archive.test", 0, time.Second, 2); err != nil {
		t.Fatalf("2 bayt bölünce açık olmalı: %v", err)
	}
	if err := elSikisma(t, s, "archive.test", "archive.test", 1, time.Second, 1); err != nil {
		t.Fatalf("önek dışı IP açık olmalı: %v", err)
	}
}

func TestAdresler(t *testing.T) {
	s := Yeni(t, Kural{})
	a := s.Adresler("ornek.test")
	if len(a) != 2 || a[0] == a[1] || !a[0].Is4() {
		t.Fatalf("adresler = %v", a)
	}
	b := Yeni(t, Kural{}).Adresler("ornek.test")
	if a[0] != b[0] || a[1] != b[1] {
		t.Fatal("adresler belirlenimli olmalı")
	}
	if c := s.Adresler("baska.test"); c[0] == a[0] || c[1] == a[1] {
		t.Fatal("farklı adlar farklı IP almalı")
	}
}

func TestCozuculer(t *testing.T) {
	s := Yeni(t, Kural{})
	ctx := context.Background()
	d := s.DuzCozucu()
	if s.Ad() == "" || d.Ad() == "" || s.Ad() == d.Ad() {
		t.Fatalf("adlar: %q %q", s.Ad(), d.Ad())
	}
	dogru, err := s.Coz(ctx, "z.test")
	if err != nil || len(dogru) != 2 {
		t.Fatalf("Coz: %v %v", dogru, err)
	}
	s.Zehirle("z.test", netip.MustParseAddr("127.0.0.1"))
	zehir, _ := d.Coz(ctx, "z.test")
	if len(zehir) != 1 || zehir[0] != netip.MustParseAddr("127.0.0.1") {
		t.Fatalf("zehirli = %v", zehir)
	}
	if diger, _ := d.Coz(ctx, "baska.test"); len(diger) != 2 {
		t.Fatalf("zehirsiz ad doğru dönmeli: %v", diger)
	}
	if hep, _ := s.Coz(ctx, "z.test"); len(hep) != 2 {
		t.Fatalf("şifreli çözücü hep doğru: %v", hep)
	}
}

func TestSuperonline(t *testing.T) {
	f := Superonline()
	if f([][]byte{make([]byte, 3), make([]byte, 50)}) {
		t.Error("3 baytlık ilk parça görülmemeli")
	}
	if !f([][]byte{make([]byte, 5), make([]byte, 50)}) {
		t.Error("5 baytlık ilk parça görülmeli")
	}
}

func TestYavaslat(t *testing.T) {
	s := Yeni(t, Kural{})
	s.Yavaslat("yavas.test", 300*time.Millisecond)
	// gecikmeden kısa sürede cevap gelmez: sessiz gibi görünür
	if err := elSikisma(t, s, "yavas.test", "yavas.test", 0, 150*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("gecikme içinde cevap gelmemeliydi: %v", err)
	}
	basla := time.Now()
	if err := elSikisma(t, s, "yavas.test", "yavas.test", 1, 3*time.Second); err != nil {
		t.Fatalf("beklenince açılmalıydı: %v", err)
	}
	if gecen := time.Since(basla); gecen < 300*time.Millisecond {
		t.Fatalf("cevap gecikmeden önce geldi: %v", gecen)
	}
	// alt alan da yavaş; başka ad ve aynı IP'de başka SNI hızlı
	if err := elSikisma(t, s, "www.yavas.test", "www.yavas.test", 0, 150*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("alt alan da yavaş olmalı: %v", err)
	}
	for _, d := range [][2]string{{"hizli.test", "hizli.test"}, {"yavas.test", "zararsiz.test"}} {
		if err := elSikisma(t, s, d[0], d[1], 0, time.Second); err != nil {
			t.Fatalf("%v hızlı olmalı: %v", d, err)
		}
	}
}

func TestEngelle(t *testing.T) {
	s := Yeni(t, Kural{})
	s.Engelle(s.Adresler("a.test")[1])
	if err := elSikisma(t, s, "a.test", "a.test", 1, 200*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("engelli IP'ye TCP kurulmamalıydı: %v", err)
	}
	if err := elSikisma(t, s, "a.test", "a.test", 0, time.Second); err != nil {
		t.Fatalf("diğer IP açık olmalı: %v", err)
	}
}

func TestKendiSertifikasi(t *testing.T) {
	s := Yeni(t, Kural{})
	s.KendiSertifikasi("kardes.test")
	var sert *tls.CertificateVerificationError
	if err := elSikisma(t, s, "kardes.test", "baska.test", 0, time.Second); !errors.As(err, &sert) {
		t.Fatalf("başka adla gelen el sıkışmada sunucu kendi sertifikasını vermeliydi: %v", err)
	}
	if err := elSikisma(t, s, "kardes.test", "kardes.test", 0, time.Second); err != nil {
		t.Fatalf("kendi adıyla açılmalı: %v", err)
	}
	if err := elSikisma(t, s, "diger.test", "baska.test", 0, time.Second); err != nil {
		t.Fatalf("başka sunucular SNI'a göre sertifika vermeye devam etmeli: %v", err)
	}
}

func baglan80(t *testing.T, s *Sansurcu, ad, istek string) (string, error) {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), time.Second)
	defer iptal()
	c, err := s.Cevir(ctx, "tcp", netip.AddrPortFrom(s.Adresler(ad)[0], 80).String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := io.WriteString(c, istek); err != nil {
		return "", err
	}
	b := make([]byte, 64)
	n, err := c.Read(b)
	return string(b[:n]), err
}

func TestDuzHTTP(t *testing.T) {
	s := Yeni(t, Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: Superonline()})
	istek := "POST / HTTP/1.1\r\nHost: %s\r\nContent-Length: 0\r\n\r\n"
	if c, err := baglan80(t, s, "serbest.test", fmt.Sprintf(istek, "serbest.test")); err != nil || !strings.HasPrefix(c, "HTTP/1.1 200") {
		t.Fatalf("serbest: %q, %v", c, err)
	}
	if n := s.Istekler("serbest.test"); n != 1 {
		t.Fatalf("serbest.test %d istek gördü", n)
	}
	if c, err := baglan80(t, s, "yasak.test", fmt.Sprintf(istek, "yasak.test")); err == nil {
		t.Fatalf("yasak: %q, cevap beklenmezdi", c)
	}
	if n := s.Istekler("yasak.test"); n != 0 {
		t.Fatalf("yasak.test'in sunucusuna %d istek ulaştı", n)
	}
}

func TestHamSunucu(t *testing.T) {
	s := Yeni(t, Kural{})
	s.HamSunucu("posta.test", "220 merhaba\r\n")
	s.KapaliKapi("posta.test", 8443)
	ip := s.Adresler("posta.test")[0]
	c, err := s.Cevir(context.Background(), "tcp", netip.AddrPortFrom(ip, 25).String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	b := make([]byte, 13)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "220 merhaba\r\n" {
		t.Fatalf("selam: %q, %v", b, err)
	}
	io.WriteString(c, "yankı")
	if _, err := io.ReadFull(c, b[:6]); err != nil || string(b[:6]) != "yankı" {
		t.Fatalf("yankı: %q, %v", b[:6], err)
	}
	if _, err := s.Cevir(context.Background(), "tcp", netip.AddrPortFrom(ip, 8443).String()); err == nil {
		t.Fatal("kapalı kapıya bağlanıldı")
	}
}
