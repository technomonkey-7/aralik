package yakala

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const yayinAdi = "yayin.test"

// yayinOrtami Xtream sunucusunu ve önündeki hattı taklit eder: yut doğruysa
// normal soketten gelen yönlendirme cevapları hiç ulaşmaz, küçük pencereliden ulaşır.
type yayinOrtami struct {
	*ortam
	mu     sync.Mutex
	yut    bool
	istek  []string // sunucunun gördüğü istekler ("GET /yol")
	kucuk  int      // küçük pencereyle açılan bağlantı
	normal int      // normal bağlantı (80)
	tls    int      // 443'e deneme
	acik   int      // sunucuda süren istek
	isle   http.HandlerFunc
}

func kurYayin(t *testing.T, yut bool, isle http.HandlerFunc) *yayinOrtami {
	t.Helper()
	o := &yayinOrtami{ortam: kur(t), yut: yut, isle: isle}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.mu.Lock()
		o.istek = append(o.istek, r.Method+" "+r.RequestURI)
		o.acik++
		o.mu.Unlock()
		defer func() { o.mu.Lock(); o.acik--; o.mu.Unlock() }()
		if o.isle != nil {
			o.isle(w, r)
			return
		}
		if yayinYolu(r.URL.Path) {
			http.Redirect(w, r, "http://203.0.113.9/canli?anahtar=1", http.StatusFound)
			return
		}
		io.WriteString(w, `{"liste":1}`)
	}))
	t.Cleanup(func() { s.CloseClientConnections(); s.Close() })
	baglan := func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp4", s.Listener.Addr().String())
	}
	o.y.B.T.Cevir = func(ctx context.Context, _, adres string) (net.Conn, error) {
		o.mu.Lock()
		defer o.mu.Unlock()
		if strings.HasSuffix(adres, ":443") {
			o.tls++
			return nil, fmt.Errorf("443 kapalı")
		}
		o.normal++
		c, err := baglan(ctx)
		if err == nil && o.yut {
			c = &yutan{Conn: c}
		}
		return c, err
	}
	o.y.Kucuk = func(ctx context.Context, _, _ string) (net.Conn, error) {
		o.mu.Lock()
		o.kucuk++
		o.mu.Unlock()
		return baglan(ctx)
	}
	o.y.IPTV = o.y.B.D.IPTV
	o.y.yayinBekle = 300 * time.Millisecond
	return o
}

// yutan yönlendirme cevabını yutan hattır: okuyan sonsuza dek bekler.
type yutan struct{ net.Conn }

func (y *yutan) Read(p []byte) (int, error) {
	for {
		n, err := y.Conn.Read(p)
		if err == nil && bytes.Contains(p[:n], []byte("302 Found")) {
			continue
		}
		return n, err
	}
}

func (o *yayinOrtami) say() (normal, kucuk, tls int, istek []string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.normal, o.kucuk, o.tls, slices.Clone(o.istek)
}

func sahteAkis(kapi uint16) Akis {
	return Akis{Hedef: netip.AddrPortFrom(sahte, kapi), Ad: yayinAdi}
}

func (o *yayinOrtami) engelli() bool { return o.y.B.D.YayinEngelli("ev", yayinAdi) }

const (
	girisIstegi = "GET /player_api.php?username=ad&password=gizli HTTP/1.1\r\nHost: yayin.test\r\n\r\n"
	kanalIstegi = "GET /live/ad/gizli/599.ts HTTP/1.1\r\nHost: yayin.test\r\n\r\n"
)

func TestYayinYutulanCevapGelirVeOgrenilir(t *testing.T) {
	o := kurYayin(t, true, nil)
	for i := range 2 {
		basla := time.Now()
		r, err := o.http(sahteAkis(80), kanalIstegi)
		if err != nil || r.StatusCode != 302 || r.Header.Get("Location") != "http://203.0.113.9/canli?anahtar=1" {
			t.Fatalf("%d: %+v, %v", i, r, err)
		}
		if i == 1 && time.Since(basla) > o.y.yayinBekle {
			t.Fatal("öğrenilen sunucuda yine beklendi")
		}
	}
	// İlkinde bir normal, bir küçük pencereli; ikincisinde yalnız küçük pencereli.
	if _, k, _, l := o.say(); len(l) != 3 || k != 2 || !o.engelli() {
		t.Fatalf("istekler %v, küçük %d, kayıt %v", l, k, o.engelli())
	}
	if l := o.y.Yayinlar(); len(l) != 1 || l[0] != (Yayin{Ad: yayinAdi, Engelli: true}) {
		t.Fatalf("%+v", l)
	}
}

