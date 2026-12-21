package yollar

import (
	"bytes"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

// ErrHTTPDegil ilk baytların düz bir HTTP/1 isteği olmadığını bildirir.
var ErrHTTPDegil = errors.New("ilk baytlar bir HTTP isteği değil")

const istekEnFazla = 16 << 10

var baslikSonu = []byte("\r\n\r\n")

// IstekOku r'den HTTP isteğini başlık sonuna kadar okur (en çok 16 KB). Son
// okumada gelen gövde baytları da döner; hiçbir bayt kaybolmaz. HTTP değilse
// ya da başlık sığmıyorsa ErrHTTPDegil, yarım kalırsa okuma hatası döner; iki
// durumda da o ana kadar okunanlar verilir.
func IstekOku(r io.Reader) ([]byte, error) {
	buf := make([]byte, istekEnFazla)
	n := 0
	for n < len(buf) {
		m, err := r.Read(buf[n:])
		aranan := max(0, n-len(baslikSonu)+1)
		n += m
		if bytes.Contains(buf[aranan:n], baslikSonu) && yontemGibi(buf[:n]) {
			return buf[:n], nil
		}
		if n > 0 && !yontemGibi(buf[:n]) {
			return buf[:n], ErrHTTPDegil
		}
		if err != nil {
			return buf[:n], unexpected(err)
		}
	}
	return buf, ErrHTTPDegil
}

// yontemGibi baytların HTTP yöntem adıyla başladığını (ya da başlayabileceğini) söyler.
func yontemGibi(b []byte) bool {
	for i, c := range b {
		switch {
		case c == ' ':
			return i > 0
		case i == 20, (c < 'A' || c > 'Z') && c != '-':
			return false
		}
	}
	return true
}

// HTTPSe istek GET ya da HEAD ise onu aynı adresin https hâline yollayan hazır
// cevabı verir. ad boşsa Host başlığı kullanılır. Gövdeli yöntemler, IP
// adresleri, başka kapılar ve bozuk istekler yönlendirilmez. Cevap
// önbelleklenmez: engel kalkınca site yine http ile açılabilsin.
func HTTPSe(istek []byte, ad string) ([]byte, bool) {
	bas, _, ok := bytes.Cut(istek, baslikSonu)
	if !ok {
		return nil, false
	}
	satirlar := strings.Split(string(bas), "\r\n")
	p := strings.Split(satirlar[0], " ")
	if len(p) != 3 || (p[0] != "GET" && p[0] != "HEAD") || !strings.HasPrefix(p[2], "HTTP/1.") {
		return nil, false
	}
	ana, kapi, _ := strings.Cut(hostBasligi(satirlar[1:]), ":")
	if kapi != "" && kapi != "80" {
		return nil, false
	}
	if ad == "" {
		ad = ana
	}
	if !AlanAdi(ad) {
		return nil, false
	}
	yol := p[1]
	if len(yol) > 7 && strings.EqualFold(yol[:7], "http://") {
		if i := strings.IndexByte(yol[7:], '/'); i >= 0 {
			yol = yol[7+i:]
		} else {
			yol = "/"
		}
	}
	if !strings.HasPrefix(yol, "/") || strings.ContainsFunc(yol, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return nil, false
	}
	return []byte("HTTP/1.1 301 Moved Permanently\r\nLocation: https://" + ad + yol +
		"\r\nContent-Length: 0\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n"), true
}

// engelAdlari sağlayıcıların düz HTTP'de yönlendirdiği engel sayfalarıdır (alt adlarıyla).
var engelAdlari = []string{"esb.org.tr", "btk.gov.tr", "195.175.254.2"}

// EngelSayfasi cevabın başının, sitenin değil sağlayıcının engel sayfasına
// yönlendirme olduğunu söyler.
func EngelSayfasi(cevap []byte) bool {
	bas, _, _ := bytes.Cut(cevap, baslikSonu)
	satirlar := strings.Split(string(bas), "\r\n")
	p := strings.SplitN(satirlar[0], " ", 3)
	if len(p) < 2 || !strings.HasPrefix(strings.ToUpper(p[0]), "HTTP/1.") || !strings.HasPrefix(p[1], "3") {
		return false
	}
	for _, s := range satirlar[1:] {
		k, v, ok := strings.Cut(s, ":")
		if !ok || !strings.EqualFold(k, "Location") {
			continue
		}
		u, err := url.Parse(strings.TrimSpace(v))
		if err != nil {
			return false
		}
		ana := strings.ToLower(u.Hostname())
		return slices.ContainsFunc(engelAdlari, func(e string) bool { return ana == e || strings.HasSuffix(ana, "."+e) })
	}
	return false
}

// Host isteğin Host başlığındaki alan adını küçük harfle verir; başlık yoksa
// ya da alan adı değilse (IP, bozuk) boş döner.
func Host(istek []byte) string {
	bas, _, _ := bytes.Cut(istek, baslikSonu)
	satirlar := strings.Split(string(bas), "\r\n")
	ad, _, _ := strings.Cut(hostBasligi(satirlar[1:]), ":")
	if !AlanAdi(ad) {
		return ""
	}
	return strings.ToLower(ad)
}

func hostBasligi(satirlar []string) string {
	for _, s := range satirlar {
		if k, v, ok := strings.Cut(s, ":"); ok && strings.EqualFold(k, "Host") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// AlanAdi s'nin IP olmayan, en az iki etiketli bir alan adı olduğunu söyler.
func AlanAdi(s string) bool {
	if len(s) > 253 || !strings.Contains(s, ".") || strings.HasPrefix(s, ".") || strings.Contains(s, "..") {
		return false
	}
	if _, err := netip.ParseAddr(s); err == nil {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '_')
	})
}
