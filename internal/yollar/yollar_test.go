package yollar

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"aralik/internal/sansurcu"
	"aralik/internal/yontem"
)

// kayitci her Write'ı ayrı parça olarak saklar.
type kayitci struct{ parcalar [][]byte }

func (k *kayitci) Write(p []byte) (int, error) {
	k.parcalar = append(k.parcalar, append([]byte(nil), p...))
	return len(p), nil
}

func (k *kayitci) uzunluklar() []int {
	var u []int
	for _, p := range k.parcalar {
		u = append(u, len(p))
	}
	return u
}

func (k *kayitci) birlesik() []byte { return bytes.Join(k.parcalar, nil) }

// yakalayici ilk Write'ı saklayıp hata verir; ClientHello'yu ele geçirmek için.
type yakalayici struct {
	net.Conn
	ilk []byte
}

func (y *yakalayici) Write(p []byte) (int, error) {
	y.ilk = append([]byte(nil), p...)
	return 0, errors.New("yakalandı")
}
func (y *yakalayici) Read([]byte) (int, error)         { return 0, io.EOF }
func (y *yakalayici) Close() error                     { return nil }
func (y *yakalayici) SetDeadline(time.Time) error      { return nil }
func (y *yakalayici) SetReadDeadline(time.Time) error  { return nil }
func (y *yakalayici) SetWriteDeadline(time.Time) error { return nil }

func gercekHello(t testing.TB, sni string) []byte {
	t.Helper()
	y := &yakalayici{}
	tls.Client(y, &tls.Config{ServerName: sni, InsecureSkipVerify: true}).Handshake()
	if len(y.ilk) < 5 || y.ilk[0] != 0x16 {
		t.Fatalf("ClientHello yakalanamadı: % x", y.ilk)
	}
	return y.ilk
}

func yontemOlustur(t testing.TB, kimlik string) yontem.Yontem {
	t.Helper()
	y, err := yontem.Coz(kimlik)
	if err != nil {
		t.Fatal(err)
	}
	return y
}

