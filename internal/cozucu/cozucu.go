// Package cozucu, sistem DNS'ine hiç sormadan şifreli (DoH) ve düz (UDP 53)
// DNS çözümü yapar ve DNS zehirlenmesini tespit eder.
package cozucu

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Cozucu bir ad için IP adreslerini çözer. NXDOMAIN hata değildir: boş liste döner.
type Cozucu interface {
	Ad() string
	Coz(ctx context.Context, ad string) ([]netip.Addr, error)
}

// Kardes, bir alan adı (ya da alt alanı) IP'den engelliyken bağlanılabilecek
// kardeş adı verir: kardeşin sunucuları asıl adın geçerli sertifikasını da
// sunar. Yalnız gerçek hatta ölçülmüş aileler girer: canlı yolda kardeş, gelen
// sertifikaya bakılmadan seçilir. Google'ın ön yüz sunucuları ailenin bütün
// adlarına hizmet verir; video sunucuları (googlevideo.com) bölgesel olduğu
// için girmez. Son ek eşleşmesi tam etikettir: google.com, google.com.tr'yi
// kapsamaz. Adın kendisi kardeşse ailenin öbür ön yüzü kullanılır.
var Kardes = map[string]string{
	"googleapis.com":        "www.googleapis.com", // Antigravity girişinde kanıtlandı
	"www.googleapis.com":    "www.google.com",
	"google.com":            "www.google.com",
	"www.google.com":        "www.googleapis.com",
	"google.com.tr":         "www.google.com",
	"ggpht.com":             "www.google.com",
	"googleusercontent.com": "www.google.com",
	"gstatic.com":           "www.google.com",
	"ytimg.com":             "www.google.com",
	"ampproject.org":        "www.google.com",
	"googletagmanager.com":  "www.google.com",
	"google-analytics.com":  "www.google.com",
}

const zamanAsimi = 2 * time.Second

// sorguKur, tek soruluk bir DNS sorgusu paketler (kimlik 0: DoH için önerilen, düz DNS'te çağıran değiştirir).
func sorguKur(ad string, tur dnsmessage.Type, kimlik uint16) ([]byte, error) {
	if !strings.HasSuffix(ad, ".") {
		ad += "."
	}
	n, err := dnsmessage.NewName(ad)
	if err != nil {
		return nil, fmt.Errorf("geçersiz ad %q: %w", ad, err)
	}
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: kimlik, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: n, Type: tur, Class: dnsmessage.ClassINET}},
	}
	return m.Pack()
}

// cevapCoz, DNS cevabından CNAME zincirini izleyerek A/AAAA adreslerini çıkarır.
// NXDOMAIN için boş liste ve nil hata döner; bozuk gövde hata verir.
func cevapCoz(b []byte, ad string, kimlik uint16, kimlikKontrol bool) ([]netip.Addr, error) {
	var m dnsmessage.Message
	if err := m.Unpack(b); err != nil {
		return nil, fmt.Errorf("DNS cevabı çözülemedi: %w", err)
	}
	if !m.Header.Response {
		return nil, errors.New("DNS cevabı değil")
	}
	if kimlikKontrol && m.Header.ID != kimlik {
		return nil, errors.New("DNS cevap kimliği eşleşmiyor")
	}
	switch m.Header.RCode {
	case dnsmessage.RCodeSuccess:
	case dnsmessage.RCodeNameError:
		return nil, nil
	default:
		return nil, fmt.Errorf("DNS hata kodu: %v", m.Header.RCode)
	}
	izin := map[string]bool{strings.ToLower(strings.TrimSuffix(ad, ".")): true}
	// CNAME zinciri: kayıtlar sırasız gelebilir, değişmeyene dek tara.
	for degisti := true; degisti; {
		degisti = false
		for _, r := range m.Answers {
			c, ok := r.Body.(*dnsmessage.CNAMEResource)
			if !ok || !izin[alan(r.Header.Name)] {
				continue
			}
			if h := alan(c.CNAME); !izin[h] {
				izin[h] = true
				degisti = true
			}
		}
	}
	var out []netip.Addr
	for _, r := range m.Answers {
		if !izin[alan(r.Header.Name)] {
			continue
		}
		switch v := r.Body.(type) {
		case *dnsmessage.AResource:
			out = append(out, netip.AddrFrom4(v.A))
		case *dnsmessage.AAAAResource:
			out = append(out, netip.AddrFrom16(v.AAAA))
		}
	}
	return out, nil
}