func TestYayinEngelsizseDegismez(t *testing.T) {
	o := kurYayin(t, false, nil)
	for range 2 {
		if r, err := o.http(sahteAkis(80), kanalIstegi); err != nil || r.StatusCode != 302 {
			t.Fatalf("%+v, %v", r, err)
		}
	}
	if _, k, _, _ := o.say(); k != 0 || o.engelli() {
		t.Fatalf("engelsiz sunucuda küçük pencere %d kez kullanıldı, kayıt %v", k, o.engelli())
	}
	if l := o.y.Yayinlar(); len(l) != 1 || l[0].Engelli {
		t.Fatalf("%+v", l)
	}
}

// Programlar listeyi ve yayını aynı bağlantıdan isteyebilir.
func TestYayinAyniBaglantida(t *testing.T) {
	o := kurYayin(t, true, nil)
	c, _ := o.ac(sahteAkis(80))
	br := bufio.NewReader(c)
	for _, d := range []struct {
		istek string
		kod   int
	}{{girisIstegi, 200}, {kanalIstegi, 302}, {girisIstegi, 200}, {kanalIstegi, 302}} {
		io.WriteString(c, d.istek)
		r, err := http.ReadResponse(br, nil)
		if err != nil || r.StatusCode != d.kod {
			t.Fatalf("%q: %+v, %v", d.istek[:20], r, err)
		}
		io.Copy(io.Discard, r.Body)
	}
	if _, k, _, _ := o.say(); k != 2 {
		t.Fatalf("küçük pencere %d kez: yalnız yayın isteğinde olmalı", k)
	}
}

// Sunucu yönlendirmeden yayınlıyor ve yavaş başlıyor: küçük pencerede yayın
// izlenmez, normal yola dönülmeli ve engelli sayılmamalı.
func TestYayinDogrudanAkis(t *testing.T) {
	veri := bytes.Repeat([]byte("yayin"), 100_000)
	var ilk atomic.Bool
	o := kurYayin(t, false, func(w http.ResponseWriter, _ *http.Request) {
		if ilk.CompareAndSwap(false, true) {
			time.Sleep(600 * time.Millisecond) // yalnız ilk istek gecikir
		}
		w.Write(veri)
	})
	r, err := o.http(sahteAkis(80), kanalIstegi)
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("%+v, %v", r, err)
	}
	if b, err := io.ReadAll(r.Body); err != nil || !bytes.Equal(b, veri) {
		t.Fatalf("%d bayt, %v", len(b), err)
	}
	if _, _, _, l := o.say(); o.engelli() || len(l) != 3 { // yavaş, küçük pencere, normal
		t.Fatalf("engelli sayıldı: %v, istekler %v", o.engelli(), l)
	}
	// Doğrudan yayınladığı görüldü: sonraki istek yavaş da başlasa kesilmez.
	ilk.Store(false)
	_, _, _, once := o.say()
	if r, err := o.http(sahteAkis(80), kanalIstegi); err != nil || r.StatusCode != 200 {
		t.Fatalf("%+v, %v", r, err)
	}
	if _, _, _, sonra := o.say(); len(sonra)-len(once) != 1 {
		t.Fatalf("ikinci yayında %d istek gitti", len(sonra)-len(once))
	}
}

