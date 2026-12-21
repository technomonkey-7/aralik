package yakala

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http/httpguts"

	"aralik/internal/yollar"
)

// IPTV (Xtream) yayınları. Sunucu yayın isteğine, yayının yerini söyleyen kısa
// bir yönlendirmeyle cevap verir; Superonline'da bu cevap yutuluyor. İsteği
// yollayan soketin alış penceresi küçükse cevap küçük parçalarla gelir ve geçer
// (20.12.2026'da ölçüldü). Pencere sonradan büyümediği için yalnız yayın
// isteğinde kullanılır; listeler normal soketle iner.

const (
	// yayinBekleme yayın isteğinin cevabının beklendiği süredir; ölçülen
	// cevaplar 0,2-1,2 sn'de geldi.
	yayinBekleme = 3 * time.Second
	// Küçük pencereyle en çok kaç kez sorulur: cevap arada bir (1/74) yine kayboldu.
	bilinenDeneme, yeniDeneme = 3, 2
	// kucukGovde küçük pencereden beklenecek en büyük cevaptır.
	kucukGovde   = 64 << 10
	yayinciEnCok = 64
)

// yayinKapilari 80 dışında, Xtream sunucularının sık kullandığı kapılardır.
// Yalnız bunlarda isteğe bakılır: başka kapıda sunucu önce konuşuyor olabilir.
var yayinKapilari = map[uint16]bool{8000: true, 8080: true, 8880: true, 2052: true, 2082: true, 2086: true, 2095: true, 25461: true}

const dosyaNo = `\d+(?:\.(?:ts|m3u8|mkv|mp4|avi|mov|flv|wmv|mpe?g|m4v|webm|3gp))?$`

var (
	// yayinTanir yalnız Xtream sunucusuna gidecek adreslerdir; sunucu bunlardan tanınır.
	yayinTanir = regexp.MustCompile(`^/(?:live|movie|series)/[^/]+/[^/]+/` + dosyaNo + `|^/timeshift/.+/` + dosyaNo)
	// yayinAdresi tanınan sunucuda yayın isteği olan adreslerdir.
	yayinAdresi = regexp.MustCompile(`^/(?:live|movie|series|timeshift)/|^/[^/]+/[^/]+/` + dosyaNo)

	errBaglanti = errors.New("sunucuya bağlanılamadı")
	sessiz      = log.New(io.Discard, "", 0) // net/http'nin kendi günlüğü adres yazabilir
)

func yayinYolu(yol string) bool { return yayinAdresi.MatchString(yol) }

var errIstekBozuk = errors.New("aktarıcının kabul etmeyeceği istek")

// istekCoz isteği http.Server'ın okuyacağı gibi okur. Onun 400 ile geri
// çevireceği istek hatadır: öylesi aktarıcıya verilmez, olduğu gibi taşınır.
func istekCoz(ilk []byte) (*http.Request, error) {
	r, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(ilk)))
	if err != nil {
		return nil, err
	}
	if r.ProtoMajor != 1 || r.ProtoAtLeast(1, 1) && r.Host == "" || !httpguts.ValidHostHeader(r.Host) {
		return nil, errIstekBozuk
	}
	for ad, l := range r.Header {
		if !httpguts.ValidHeaderFieldName(ad) || slices.ContainsFunc(l, func(v string) bool { return !httpguts.ValidHeaderFieldValue(v) }) {
			return nil, errIstekBozuk
		}
	}
	return r, nil
}

func istekOkunur(ilk []byte) bool {
	_, err := istekCoz(ilk)
	return err == nil
}

// yayinIstegi isteğin bir Xtream sunucusuna gittiğini söyler.
func yayinIstegi(ilk []byte) bool {
	r, err := istekCoz(ilk)
	if err != nil {
		return false
	}
	switch yol := r.URL.EscapedPath(); yol {
	case "/player_api.php", "/panel_api.php":
		return true
	case "/get.php", "/xmltv.php":
		return strings.Contains(r.URL.RawQuery, "username=")
	default:
		return yayinTanir.MatchString(yol)
	}
}

// Yayin tanınmış bir yayın sunucusudur.
type Yayin struct {
	Ad      string
	Engelli bool // yayın cevapları bu ağda yutuluyor; Aralık açıyor
}

// yayincilar bu çalışmada tanınan sunuculardır; yalnız bellekte durur.
type yayincilar struct {
	mu sync.Mutex
	l  map[string]yayinci
}

type yayinci struct {
	son time.Time
	// dogrudan: sunucu yönlendirmeden yayınlıyor. Küçük pencere ona yaramaz
	// (yayın yavaş gelirdi) ve yavaş başlayabilir: beklemesi sınırlanmaz.
	dogrudan bool
}