func alan(n dnsmessage.Name) string { return strings.ToLower(strings.TrimSuffix(n.String(), ".")) }

// ikiTur, A ve AAAA'yı birlikte sorar; IPv4 adresleri önce döner.
// Biri başarılıysa diğerinin hatası yok sayılır.
func ikiTur(ctx context.Context, ad string, sor func(context.Context, string, dnsmessage.Type) ([]netip.Addr, error)) ([]netip.Addr, error) {
	var v4, v6 []netip.Addr
	var e4, e6 error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); v4, e4 = sor(ctx, ad, dnsmessage.TypeA) }()
	go func() { defer wg.Done(); v6, e6 = sor(ctx, ad, dnsmessage.TypeAAAA) }()
	wg.Wait()
	if e4 != nil && e6 != nil {
		return nil, e4
	}
	return append(v4, v6...), nil
}

// ---- DoH ----

type doh struct {
	ad string
	uc *dohUcu
}

// DoH, RFC 8484 uyumlu bir çözücü kurar. url'deki ana bilgisayar adı ip'ye sabitlenir:
// bağlantı hep ip'ye kurulur, sertifika url'deki ada göre doğrulanır, sistem DNS'ine
// ve sistem vekiline başvurulmaz. istemci nil ise bu ayarlarla kendi taşıyıcısı kurulur.
func DoH(ad, url string, ip netip.Addr, istemci *http.Client) Cozucu {
	if istemci == nil {
		return DoHBagli(ad, url, ip, nil)
	}
	u := &dohUcu{url: url}
	u.istemci.Store(istemci)
	return &doh{ad, u}
}

// DoHBagli, DoH'un bağlantılarını verilen soketle açan hâlidir.
func DoHBagli(ad, url string, ip netip.Addr, d *net.Dialer) Cozucu {
	return &doh{ad, yeniDohUcu(url, ip, d)}
}

// dohUcu bir DoH sunucusuna giden açık bağlantıları tutar.
type dohUcu struct {
	url     string
	kur     func() *http.Client // yeni istemci; nil = istemci hiç değişmez
	istemci atomic.Pointer[http.Client]
	kusurlu atomic.Int64 // bu ana (UnixNano) dek sona bırakılır (bkz. DoHIletici)
}

func yeniDohUcu(url string, ip netip.Addr, d *net.Dialer) *dohUcu {
	u := &dohUcu{url: url, kur: func() *http.Client { return dohIstemci(ip, d) }}
	u.istemci.Store(u.kur())
	return u
}

// dohIstemci her bağlantıyı d ile ip'ye kurar; d nil ise sıradan soket kullanılır.
func dohIstemci(ip netip.Addr, d *net.Dialer) *http.Client {
	d = soket(d)
	return &http.Client{
		// Yönlendirme izlenmez: DoH cevabı ya 200'dür ya hatadır.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, ag, adres string) (net.Conn, error) {
				_, port, err := net.SplitHostPort(adres)
				if err != nil {
					port = "443"
				}
				return d.DialContext(ctx, ag, net.JoinHostPort(ip.String(), port))
			},
			TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12}, // ServerName url'den gelir
			TLSHandshakeTimeout: zamanAsimi,
			ForceAttemptHTTP2:   true,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     60 * time.Second,
			// Bırakılan ölü bağlantı (bkz. dohUcu.sor) yoklanıp kapatılır.
			HTTP2: &http.HTTP2Config{SendPingTimeout: 5 * time.Second, PingTimeout: zamanAsimi},
		},
	}
}

// sor DNS iletisini yollar ve cevap gövdesini olduğu gibi verir. Cevap alınamazsa
// sonraki soru yeni bağlantıyla gider: ağ değişince eskisi ölür, HTTP/2'de ise
// zaman aşımına uğrayan istek bağlantıyı kapatmaz.
func (u *dohUcu) sor(ctx context.Context, sorgu []byte) ([]byte, error) {
	c := u.istemci.Load()
	b, err := dohPost(ctx, c, u.url, sorgu)
	if err != nil && u.kur != nil && !errors.Is(ctx.Err(), context.Canceled) && u.istemci.CompareAndSwap(c, u.kur()) {
		c.CloseIdleConnections()
	}
	return b, err
}

