package yollar

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestIstekOku(t *testing.T) {
	istek := "GET /a?b=1 HTTP/1.1\r\nHost: yasak.test\r\n\r\n"
	for ad, r := range map[string]io.Reader{
		"tek okuma":   strings.NewReader(istek + "gövde"),
		"bayt bayt":   iotest.OneByteReader(strings.NewReader(istek + "gövde")),
		"iki parçada": io.MultiReader(strings.NewReader(istek[:20]), strings.NewReader(istek[20:])),
	} {
		b, err := IstekOku(r)
		if err != nil || !strings.HasPrefix(string(b), istek) {
			t.Errorf("%s: %q, %v", ad, b, err)
		}
		// Okunan fazlalık kaybolmamalı: b + r'de kalan = gönderilen.
		kalan, _ := io.ReadAll(r)
		if ad != "iki parçada" && string(b)+string(kalan) != istek+"gövde" {
			t.Errorf("%s: bayt kayboldu: %q + %q", ad, b, kalan)
		}
	}
}

func TestIstekOkuHTTPDegil(t *testing.T) {
	ham := "\x00\x01ikili protokol"
	b, err := IstekOku(strings.NewReader(ham))
	if !errors.Is(err, ErrHTTPDegil) || string(b) != ham {
		t.Fatalf("%q, %v", b, err)
	}
	uzun := "GET / HTTP/1.1\r\nX: " + strings.Repeat("a", 20<<10)
	b, err = IstekOku(strings.NewReader(uzun))
	if !errors.Is(err, ErrHTTPDegil) || len(b) > 16<<10 || !strings.HasPrefix(uzun, string(b)) {
		t.Fatalf("uzun başlık: %d bayt, %v", len(b), err)
	}
	b, err = IstekOku(strings.NewReader("GET / HT"))
	if err == nil || string(b) != "GET / HT" {
		t.Fatalf("yarım istek: %q, %v", b, err)
	}
}

func TestHTTPSe(t *testing.T) {
	ist := func(satir, ana string) []byte {
		return []byte(satir + "\r\nUser-Agent: x\r\nHost: " + ana + "\r\n\r\n")
	}
	for _, d := range []struct {
		istek []byte
		ad    string
		hedef string // boş = yönlendirilmez
	}{
		{ist("GET /yol/a?b=1&c=2 HTTP/1.1", "yasak.test"), "", "https://yasak.test/yol/a?b=1&c=2"},
		{ist("HEAD / HTTP/1.0", "yasak.test:80"), "", "https://yasak.test/"},
		{ist("GET / HTTP/1.1", "baska.test"), "yasak.test", "https://yasak.test/"}, // bilinen ad önce gelir
		{ist("GET http://yasak.test/x HTTP/1.1", "yasak.test"), "", "https://yasak.test/x"},
		{ist("POST / HTTP/1.1", "yasak.test"), "", ""},
		{ist("GET / HTTP/1.1", "93.184.215.14"), "", ""},
		{ist("GET / HTTP/1.1", "[2001:db8::1]"), "", ""},
		{ist("GET / HTTP/1.1", "kötü ad"), "", ""},
		{ist("GET / HTTP/1.1", "yasak.test:8080"), "", ""},
		{ist("GET * HTTP/1.1", "yasak.test"), "", ""},
		{[]byte("GET / HTTP/1.1\r\n\r\n"), "", ""},
	} {
		c, ok := HTTPSe(d.istek, d.ad)
		if ok != (d.hedef != "") {
			t.Errorf("%q: ok=%v", d.istek, ok)
			continue
		}
		if ok && (!bytes.HasPrefix(c, []byte("HTTP/1.1 301 ")) || !bytes.Contains(c, []byte("\r\nLocation: "+d.hedef+"\r\n")) || !bytes.HasSuffix(c, []byte("\r\n\r\n"))) {
			t.Errorf("%q: %q", d.istek, c)
		}
	}
}

func TestHTTPSeBaslikKacagi(t *testing.T) {
	// İstekten gelen hiçbir şey cevaba yeni başlık satırı sokamaz.
	for _, ham := range []string{
		"GET /a\rLocation:x HTTP/1.1\r\nHost: yasak.test\r\n\r\n",
		"GET /a\nSet-Cookie:x HTTP/1.1\r\nHost: yasak.test\r\n\r\n",
		"GET /\x00 HTTP/1.1\r\nHost: yasak.test\r\n\r\n",
	} {
		if c, ok := HTTPSe([]byte(ham), ""); ok {
			t.Errorf("%q yönlendirildi: %q", ham, c)
		}
	}
}

func FuzzHTTPSe(f *testing.F) {
	f.Add([]byte("GET /a HTTP/1.1\r\nHost: yasak.test\r\n\r\n"), "")
	f.Add([]byte("HEAD  HTTP/1.1\r\nhost:\r\n\r\n"), "a.b")
	f.Fuzz(func(t *testing.T, b []byte, ad string) {
		c, ok := HTTPSe(b, ad)
		if !ok {
			return
		}
		// Tam bir cevap: sabit sayıda satır, denetim karakteri yok.
		if n := strings.Count(string(c), "\r\n"); n != 6 || strings.Count(string(c), "\n") != 6 || strings.Count(string(c), "\r") != 6 {
			t.Fatalf("cevap bozuk (%d satır): %q", n, c)
		}
	})
}

func TestEngelSayfasi(t *testing.T) {
	bas := func(kod, konum string) string {
		return "HTTP/1.1 " + kod + "\r\nContent-Length: 0\r\nLocation: " + konum + "\r\n\r\n"
	}
	for cevap, engel := range map[string]bool{
		bas("307 Temporary Redirect", "http://aidiyet.esb.org.tr/landpage?ms=http://www.flickr.com"): true, // 17.12.2026, Superonline
		bas("302 Found", "http://195.175.254.2/"):                                                    true,
		bas("302 Found", "https://www.btk.gov.tr/x"):                                                 true,
		strings.ToLower(bas("302 Found", "http://AIDIYET.ESB.ORG.TR")):                               true,
		bas("301 Moved", "https://www.flickr.com/"):                                                  false,
		bas("301 Moved", "http://site.test/?u=aidiyet.esb.org.tr"):                                   false,
		bas("301 Moved", "http://xesb.org.tr/"):                                                      false,
		bas("301 Moved", "/goreli"):                                                                  false,
		bas("200 OK", "http://aidiyet.esb.org.tr/"):                                                  false,
		"HTTP/1.1 200 OK\r\n\r\naidiyet.esb.org.tr":                                                  false,
		"ikili": false,
		"":      false,
	} {
		if g := EngelSayfasi([]byte(cevap)); g != engel {
			t.Errorf("%q: %v", cevap, g)
		}
	}
}

func TestHost(t *testing.T) {
	for istek, ad := range map[string]string{
		"GET / HTTP/1.1\r\nhost: Yasak.Test:80\r\n\r\n": "yasak.test",
		"POST / HTTP/1.1\r\nHost: yasak.test\r\n\r\n":   "yasak.test",
		"GET / HTTP/1.1\r\nHost: 93.184.215.14\r\n\r\n": "",
		"GET / HTTP/1.1\r\nHost: a b.test\r\n\r\n":      "",
		"GET / HTTP/1.1\r\n\r\n":                        "",
		"\x00\x01":                                      "",
	} {
		if a := Host([]byte(istek)); a != ad {
			t.Errorf("%q: %q, beklenen %q", istek, a, ad)
		}
	}
}