func (l *yayincilar) al(ad string) (yayinci, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	x, ok := l.l[ad]
	return x, ok
}

func (l *yayincilar) gor(ad string, dogrudan bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.l == nil {
		l.l = map[string]yayinci{}
	}
	x, ok := l.l[ad]
	if !ok && len(l.l) >= yayinciEnCok {
		eski := ""
		for a, y := range l.l {
			if eski == "" || y.son.Before(l.l[eski].son) {
				eski = a
			}
		}
		delete(l.l, eski)
	}
	l.l[ad] = yayinci{son: time.Now(), dogrudan: x.dogrudan || dogrudan}
}

func (y *Yakalayici) ag() string {
	if y.B.Ag == nil {
		return ""
	}
	return y.B.Ag()
}

// yayinAcik ada yayın için karışılıp karışılmayacağını söyler.
func (y *Yakalayici) yayinAcik(ad string) bool {
	return ad != "" && y.Kucuk != nil && y.B.D != nil && y.IPTV != nil && y.IPTV() && !y.haric(ad)
}

// YayinMi adın tanınmış bir yayın sunucusu olduğunu söyler. Trafiği karttan
// geçmelidir: yayın isteği ancak orada görülür.
func (y *Yakalayici) YayinMi(ad string) bool {
	ad = strings.ToLower(strings.TrimSuffix(ad, "."))
	if !y.yayinAcik(ad) {
		return false
	}
	_, ok := y.yayincilar.al(ad)
	return ok || y.B.D.YayinEngelli(y.ag(), ad)
}

// Yayinlar tanınan sunuculardır: önce bu ağda engelli olanlar, sonra en son
// kullanılanlar.
func (y *Yakalayici) Yayinlar() []Yayin {
	if y.B.D == nil {
		return nil
	}
	son := map[string]time.Time{}
	for _, ad := range y.B.D.Yayinlar() {
		son[ad] = time.Time{}
	}
	y.yayincilar.mu.Lock()
	for ad, x := range y.yayincilar.l {
		son[ad] = x.son
	}
	y.yayincilar.mu.Unlock()
	var out []Yayin
	ag := y.ag()
	for ad := range son {
		engelli := y.B.D.YayinEngelli(ag, ad)
		if y.yayinAcik(ad) && (engelli || !son[ad].IsZero()) {
			out = append(out, Yayin{Ad: ad, Engelli: engelli})
		}
	}
	slices.SortFunc(out, func(a, b Yayin) int {
		if a.Engelli != b.Engelli {
			if a.Engelli {
				return -1
			}
			return 1
		}
		return cmp.Or(son[b.Ad].Compare(son[a.Ad]), strings.Compare(a.Ad, b.Ad))
	})
	return out
}

// yayinTasi tanınan sunucuya giden bağlantıyı istek istek taşır: programlar
// listeyi ve yayını aynı bağlantıdan isteyebiliyor. ilk c'den okunmuş baytlardır.
func (y *Yakalayici) yayinTasi(ctx context.Context, c net.Conn, br *bufio.Reader, ilk []byte, ad string, hedef netip.AddrPort) {
	ad = strings.ToLower(strings.TrimSuffix(ad, "."))
	y.yayincilar.gor(ad, false)
	bekle := y.yayinBekle
	if bekle == 0 {
		bekle = yayinBekleme
	}
	t := &yayinYollari{y: y, ad: ad,
		duz:     y.tasiyici(ad, hedef, y.B.T.Cevir, 0),
		sinirli: y.tasiyici(ad, hedef, y.B.T.Cevir, bekle),
		kucuk:   y.tasiyici(ad, hedef, y.Kucuk, bekle),
	}
	defer t.duz.CloseIdleConnections()
	l := &tekDinleyici{kapandi: make(chan struct{})}
	l.c = &haberli{Conn: &onekli{Conn: c, r: io.MultiReader(bytes.NewReader(ilk), br)}, kapandi: l.kapandi}
	s := &http.Server{
		ErrorLog:    sessiz,
		BaseContext: func(net.Listener) context.Context { return ctx },
		Handler: &httputil.ReverseProxy{
			ErrorLog:      sessiz,
			FlushInterval: -1,
			Transport:     t,
			ErrorHandler:  func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(http.StatusBadGateway) },
			Rewrite: func(r *httputil.ProxyRequest) {
				// Adres olduğu gibi gider: şifrede ReverseProxy'nin ayıklayacağı
				// karakterler olabilir.
				u := *r.In.URL
				u.Scheme, u.Host = "http", ad
				r.Out.URL, r.Out.Host = &u, r.In.Host
			},
		},
	}
	_ = s.Serve(l) // bağlantı kapanınca döner
}