func dohPost(ctx context.Context, istemci *http.Client, adres string, sorgu []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, adres, bytes.NewReader(sorgu))
	if err != nil {
		return nil, fmt.Errorf("DoH adresi geçersiz: %w", err)
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := istemci.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, enCokIleti+1))
	if err != nil {
		return nil, fmt.Errorf("gövde okunamadı: %w", err)
	}
	if len(b) > enCokIleti {
		return nil, errors.New("cevap çok uzun")
	}
	return b, nil
}

func (d *doh) Ad() string { return d.ad }

func (d *doh) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	return ikiTur(ctx, ad, d.sor)
}

func (d *doh) sor(ctx context.Context, ad string, tur dnsmessage.Type) ([]netip.Addr, error) {
	q, err := sorguKur(ad, tur, 0)
	if err != nil {
		return nil, err
	}
	b, err := d.uc.sor(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("DoH %s: %w", d.ad, err)
	}
	return cevapCoz(b, ad, 0, false)
}

// ---- Düz DNS ----

type duz struct {
	sunucu netip.AddrPort
	d      *net.Dialer
}

// Duz, UDP 53 üzerinden (kendi soketiyle, sistem çözücüsüz) sorgu yapan çözücüdür.
func Duz(sunucu netip.AddrPort) Cozucu { return DuzBagli(sunucu, nil) }

// DuzBagli, Duz'un soketlerini d ile açan hâlidir.
func DuzBagli(sunucu netip.AddrPort, d *net.Dialer) Cozucu { return &duz{sunucu, soket(d)} }

func (d *duz) Ad() string { return "duz:" + d.sunucu.String() }

func (d *duz) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	return ikiTur(ctx, ad, d.sor)
}

func (d *duz) sor(ctx context.Context, ad string, tur dnsmessage.Type) ([]netip.Addr, error) {
	kimlik, err := rastgeleKimlik()
	if err != nil {
		return nil, err
	}
	q, err := sorguKur(ad, tur, kimlik)
	if err != nil {
		return nil, err
	}
	b, err := udpSor(ctx, d.d, d.sunucu, q, func(b []byte) bool {
		return len(b) >= baslikBoyu && binary.BigEndian.Uint16(b) == kimlik
	})
	if err != nil {
		return nil, err
	}
	return cevapCoz(b, ad, kimlik, true)
}

type duzAg struct{ i Iletici }

// DuzAg, soruyu DuzIletici gibi ağın o anki DNS sunucularına soran çözücüdür.
func DuzAg(sunucular func() []netip.AddrPort, d *net.Dialer) Cozucu {
	return duzAg{DuzIletici(sunucular, d)}
}

func (d duzAg) Ad() string { return "ağın DNS'i" }

// Coz iki sorudan biri cevapsız kalıp öbürü boş dönerse hata verir: boş cevap
// burada "ağ bu adı gizliyor" demektir, yarım cevaptan çıkarılamaz.
func (d duzAg) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	var mu sync.Mutex
	var eksik error
	l, err := ikiTur(ctx, ad, func(ctx context.Context, ad string, tur dnsmessage.Type) ([]netip.Addr, error) {
		l, err := d.sor(ctx, ad, tur)
		if err != nil {
			mu.Lock()
			eksik = err
			mu.Unlock()
		}
		return l, err
	})
	if err == nil && len(l) == 0 {
		err = eksik
	}
	return l, err
}

func (d duzAg) sor(ctx context.Context, ad string, tur dnsmessage.Type) ([]netip.Addr, error) {
	q, err := sorguKur(ad, tur, 0)
	if err != nil {
		return nil, err
	}
	b, err := d.i.Ilet(ctx, q)
	if err != nil {
		return nil, err
	}
	return cevapCoz(b, ad, 0, true)
}

// ---- Sıralı ----

type sirali []Cozucu

// Sirali, çözücüleri sırayla dener; hata vereni atlar, ilk hatasız sonucu (boş dahil) döner.
// Her deneme 2 sn ile sınırlıdır.
func Sirali(c ...Cozucu) Cozucu { return sirali(c) }

func (s sirali) Ad() string {
	ad := make([]string, len(s))
	for i, c := range s {
		ad[i] = c.Ad()
	}
	return "sirali(" + strings.Join(ad, ",") + ")"
}