func esit(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSNI(t *testing.T) {
	k := gercekHello(t, "yasak.test")
	ad, bas, son, ok := SNI(k)
	if !ok || ad != "yasak.test" || string(k[bas:son]) != "yasak.test" {
		t.Fatalf("SNI = %q %d %d %v", ad, bas, son, ok)
	}
	if _, _, _, ok := SNI(k[:20]); ok {
		t.Error("kısaltılmış kayıtta ok olmamalı")
	}
}

func TestYolla(t *testing.T) {
	k := gercekHello(t, "yasak.test")
	n := len(k)
	_, bas, son, _ := SNI(k)
	orta := bas + (son-bas)/2

	cases := []struct {
		ad    string
		y     yontem.Yontem
		istek []int
	}{
		{"dogrudan", yontem.Dogrudan(), []int{n}},
		{"bol:2", yontemOlustur(t, "bol:2"), []int{2, n - 2}},
		{"bol:1,40", yontemOlustur(t, "bol:1,40"), []int{1, 39, n - 40}},
		{"sni:0", yontemOlustur(t, "sni:0"), []int{orta, n - orta}},
		{"sni:-2", yontemOlustur(t, "sni:-2"), []int{orta - 2, n - orta + 2}},
		{"aşan kesim", yontemOlustur(t, "bol:99999"), []int{n}},
		{"aşan ikinci kesim", yontemOlustur(t, "bol:2,99999"), []int{2, n - 2}},
		{"sni eksi taşma", yontemOlustur(t, "sni:-99999"), []int{n}},
	}
	for _, c := range cases {
		t.Run(c.ad, func(t *testing.T) {
			var w kayitci
			if err := Yolla(&w, k, c.y); err != nil {
				t.Fatal(err)
			}
			if got := w.uzunluklar(); !esit(got, c.istek) {
				t.Fatalf("parça uzunlukları = %v, istenen %v", got, c.istek)
			}
			if !bytes.Equal(w.birlesik(), k) {
				t.Error("birleşen bayt özgünden farklı")
			}
		})
	}
}

func TestSNIYokBasGibi(t *testing.T) {
	k := append([]byte{0x16, 3, 1, 0, 40}, make([]byte, 40)...)
	var w kayitci
	y := yontemOlustur(t, "sni:3")
	if err := Yolla(&w, k, y); err != nil {
		t.Fatal(err)
	}
	if got := w.uzunluklar(); !esit(got, []int{3, len(k) - 3}) {
		t.Fatalf("uzunluklar = %v", got)
	}
}

func TestKayitBol(t *testing.T) {
	k := gercekHello(t, "yasak.test")
	var w kayitci
	if err := Yolla(&w, k, yontemOlustur(t, "kayit:1")); err != nil {
		t.Fatal(err)
	}
	b := w.birlesik()
	if len(b) != len(k)+5 {
		t.Fatalf("uzunluk = %d, istenen %d", len(b), len(k)+5)
	}
	// iki kayıt da geçerli başlıkla başlar, gövdeler birleşince özgün gövde
	var govde []byte
	pos := 0
	var sayi int
	for pos < len(b) {
		if b[pos] != 0x16 || b[pos+1] != k[1] || b[pos+2] != k[2] {
			t.Fatalf("kayıt %d başlığı bozuk: % x", sayi, b[pos:pos+5])
		}
		uz := int(b[pos+3])<<8 | int(b[pos+4])
		govde = append(govde, b[pos+5:pos+5+uz]...)
		pos += 5 + uz
		sayi++
	}
	if sayi != 2 {
		t.Fatalf("kayıt sayısı = %d", sayi)
	}
	if !bytes.Equal(govde, k[5:]) {
		t.Error("gövdeler birleşince özgün gövde değil")
	}
	if b[3] != 0 || b[4] != 1 {
		t.Errorf("ilk kayıt gövdesi 1 bayt olmalı: % x", b[:5])
	}
}

func TestKayitBolVeSNI(t *testing.T) {
	k := gercekHello(t, "yasak.test")
	y := yontemOlustur(t, "sni:0")
	y.KayitBol = 1
	var w kayitci
	if err := Yolla(&w, k, y); err != nil {
		t.Fatal(err)
	}
	b := w.birlesik()
	_, bas, son, _ := SNI(k)
	orta := bas + (son-bas)/2 + 5
	if got := w.uzunluklar(); !esit(got, []int{orta, len(b) - orta}) {
		t.Fatalf("uzunluklar = %v, ilk parça %d olmalı", got, orta)
	}
}

func TestGecikme(t *testing.T) {
	k := gercekHello(t, "yasak.test")
	y := yontemOlustur(t, "bol:1,5;g=30ms")
	var w kayitci
	t0 := time.Now()
	if err := Yolla(&w, k, y); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(t0); d < 55*time.Millisecond {
		t.Errorf("iki gecikme beklenmeliydi, geçen %v", d)
	}
}

// parcaliOkuyucu her Read'de bir sonraki parçayı verir.
type parcaliOkuyucu struct{ parcalar [][]byte }

func (p *parcaliOkuyucu) Read(b []byte) (int, error) {
	if len(p.parcalar) == 0 {
		return 0, io.EOF
	}
	n := copy(b, p.parcalar[0])
	if n < len(p.parcalar[0]) {
		p.parcalar[0] = p.parcalar[0][n:]
	} else {
		p.parcalar = p.parcalar[1:]
	}
	return n, nil
}

func TestBuyukAcilis(t *testing.T) {
	kayit := append([]byte{0x16, 3, 1, 0x07, 0x03}, make([]byte, 1795)...)
	r := &parcaliOkuyucu{parcalar: [][]byte{kayit[:1400], kayit[1400:]}}
	got, err := KayitOku(r)
	if err != nil || len(got) != 1800 || !bytes.Equal(got, kayit) {
		t.Fatalf("KayitOku = %d bayt, %v", len(got), err)
	}
	var w kayitci
	if err := Yolla(&w, got, yontemOlustur(t, "bol:2")); err != nil {
		t.Fatal(err)
	}
	if u := w.uzunluklar(); !esit(u, []int{2, 1798}) {
		t.Fatalf("uzunluklar = %v", u)
	}
}

func TestKayitSonrasiniOkumaz(t *testing.T) {
	kayit := append([]byte{0x16, 3, 1, 0, 3}, 1, 2, 3)
	r := strings.NewReader(string(kayit) + "SONRAKI")
	got, err := KayitOku(r)
	if err != nil || !bytes.Equal(got, kayit) {
		t.Fatalf("KayitOku = %x, %v", got, err)
	}
	if r.Len() != len("SONRAKI") {
		t.Errorf("kayıt ötesi okundu, kalan %d", r.Len())
	}
}

func TestTLSDegil(t *testing.T) {
	istek := "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n"
	got, err := KayitOku(strings.NewReader(istek))
	if !errors.Is(err, ErrTLSDegil) {
		t.Fatalf("hata = %v", err)
	}
	if string(got) != istek {
		t.Errorf("okunan bayt kayboldu: %q", got)
	}
	// parça parça gelirse de ilk okunanlar kaybolmaz
	got, err = KayitOku(&parcaliOkuyucu{parcalar: [][]byte{[]byte("GE"), []byte("T /")}})
	if !errors.Is(err, ErrTLSDegil) || !strings.HasPrefix(istek, string(got)) || len(got) < 1 {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestKayitEksik(t *testing.T) {
	kayit := append([]byte{0x16, 3, 1, 0, 50}, make([]byte, 10)...)
	got, err := KayitOku(bytes.NewReader(kayit))
	if !errors.Is(err, io.ErrUnexpectedEOF) || !bytes.Equal(got, kayit) {
		t.Errorf("got %d bayt, %v", len(got), err)
	}
	got, err = KayitOku(bytes.NewReader([]byte{0x16, 3}))
	if !errors.Is(err, io.ErrUnexpectedEOF) || len(got) != 2 {
		t.Errorf("başlık eksik: %d bayt, %v", len(got), err)
	}
	if _, err = KayitOku(bytes.NewReader(nil)); err != io.EOF {
		t.Errorf("boş girdi: %v", err)
	}
}

// ilkYazimiYolla ilk Write'ı (ClientHello) Yolla ile yollayan bağlantıdır.
type ilkYazimiYolla struct {
	net.Conn
	y     yontem.Yontem
	bitti bool
	hata  error
}

func (c *ilkYazimiYolla) Write(p []byte) (int, error) {
	if c.bitti {
		return c.Conn.Write(p)
	}
	c.bitti = true
	if err := Yolla(c.Conn, p, c.y); err != nil {
		c.hata = err
		return 0, err
	}
	return len(p), nil
}

func uctanUca(t *testing.T, s *sansurcu.Sansurcu, kimlik string, sure time.Duration) error {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), sure)
	defer iptal()
	var cev Cevirici = s.Cevir
	c, err := cev(ctx, "tcp", net.JoinHostPort(s.Adresler("yasak.test")[0].String(), "443"))
	if err != nil {
		return err
	}
	defer c.Close()
	sar := &ilkYazimiYolla{Conn: c, y: yontemOlustur(t, kimlik)}
	tc := tls.Client(sar, &tls.Config{ServerName: "yasak.test", RootCAs: s.Kok()})
	return tc.HandshakeContext(ctx)
}

func TestUctanUca(t *testing.T) {
	s := sansurcu.Yeni(t, sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: sansurcu.Superonline()})
	t.Run("bol:2 geçer", func(t *testing.T) {
		t.Parallel()
		if err := uctanUca(t, s, "bol:2", 2*time.Second); err != nil {
			t.Fatalf("el sıkışma başarısız: %v", err)
		}
	})
	t.Run("dogrudan geçmez", func(t *testing.T) {
		t.Parallel()
		err := uctanUca(t, s, "dogrudan", 300*time.Millisecond)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("el sıkışma tamamlanmamalıydı: %v", err)
		}
	})
}