func (y *Yakalayici) tasiyici(ad string, hedef netip.AddrPort, cevir yollar.Cevirici, bekle time.Duration) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			c, err := y.B.HamIle(ctx, ad, hedef, cevir)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", errBaglanti, err)
			}
			return c, nil
		},
		DisableCompression:    true,
		DisableKeepAlives:     bekle > 0,
		ResponseHeaderTimeout: bekle,
		IdleConnTimeout:       30 * time.Second,
	}
}

// yayinYollari bir bağlantının isteklerini sunucuya yollar. duz sınırsız bekler,
// sinirli cevabı yayinBekleme kadar bekler, kucuk ayrıca küçük pencere kullanır.
type yayinYollari struct {
	y                   *Yakalayici
	ad                  string
	duz, sinirli, kucuk *http.Transport
}

// RoundTrip yayın isteğinin cevabı gelmezse onu küçük pencereyle yeniden sorar.
// Önceki istek kapanmadan yenisi gitmez: hesaplar tek bağlantılı olabiliyor.
func (t *yayinYollari) RoundTrip(r *http.Request) (*http.Response, error) {
	tekrarlanir := (r.Method == http.MethodGet || r.Method == http.MethodHead) && (r.Body == nil || r.Body == http.NoBody)
	if !tekrarlanir || !yayinYolu(r.URL.EscapedPath()) {
		return t.duz.RoundTrip(r)
	}
	ag, d := t.y.ag(), t.y.B.D
	if d.YayinEngelli(ag, t.ad) {
		if c := t.kucukSor(r, bilinenDeneme); c != nil {
			return c, nil
		}
		return t.duz.RoundTrip(r)
	}
	if x, _ := t.y.yayincilar.al(t.ad); x.dogrudan {
		return t.duz.RoundTrip(r)
	}
	c, err := t.sinirli.RoundTrip(r)
	if err == nil {
		if uzunGovde(c) {
			t.y.yayincilar.gor(t.ad, true)
		}
		return c, nil
	}
	if errors.Is(err, errBaglanti) || r.Context().Err() != nil {
		return nil, err
	}
	if c := t.kucukSor(r, yeniDeneme); c != nil {
		if c.StatusCode/100 == 3 {
			_ = d.YayinYaz(ag, t.ad, time.Now()) // yazılamazsa sonraki istekte yeniden öğrenilir
		}
		return c, nil
	}
	if c, err = t.duz.RoundTrip(r); err == nil && uzunGovde(c) {
		t.y.yayincilar.gor(t.ad, true)
	}
	return c, err
}

// kucukSor isteği küçük pencereyle en çok n kez sorar; kullanılacak bir cevap
// gelmezse nil döner.
func (t *yayinYollari) kucukSor(r *http.Request, n int) *http.Response {
	for range n {
		c, err := t.kucuk.RoundTrip(r)
		switch {
		case err == nil && !uzunGovde(c):
			return c
		case err == nil:
			_ = c.Body.Close()
			return nil
		case errors.Is(err, errBaglanti) || r.Context().Err() != nil:
			return nil
		}
	}
	return nil
}

// uzunGovde cevabın yayının kendisi olduğunu (ya da olabileceğini) söyler.
func uzunGovde(c *http.Response) bool {
	if c.StatusCode/100 != 2 || c.Request.Method == http.MethodHead || strings.Contains(strings.ToLower(c.Header.Get("Content-Type")), "mpegurl") {
		return false
	}
	return c.ContentLength < 0 || c.ContentLength > kucukGovde
}

// tekDinleyici http.Server'a tek bir bağlantı verir, o kapanınca biter.
type tekDinleyici struct {
	c       net.Conn
	kapandi chan struct{}
}

func (l *tekDinleyici) Accept() (net.Conn, error) {
	if c := l.c; c != nil {
		l.c = nil
		return c, nil
	}
	<-l.kapandi
	return nil, net.ErrClosed
}

func (l *tekDinleyici) Close() error   { return nil }
func (l *tekDinleyici) Addr() net.Addr { return &net.TCPAddr{} }

// haberli kapanınca haber veren bağlantıdır.
type haberli struct {
	net.Conn
	bir     sync.Once
	kapandi chan struct{}
}

func (h *haberli) Close() error {
	err := h.Conn.Close()
	h.bir.Do(func() { close(h.kapandi) })
	return err
}