func TestYayinYenidenSorar(t *testing.T) {
	o := kurYayin(t, true, nil)
	if err := o.y.B.D.YayinYaz("ev", yayinAdi, time.Now()); err != nil {
		t.Fatal(err)
	}
	kucuk, n := o.y.Kucuk, 0
	o.y.Kucuk = func(ctx context.Context, a, b string) (net.Conn, error) {
		c, err := kucuk(ctx, a, b)
		if n++; n < 3 {
			c = &yutan{Conn: c}
		}
		return c, err
	}
	if r, err := o.http(sahteAkis(80), kanalIstegi); err != nil || r.StatusCode != 302 || n != 3 {
		t.Fatalf("%d denemede %+v, %v", n, r, err)
	}
}

func TestYayinPOSTTekKez(t *testing.T) {
	o := kurYayin(t, true, func(_ http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body) // okunmazsa istemcinin gittiği fark edilmez
		<-r.Context().Done()
	})
	c, _ := o.ac(sahteAkis(80))
	io.WriteString(c, "POST /live/ad/gizli/599.ts HTTP/1.1\r\nHost: yayin.test\r\nContent-Length: 3\r\n\r\nbir")
	time.Sleep(4 * o.y.yayinBekle)
	if _, k, _, l := o.say(); k != 0 || len(l) != 1 {
		t.Fatalf("POST yeniden soruldu: %v", l)
	}
}

func TestYayinKapaliyken(t *testing.T) {
	for ad, yap := range map[string]func(o *yayinOrtami) error{
		"ayar kapalı": func(o *yayinOrtami) error { return o.y.B.D.IPTVYaz(false) },
		"hariç":       func(o *yayinOrtami) error { return o.y.B.D.HaricEkle(yayinAdi) },
	} {
		t.Run(ad, func(t *testing.T) {
			o := kurYayin(t, true, nil)
			if err := o.y.B.D.YayinYaz("ev", yayinAdi, time.Now()); err != nil {
				t.Fatal(err)
			}
			if err := yap(o); err != nil {
				t.Fatal(err)
			}
			c, _ := o.ac(sahteAkis(80))
			io.WriteString(c, kanalIstegi)
			c.SetReadDeadline(time.Now().Add(4 * o.y.yayinBekle))
			if n, err := c.Read(make([]byte, 1)); err == nil {
				t.Fatalf("cevap geldi (%d bayt): Aralık karışmamalıydı", n)
			}
			if _, k, _, _ := o.say(); k != 0 || o.y.YayinMi(yayinAdi) || len(o.y.Yayinlar()) != 0 {
				t.Fatalf("küçük pencere %d, yayın mı %v", k, o.y.YayinMi(yayinAdi))
			}
		})
	}
}

func TestYayinAdresiAynenGider(t *testing.T) {
	o := kurYayin(t, true, nil)
	for _, yol := range []string{
		"/player_api.php?username=a%2Bb&password=x;y%zz&action=get_live_streams",
		"/live/a%2Bb/x%2Fy/599.m3u8",
	} {
		r, err := o.http(sahteAkis(80), "GET "+yol+" HTTP/1.1\r\nHost: yayin.test\r\n\r\n")
		if err != nil || r.StatusCode >= 400 {
			t.Fatalf("%s: %+v, %v", yol, r, err)
		}
		if _, _, _, l := o.say(); l[len(l)-1] != "GET "+yol {
			t.Errorf("sunucu %q gördü, istenen %q", l[len(l)-1], yol)
		}
	}
}

// Hesaplar tek bağlantılı olabiliyor: izleyici kanalı kapatınca sunucudaki de kapanmalı.
func TestYayinIzleyiciGidince(t *testing.T) {
	o := kurYayin(t, false, func(w http.ResponseWriter, r *http.Request) {
		for r.Context().Err() == nil {
			w.Write(make([]byte, 1024))
			w.(http.Flusher).Flush()
			time.Sleep(5 * time.Millisecond)
		}
	})
	c, _ := o.ac(sahteAkis(80))
	io.WriteString(c, kanalIstegi)
	if _, err := io.ReadFull(c, make([]byte, 4096)); err != nil {
		t.Fatal(err)
	}
	c.Close()
	bekle(t, "sunucudaki yayının kapanması", func() bool { o.mu.Lock(); defer o.mu.Unlock(); return o.acik == 0 })
}

