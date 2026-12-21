package motor

import (
	"net"
	"net/netip"
	"sync"
	"time"

	"aralik/internal/ag"
	"aralik/internal/beyin"
	"aralik/internal/cozucu"
	"aralik/internal/hafiza"
	"aralik/internal/teshis"
)

// Şifreli DNS sunucuları, deneme sırasıyla.
var (
	cloudflare = netip.MustParseAddr("1.1.1.1")
	quad9      = netip.MustParseAddr("9.9.9.9")
	google     = netip.MustParseAddr("8.8.8.8")
)

const (
	cloudflareURL = "https://cloudflare-dns.com/dns-query"
	quad9URL      = "https://dns.quad9.net/dns-query"
	googleURL     = "https://dns.google/dns-query"
)

// BeyinKur beyni kurar. s bütün bağlantıları (siteler, şifreli ve düz DNS)
// açan sokettir: motor fiziksel karta bağlı bir soket verir, komut satırı
// sıradan bir soket.
func BeyinKur(d *hafiza.Depo, s *net.Dialer) *beyin.Beyin {
	return beyinKur(d, s, (&agKimligi{}).Al, func() []netip.AddrPort {
		a, _ := ag.Fiziksel(0) // okunamazsa liste boştur: karşılaştırma yapılmaz
		return dnsKapilari(a)
	})
}

// dnsKapilari ağın DNS sunucularının soru kapılarıdır.
func dnsKapilari(a ag.Arayuz) (l []netip.AddrPort) {
	for _, ip := range a.DNS {
		l = append(l, netip.AddrPortFrom(ip, 53))
	}
	return l
}

func beyinKur(d *hafiza.Depo, s *net.Dialer, agi func() string, agDNS func() []netip.AddrPort) *beyin.Beyin {
	return &beyin.Beyin{
		T: &teshis.Teshisci{
			Cevir: s.DialContext, // hedef hep IP'dir; ad çözümü şifreli DNS'ten gelir
			Sifreli: cozucu.Sirali(
				cozucu.DoHBagli("cloudflare", cloudflareURL, cloudflare, s),
				cozucu.DoHBagli("quad9", quad9URL, quad9, s),
				cozucu.DoHBagli("google", googleURL, google, s),
			),
			Duz: cozucu.DuzAg(agDNS, s),
		},
		D:  d,
		Ag: agi,
	}
}

// agKimligi ağ kimliğini 10 saniye önbellekte tutar: canlı yol her bağlantıda sorar.
type agKimligi struct {
	oku      func() (string, error) // nil = ag.Kimlik
	tazelik  time.Duration          // 0 = 10 sn
	mu       sync.Mutex
	deger    string
	son      time.Time
	bekleyen chan struct{} // nil değilse süren bir okuma var; bitince kapanır
	nesil    int           // Unut'tan önce başlayan okuma sonucu yazmasın
}

const (
	bilinmeyenAg = "bilinmeyen-ag"
	// kimlikHataTazeligi okunamayan kimliğin yeniden denenmesine dek geçen
	// süredir: ağ geçidi ARP'a cevap vermezse her soru saniyelerce beklemesin.
	kimlikHataTazeligi = 3 * time.Second
	// kimlikIlkBekleme kimlik boşken bir sorunun okumayı en çok bekleme süresidir.
	kimlikIlkBekleme = 1500 * time.Millisecond
)

// Al şu anki ağın kimliğini verir. Eskiyen değer arka planda tazelenir: ağ
// geçidi cevap vermezse okuma saniyeler sürer ve bütün bağlantılar beklerdi.
// Kimlik boşken aynı anda gelen sorular tek okumayı paylaşır ve en çok
// kimlikIlkBekleme bekler; okunamazsa kısa süre bilinmeyenAg kalır.
func (a *agKimligi) Al() string {
	a.mu.Lock()
	tazelik := a.tazelik
	if tazelik == 0 {
		tazelik = 10 * time.Second
	}
	if a.deger != "" {
		defer a.mu.Unlock()
		if a.deger == bilinmeyenAg {
			tazelik = min(tazelik, kimlikHataTazeligi)
		}
		if a.bekleyen == nil && time.Since(a.son) > tazelik {
			a.baslat()
		}
		return a.deger
	}
	if a.bekleyen == nil {
		a.baslat()
	}
	b := a.bekleyen
	a.mu.Unlock()
	zaman := time.NewTimer(kimlikIlkBekleme)
	defer zaman.Stop()
	select {
	case <-b:
	case <-zaman.C:
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.deger == "" {
		// Okuma sürüyor: sonraki sorular beklemesin, okuma bitince değer gelir.
		a.deger, a.son = bilinmeyenAg, time.Now()
	}
	return a.deger
}

// baslat arka planda bir okuma başlatır; a.mu tutulurken çağrılır.
func (a *agKimligi) baslat() {
	b := make(chan struct{})
	a.bekleyen = b
	go a.tazele(a.nesil, b)
}

func (a *agKimligi) tazele(nesil int, b chan struct{}) {
	defer close(b)
	oku := a.oku
	if oku == nil {
		oku = ag.Kimlik
	}
	k, err := oku()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.bekleyen == b {
		a.bekleyen = nil
	}
	if nesil != a.nesil {
		return
	}
	a.son = time.Now()
	if err == nil && k != "" {
		a.deger = k
	} else if a.deger == "" {
		a.deger = bilinmeyenAg
	}
}

// Unut sonraki Al'ın ağa yeniden bakmasını sağlar.
func (a *agKimligi) Unut() {
	a.mu.Lock()
	a.deger, a.bekleyen = "", nil
	a.nesil++
	a.mu.Unlock()
}
