package motor

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"aralik/internal/yakala"
)

// aSor motorun DNS'ine ad'ın A kaydını sorar.
func aSor(t *testing.T, m *Motor, ad string) netip.Addr {
	t.Helper()
	q := dnsmessage.Message{Header: dnsmessage.Header{ID: 7, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(ad + "."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}}
	b, err := q.Pack()
	if err != nil {
		t.Fatal(err)
	}
	c, err := m.cevap.Cevapla(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	var y dnsmessage.Message
	if err := y.Unpack(c); err != nil {
		t.Fatal(err)
	}
	for _, r := range y.Answers {
		if a, ok := r.Body.(*dnsmessage.AResource); ok {
			return netip.AddrFrom4(a.A)
		}
	}
	return netip.Addr{}
}

// Yayın sunucusunun adı "engelsiz" çıksa da karta çekilmeli: yutulan cevap
// ancak orada fark edilir.
func TestYayinSunucusuKarttanGecer(t *testing.T) {
	o := kur(t)
	if err := o.m.d.YayinYaz(o.m.b.Ag(), "yayin.test", o.an); err != nil {
		t.Fatal(err)
	}
	if ip := aSor(t, o.m, "yayin.test"); !sahteAralik.Contains(ip) {
		t.Fatalf("DNS %v verdi", ip)
	}
	if !slices.Contains(o.m.rotaAdlari(), "yayin.test") || o.m.rotaTemiz("yayin.test") {
		t.Fatal("gerçek adresi karta yönlenmiyor")
	}
	if d := o.m.Durum(); !d.IPTV || d.Yayin != 1 || d.YayinEngelli != 1 {
		t.Fatalf("%+v", d)
	}
	if err := o.m.d.IPTVYaz(false); err != nil {
		t.Fatal(err)
	}
	if o.m.engelli("yayin.test") || slices.Contains(o.m.rotaAdlari(), "yayin.test") {
		t.Fatal("ayar kapalıyken de karışıyor")
	}
	if d := o.m.Durum(); d.IPTV || d.Yayin != 0 || d.YayinEngelli != 0 {
		t.Fatalf("%+v", d)
	}
}

// Tanınan sunucunun adı yalnız bellekte durur; yol, kullanıcı adı ve şifre hiçbir yere yazılmaz.
func TestYayinKaydaVeGunlugeGirmez(t *testing.T) {
	o := kur(t)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "{}") })}
	go s.Serve(l)
	defer s.Close()
	o.m.b.T.Cevir = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp4", l.Addr().String())
	}
	ist, kart := net.Pipe()
	defer ist.Close()
	go o.m.yak.TCP(t.Context(), kart, func() error { return nil }, yakala.Akis{Hedef: netip.MustParseAddrPort("203.0.113.5:80")})
	ist.SetDeadline(time.Now().Add(10 * time.Second))
	io.WriteString(ist, "GET /player_api.php?username=kullaniciadi&password=cokgizli HTTP/1.1\r\nHost: yayin.test\r\n\r\n")
	if r, err := http.ReadResponse(bufio.NewReader(ist), nil); err != nil || r.StatusCode != 200 {
		t.Fatalf("%+v, %v", r, err)
	}
	if !o.m.engelli("yayin.test") {
		t.Fatal("sunucu tanınmadı")
	}
	if err := o.m.d.Kaydet(); err != nil {
		t.Fatal(err)
	}
	o.mu.Lock()
	metin := strings.Join(o.gunluk, "\n") + dosyaOku(t, o.yol)
	ayrinti := strings.Join(o.ayrinti, "\n")
	o.mu.Unlock()
	for _, gizli := range []string{"yayin.test", "kullaniciadi", "cokgizli"} {
		if strings.Contains(metin, gizli) {
			t.Errorf("%q yazılmış", gizli)
		}
	}
	for _, gizli := range []string{"kullaniciadi", "cokgizli", "player_api"} { // adı yazılabilir
		if strings.Contains(ayrinti, gizli) {
			t.Errorf("%q ayrıntılı kayda yazılmış", gizli)
		}
	}
}

func dosyaOku(t *testing.T, yol string) string {
	t.Helper()
	b, err := os.ReadFile(yol)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
