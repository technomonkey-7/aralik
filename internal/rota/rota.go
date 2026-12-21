// Package rota, öğrenilmiş engelli sitelerin gerçek IP'lerini sanal karta
// yönlendirir: kendi DNS'ini kullanan ya da adresi önbellekten alan programlar
// sahte IP'yi görmez, karta ancak böyle gelir.
package rota

import (
	"cmp"
	"context"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"aralik/internal/ag"
)

const (
	siteSinir   = 32             // bir sitenin (alt adlarıyla) en çok rotası; ayrıca en çok alt adı
	toplamSinir = 2048           // gerçek hatta ölçüldü: 34 ms'de eklenir, hızı düşürmez
	omur        = 24 * time.Hour // DNS'in artık vermediği adres bu kadar daha kalır
	esZamanli   = 8              // aynı anda çözülen ad
)

// Tablo işletim sisteminin rota tablosudur.
type Tablo interface {
	Ekle(netip.Prefix) error
	Sil(netip.Prefix) error
}

// Yonetici rota listesini tutar. Dışa açık alanların hepsi ilk kullanımdan önce
// doldurulur; yöntemleri eşzamanlı çağrılabilir.
type Yonetici struct {
	T       Tablo
	Adlar   func() []string // kayıtlı engelli siteler
	Coz     func(ctx context.Context, ad string) ([]netip.Addr, error)
	Temiz   func(ad string) bool
	Korunan func(netip.Addr) bool // bu ağda yönlenmeyecekler; her adres için çağrılır, hızlı olmalı
	Saat    func() time.Time

	sira   sync.Mutex // Yenile'ler birbirini bekler
	mu     sync.Mutex
	altAd  map[string]time.Time                // kayıtlı sitelerin görülen alt adları → son görülme
	adres  map[string]map[netip.Addr]time.Time // ad → IP → DNS'in son verdiği an
	ekli   map[netip.Addr]bool
	kapali bool
}

// hicYonlenmez hangi ağda olunursa olsun karta verilmeyen aralıklardır. Kartın
// kendi ağı (172.19.0.0/30 ve yedekleri) özel aralıkların içindedir.
var hicYonlenmez = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"), // sahte IP'ler
	netip.MustParsePrefix("224.0.0.0/3"),   // çoklu yayın, ayrılmış, yayın
	netip.MustParsePrefix("1.1.1.1/32"),
	netip.MustParsePrefix("8.8.8.8/32"),
	netip.MustParsePrefix("9.9.9.9/32"),
}