func TestYayinBaskaKapi(t *testing.T) {
	o := kurYayin(t, true, nil)
	r, err := o.http(sahteAkis(8080), strings.Replace(kanalIstegi, "yayin.test", "yayin.test:8080", 1))
	if err != nil || r.StatusCode != 302 || !o.engelli() {
		t.Fatalf("%+v, %v, kayıt %v", r, err, o.engelli())
	}
}

// Tanınan sunucunun 443'ü sınanmaz: "temiz" çıkarsa yayın isteği karta hiç gelmezdi.
func TestYayinSunucusuSinanmaz(t *testing.T) {
	o := kurYayin(t, false, nil)
	for range 3 {
		if r, err := o.http(sahteAkis(80), girisIstegi); err != nil || r.StatusCode != 200 {
			t.Fatalf("%+v, %v", r, err)
		}
	}
	time.Sleep(200 * time.Millisecond)
	if _, _, tls, _ := o.say(); tls != 0 || o.y.B.Temiz(yayinAdi) || !o.y.YayinMi(yayinAdi) {
		t.Fatalf("443'e %d deneme, temiz %v", tls, o.y.B.Temiz(yayinAdi))
	}
}

func TestYayinGercekIP(t *testing.T) {
	o := kurYayin(t, true, nil)
	r, err := o.http(Akis{Hedef: netip.MustParseAddrPort("203.0.113.5:80")}, kanalIstegi)
	if err != nil || r.StatusCode != 302 || !o.engelli() {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestYayinTanima(t *testing.T) {
	for yol, want := range map[string]bool{
		"/player_api.php?username=a&password=b":   true,
		"/panel_api.php?username=a&password=b":    true,
		"/get.php?username=a&password=b&type=m3u": true,
		"/xmltv.php?username=a&password=b":        true,
		"/live/a/b/5.ts":                          true,
		"/movie/a/b/5.mkv":                        true,
		"/series/a/b/5":                           true,
		"/timeshift/a/b/60/2026-12-20:10-00/5.ts": true,
		"/get.php?id=5":                           false,
		"/live/haber/spor/fenerbahce-galatasaray": false,
		"/movie/2024/aksiyon/15.html":             false,
		"/a/b/5.ts":                               false, // yalnız tanınan sunucuda yayındır
		"/":                                       false,
	} {
		ilk := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: yayin.test\r\n\r\n", yol)
		if got := yayinIstegi([]byte(ilk)); got != want {
			t.Errorf("%s: %v, beklenen %v", yol, got, want)
		}
	}
	if yayinIstegi([]byte("GET /live/a/b/5.ts HTTP/1.1\r\nHost : bozuk\r\n\r\n")) {
		t.Error("Go'nun okuyamadığı istek aktarıcıya verilirdi: eski yoldan gitmeli")
	}
	if !yayinYolu("/a/b/5.ts") || !yayinYolu("/a/b/5") || yayinYolu("/player_api.php") {
		t.Error("yayın yolu yanlış tanındı")
	}
}

// Program önce logoları isterse sunucu daha tanınmamıştır. 443'ü olmayan ad o
// sırada "temiz" sayılırsa DNS gerçek adresi verir ve yayın isteği karta hiç gelmez.
func TestYayinOnceLogoIstenirse(t *testing.T) {
	for _, acik := range []bool{true, false} {
		o := kurYayin(t, true, nil)
		o.y.B.HTTPBekle = o.y.B.D.IPTV
		if err := o.y.B.D.IPTVYaz(acik); err != nil {
			t.Fatal(err)
		}
		r, err := o.http(sahteAkis(80), "GET /logolar/599.png HTTP/1.1\r\nHost: yayin.test\r\n\r\n")
		if err != nil || r.StatusCode != 200 {
			t.Fatalf("%+v, %v", r, err)
		}
		bekle(t, "sınama", func() bool { _, _, tls, _ := o.say(); return tls > 0 })
		o.y.B.Bitir()
		if o.y.B.Temiz(yayinAdi) == acik {
			t.Fatalf("IPTV açık: %v, ad temiz sayıldı: %v", acik, acik)
		}
	}
}