func FuzzSNI(f *testing.F) {
	f.Add(gercekHello(f, "yasak.test"))
	f.Add(gercekHello(f, ""))
	f.Add([]byte{0x16, 3, 1, 0, 0})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		ad, bas, son, ok := SNI(b)
		if ok && (bas < 0 || son > len(b) || bas > son || string(b[bas:son]) != ad) {
			t.Fatalf("tutarsız sonuç: %q %d %d", ad, bas, son)
		}
	})
}

// birlestiren, gerçek makinede görüleni taklit eder: 3 ms'den kısa arayla gelen yazmalar
// yolda (antivirüs süzgeci, ağ yığını) tek pakette birleşir.
type birlestiren struct {
	parcalar [][]byte
	son      time.Time
}

func (b *birlestiren) Write(p []byte) (int, error) {
	if n := len(b.parcalar); n > 0 && time.Since(b.son) < 3*time.Millisecond {
		b.parcalar[n-1] = append(b.parcalar[n-1], p...)
	} else {
		b.parcalar = append(b.parcalar, append([]byte(nil), p...))
	}
	b.son = time.Now()
	return len(p), nil
}

func TestParcalarYoldaBirlesmez(t *testing.T) {
	kayit := append([]byte{0x16, 3, 1, 0, 100}, make([]byte, 100)...)
	for _, k := range []string{"bol:1", "bol:2", "bol:1,40"} {
		y, err := yontem.Coz(k)
		if err != nil {
			t.Fatal(err)
		}
		var b birlestiren
		if err := Yolla(&b, kayit, y); err != nil {
			t.Fatal(err)
		}
		if len(b.parcalar) != len(y.Bolme)+1 {
			t.Errorf("%s: %d parça ulaştı, %d olmalı", k, len(b.parcalar), len(y.Bolme)+1)
		}
	}
}

func TestAcilisOku(t *testing.T) {
	kayit := func(b []byte) []byte { return append([]byte{0x16, 3, 1, byte(len(b) >> 8), byte(len(b))}, b...) }
	ileti := append([]byte{1, 0, 1, 44}, make([]byte, 300)...) // ClientHello, 300 bayt
	tek := kayit(ileti)
	cok := slices.Concat(kayit(ileti[:2]), kayit(ileti[2:100]), kayit(ileti[100:]))
	for ad, g := range map[string][]byte{"tek": tek, "çok": cok} {
		r := bytes.NewReader(append(bytes.Clone(g), "fazla"...))
		b, err := AcilisOku(r)
		if err != nil || !bytes.Equal(b, g) || r.Len() != 5 {
			t.Errorf("%s: %d bayt, kalan %d, %v", ad, len(b), r.Len(), err)
		}
	}
	// Bitmeyen ileti sınırsız okunmaz.
	sonsuz := []byte{1, 0xff, 0xff, 0xff}
	if b, err := AcilisOku(bytes.NewReader(bytes.Repeat(kayit(append(sonsuz, make([]byte, 1000)...)), 1000))); err == nil || len(b) > 80<<10 {
		t.Errorf("%d bayt, %v", len(b), err)
	}
	if b, err := AcilisOku(strings.NewReader("\x00ikili")); !errors.Is(err, ErrTLSDegil) || string(b) != "\x00ikili" {
		t.Errorf("%q, %v", b, err)
	}
}