// Korunan ip'nin fiziksel karta ait olduğu için yönlenmeyeceğini söyler: ağ
// geçidi, ağın DNS'i, kartın alt ağları. Kart internet paylaşıyorsa (Iletir)
// hepsi korunur: Windows karta bağlamayı yok sayar, trafik kendine dönerdi.
func Korunan(a ag.Arayuz, ip netip.Addr) bool {
	return a.Iletir || ip == a.GecitV4 || slices.Contains(a.DNS, ip) ||
		slices.ContainsFunc(a.AltAglar, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func normal(ad string) string { return strings.ToLower(strings.TrimSuffix(ad, ".")) }

func (y *Yonetici) siteler() map[string]bool {
	s := map[string]bool{}
	for _, ad := range y.Adlar() {
		s[normal(ad)] = true
	}
	return s
}

// ustSite adın kendisi ya da en yakın üst adı kayıtlıysa onu, değilse "" verir.
func ustSite(ad string, siteler map[string]bool) string {
	for s, var_ := ad, true; var_; _, s, var_ = strings.Cut(s, ".") {
		if siteler[s] {
			return s
		}
	}
	return ""
}

// Goruldu karttan geçen adı bildirir. Kayıtlı bir sitenin alt adıysa listeye
// girer ve sonraki Yenile'de çözülür; sınır aşılırsa en uzun süredir
// görülmeyen alt ad düşer.
func (y *Yonetici) Goruldu(ad string) {
	ad = normal(ad)
	siteler := y.siteler()
	site := ustSite(ad, siteler)
	if site == "" || site == ad || y.Temiz(ad) {
		return
	}
	y.mu.Lock()
	defer y.mu.Unlock()
	if y.altAd == nil {
		y.altAd = map[string]time.Time{}
	}
	if _, var_ := y.altAd[ad]; !var_ {
		sayi, eski := 0, ""
		for b, son := range y.altAd {
			if ustSite(b, siteler) != site {
				continue
			}
			if sayi++; eski == "" || son.Before(y.altAd[eski]) {
				eski = b
			}
		}
		if sayi >= siteSinir {
			delete(y.altAd, eski)
		}
	}
	y.altAd[ad] = y.Saat()
}

// Yenile adları çözer ve rota tablosunu yalnız fark kadar değiştirir. Site
// listesi ya da ağ değişince ve 5 dakikada bir çağrılır. Unutulan sitelerin ve
// artık korunan adreslerin rotaları DNS beklenmeden silinir; çözülemeyen adın
// rotaları ömürleri dolana dek kalır.
func (y *Yonetici) Yenile(ctx context.Context) {
	y.sira.Lock()
	defer y.sira.Unlock()
	adlar := y.cozulecek()
	y.mu.Lock()
	maps.DeleteFunc(y.adres, func(ad string, _ map[netip.Addr]time.Time) bool { return adlar[ad] == "" })
	y.uygula(adlar)
	y.mu.Unlock()

	bulunan := y.coz(ctx, adlar)
	if ctx.Err() != nil {
		return
	}
	y.mu.Lock()
	defer y.mu.Unlock()
	simdi := y.Saat()
	if y.adres == nil {
		y.adres = map[string]map[netip.Addr]time.Time{}
	}
	for ad, ipler := range bulunan {
		if y.adres[ad] == nil {
			y.adres[ad] = map[netip.Addr]time.Time{}
		}
		for _, ip := range ipler {
			if ip = ip.Unmap(); ip.Is4() {
				y.adres[ad][ip] = simdi
			}
		}
	}
	for _, ipler := range y.adres {
		maps.DeleteFunc(ipler, func(_ netip.Addr, son time.Time) bool { return simdi.Sub(son) >= omur })
	}
	y.uygula(adlar)
}

// cozulecek kayıtlı siteleri ve görülen alt adlarını, ait oldukları siteyle
// verir; temiz adlar girmez. Sitesi unutulan alt adları da unutur.
func (y *Yonetici) cozulecek() map[string]string {
	siteler := y.siteler()
	adlar := map[string]string{}
	for s := range siteler {
		adlar[s] = s
	}
	y.mu.Lock()
	for ad := range y.altAd {
		if s := ustSite(ad, siteler); s == "" || s == ad {
			delete(y.altAd, ad)
		} else {
			adlar[ad] = s
		}
	}
	y.mu.Unlock()
	maps.DeleteFunc(adlar, func(ad, _ string) bool { return y.Temiz(ad) })
	return adlar
}

// coz çözülebilen adların adreslerini verir.
func (y *Yonetici) coz(ctx context.Context, adlar map[string]string) map[string][]netip.Addr {
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		out   = map[string][]netip.Addr{}
		bilet = make(chan struct{}, esZamanli)
	)
	for ad := range adlar {
		bilet <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-bilet }()
			if ipler, err := y.Coz(ctx, ad); err == nil {
				mu.Lock()
				out[ad] = ipler
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return out
}

// uygula tabloyu istenen listeye getirir; hata veren rota sonraki çağrıda
// yeniden denenir. y.mu tutulurken çağrılır.
func (y *Yonetici) uygula(adlar map[string]string) {
	if y.kapali {
		return
	}
	istenen := y.sec(adlar)
	for ip := range y.ekli {
		if !istenen[ip] {
			y.sil(ip)
		}
	}
	if y.ekli == nil {
		y.ekli = map[netip.Addr]bool{}
	}
	for ip := range istenen {
		if !y.ekli[ip] && y.T.Ekle(netip.PrefixFrom(ip, 32)) == nil {
			y.ekli[ip] = true
		}
	}
}

func (y *Yonetici) sil(ip netip.Addr) {
	if y.T.Sil(netip.PrefixFrom(ip, 32)) == nil {
		delete(y.ekli, ip)
	}
}

// sec korunmayan adreslerden sınırlara sığanları seçer.
func (y *Yonetici) sec(adlar map[string]string) map[netip.Addr]bool {
	siteler := map[string]map[netip.Addr]time.Time{}
	for ad, ipler := range y.adres {
		s := adlar[ad]
		if siteler[s] == nil {
			siteler[s] = map[netip.Addr]time.Time{}
		}
		for ip, son := range ipler {
			if son.After(siteler[s][ip]) && !y.korunur(ip) {
				siteler[s][ip] = son
			}
		}
	}
	hepsi := map[netip.Addr]time.Time{}
	for _, ipler := range siteler {
		for _, ip := range enYeniler(ipler, siteSinir) {
			if son := ipler[ip]; son.After(hepsi[ip]) {
				hepsi[ip] = son
			}
		}
	}
	istenen := map[netip.Addr]bool{}
	for _, ip := range enYeniler(hepsi, toplamSinir) {
		istenen[ip] = true
	}
	return istenen
}

func (y *Yonetici) korunur(ip netip.Addr) bool {
	return slices.ContainsFunc(hicYonlenmez, func(p netip.Prefix) bool { return p.Contains(ip) }) || y.Korunan(ip)
}

// enYeniler en son görülen n adresi verir. Eşitlikte adres sırası belirler:
// seçim her çağrıda aynı olsun, rotalar boşuna eklenip silinmesin.
func enYeniler(ipler map[netip.Addr]time.Time, n int) []netip.Addr {
	l := slices.SortedFunc(maps.Keys(ipler), func(a, b netip.Addr) int {
		return cmp.Or(ipler[b].Compare(ipler[a]), a.Compare(b))
	})
	return l[:min(n, len(l))]
}

// Kapat bütün rotaları siler; süren ve sonraki Yenile'ler artık rota eklemez.
func (y *Yonetici) Kapat() {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.kapali = true
	for ip := range y.ekli {
		y.sil(ip)
	}
}

// Sayi şu an ekli rota sayısıdır.
func (y *Yonetici) Sayi() int {
	y.mu.Lock()
	defer y.mu.Unlock()
	return len(y.ekli)
}