// Coz çözücüleri sirayla başlatır; ilk başarılı cevap döner.
func (s sirali) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	r, _, err := sirayla(ctx, len(s), func(ctx context.Context, i int) ([]netip.Addr, error) {
		r, err := s[i].Coz(ctx, ad)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s[i].Ad(), err)
		}
		return r, nil
	})
	return r, err
}

// yedekGecikmesi sıradaki sunucunun öncekini ne kadar bekleyeceğidir. Soranın
// süresi bir sunucununkinden kısa olabilir (cevaplayıcı 1,5 sn verir): ilk
// sunucu takılırsa yedekler yine de aynı soruda sorulur.
const yedekGecikmesi = 400 * time.Millisecond

// sirayla n işi sırayla başlatır: biri hata verince ya da yedekGecikmesi içinde
// bitmeyince sıradaki de başlar; her birine zamanAsimi verilir. İlk başarılı
// sonucu ve kimden geldiğini döndürür, öbürlerini keser. Başarı yoksa ya da ctx
// bittiyse hata döner.
func sirayla[T any](ctx context.Context, n int, is func(ctx context.Context, i int) (T, error)) (T, int, error) {
	type sonuc struct {
		i   int
		r   T
		err error
	}
	var bos T
	if n == 0 {
		return bos, -1, errors.New("çözücü yok")
	}
	kok, iptal := context.WithCancel(ctx)
	defer iptal()
	gelen := make(chan sonuc, n) // bekleyen kalmaz: her iş bir kez yazar
	hatalar := make([]error, n)
	sonraki, suren := 0, 0
	zaman := time.NewTimer(yedekGecikmesi)
	defer zaman.Stop()
	baslat := func() {
		if sonraki == n || ctx.Err() != nil {
			return
		}
		i := sonraki
		sonraki++
		suren++
		zaman.Reset(yedekGecikmesi)
		go func() {
			cx, iptal := context.WithTimeout(kok, zamanAsimi)
			defer iptal()
			r, err := is(cx, i)
			gelen <- sonuc{i, r, err}
		}()
	}
	baslat()
	for suren > 0 {
		select {
		case g := <-gelen:
			suren--
			if g.err == nil {
				return g.r, g.i, nil
			}
			hatalar[g.i] = g.err
			baslat()
		case <-zaman.C:
			baslat()
		case <-ctx.Done():
			return bos, -1, errors.Join(append(hatalar, ctx.Err())...)
		}
	}
	return bos, -1, errors.Join(append(hatalar, ctx.Err())...)
}

// ---- Zehirlenme ----

// kesinEngel hiçbir sitenin olamayacağı adreslerdir: şifreli DNS'e sorulmadan
// da engel sayılır.
var kesinEngel = []netip.Addr{
	netip.MustParseAddr("0.0.0.0"),
	netip.MustParseAddr("195.175.254.2"), // BTK
	netip.MustParseAddr("193.192.98.41"), // TurkNet; cevap vermez, sertifikasından tanınmaz
}

var engelAraliklari = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("100.64.0.0/10"),
}

// EngelMi adresin engel cevaplarında görülen türden (loopback, kesinEngel,
// özel aralıklar) olup olmadığını söyler. Tek başına engel kanıtı değildir:
// yerel ağ adları da özel adres döner (bkz. Zehirli).
func EngelMi(a netip.Addr) bool {
	a = a.Unmap()
	if slices.Contains(kesinEngel, a) {
		return true
	}
	for _, p := range engelAraliklari {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// Zehirli, düz DNS ile şifreli DNS cevaplarını karşılaştırıp düz DNS'in sahte
// cevap verip vermediğini söyler:
//   - düz boş, DoH dolu: zehir (düz cevap bastırılmış)
//   - düz cevapta engel IP'si (loopback, kesinEngel, özel aralıklar) var:
//     zehir; ancak DoH da aynı adresi veriyorsa (yerel ağ adı) zehir değil
//   - kesinEngel adresleri, DoH boş olsa da zehirdir
//   - iki genel adres farklıysa (CDN) zehir değil
func Zehirli(duz, doh []netip.Addr) bool {
	if len(duz) == 0 {
		return len(doh) > 0
	}
	dohte := map[netip.Addr]bool{}
	for _, a := range doh {
		dohte[a.Unmap()] = true
	}
	for _, a := range duz {
		a = a.Unmap()
		if !EngelMi(a) || dohte[a] {
			continue
		}
		if len(doh) > 0 || slices.Contains(kesinEngel, a) {
			return true
		}
	}
	return false
}
