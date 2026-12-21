package rota

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"aralik/internal/ag"
)

// sahteTablo rotaları bellekte tutar; Windows gibi, aynı rotayı iki kez eklemeyi
// ve olmayanı silmeyi reddeder.
type sahteTablo struct {
	mu       sync.Mutex
	rotalar  map[netip.Prefix]bool
	bozuk    map[netip.Prefix]bool
	islemler int
}

func (s *sahteTablo) degis(p netip.Prefix, ekle bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.islemler++
	if s.bozuk[p] || s.rotalar[p] == ekle {
		return errors.New("rota reddedildi")
	}
	s.rotalar[p] = ekle
	return nil
}

func (s *sahteTablo) Ekle(p netip.Prefix) error { return s.degis(p, true) }
func (s *sahteTablo) Sil(p netip.Prefix) error  { return s.degis(p, false) }

func (s *sahteTablo) liste() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for p, v := range s.rotalar {
		if v {
			out = append(out, strings.TrimSuffix(p.String(), "/32"))
		}
	}
	slices.Sort(out)
	return out
}

type duzen struct {
	*Yonetici
	tablo   *sahteTablo
	siteler []string
	dns     map[string][]string // ad → adresler; olmayan ad hata verir
	temiz   map[string]bool
	arayuz  ag.Arayuz
	saat    time.Time
}

func kur(t *testing.T, dns map[string][]string, siteler ...string) *duzen {
	d := &duzen{
		tablo:   &sahteTablo{rotalar: map[netip.Prefix]bool{}, bozuk: map[netip.Prefix]bool{}},
		siteler: siteler, dns: dns, temiz: map[string]bool{},
		saat: time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC),
	}
	d.Yonetici = &Yonetici{
		T:     d.tablo,
		Adlar: func() []string { return slices.Clone(d.siteler) },
		Coz: func(ctx context.Context, ad string) ([]netip.Addr, error) {
			l, ok := d.dns[ad]
			if !ok {
				return nil, errors.New("çözülemedi")
			}
			var out []netip.Addr
			for _, s := range l {
				out = append(out, netip.MustParseAddr(s))
			}
			return out, ctx.Err()
		},
		Temiz:   func(ad string) bool { return d.temiz[ad] },
		Korunan: func(ip netip.Addr) bool { return Korunan(d.arayuz, ip) },
		Saat:    func() time.Time { return d.saat },
	}
	return d
}

func (d *duzen) bekle(t *testing.T, ipler ...string) {
	t.Helper()
	slices.Sort(ipler)
	if v := d.tablo.liste(); !slices.Equal(v, ipler) {
		t.Fatalf("rotalar %v, %v beklenirdi", v, ipler)
	}
	if d.Sayi() != len(ipler) {
		t.Fatalf("Sayi = %d, %d beklenirdi", d.Sayi(), len(ipler))
	}
}

func TestFarkKadar(t *testing.T) {
	d := kur(t, map[string][]string{
		"discord.com":  {"162.159.128.233", "162.159.135.232", "2606:4700::1", "::ffff:162.159.136.232"},
		"pastebin.com": {"104.22.68.199"},
	}, "discord.com", "pastebin.com")
	d.Yenile(t.Context())
	d.bekle(t, "162.159.128.233", "162.159.135.232", "162.159.136.232", "104.22.68.199") // IPv6 yok
	once := d.tablo.islemler
	d.Yenile(t.Context())
	if d.tablo.islemler != once {
		t.Fatalf("değişiklik yokken %d işlem yapıldı", d.tablo.islemler-once)
	}
	d.dns["pastebin.com"] = []string{"104.22.69.199", "104.22.68.199"}
	d.Yenile(t.Context())
	if n := d.tablo.islemler - once; n != 1 {
		t.Fatalf("tek yeni adres için %d işlem yapıldı", n)
	}
	d.bekle(t, "162.159.128.233", "162.159.135.232", "162.159.136.232", "104.22.68.199", "104.22.69.199")
}

func TestAltAd(t *testing.T) {
	d := kur(t, map[string][]string{
		"discord.com":     {"162.159.128.233"},
		"cdn.discord.com": {"162.159.129.233"},
		"example.com":     {"93.184.215.14"},
		"fakediscord.com": {"203.0.113.9"},
	}, "discord.com")
	for _, ad := range []string{"CDN.Discord.com.", "example.com", "fakediscord.com", "com", "discord.com"} {
		d.Goruldu(ad)
	}
	d.bekle(t) // çözme işi Yenile'nindir
	d.Yenile(t.Context())
	d.bekle(t, "162.159.128.233", "162.159.129.233")
}

func TestTemizYonlenmez(t *testing.T) {
	d := kur(t, map[string][]string{
		"discord.com":        {"162.159.128.233"},
		"status.discord.com": {"203.0.113.1", "162.159.128.233"},
		"cdn.discord.com":    {"162.159.129.233"},
	}, "discord.com")
	d.Goruldu("status.discord.com")
	d.Goruldu("cdn.discord.com")
	d.Yenile(t.Context())
	d.bekle(t, "162.159.128.233", "162.159.129.233", "203.0.113.1")
	d.temiz["status.discord.com"] = true // arkada sınandı, engelsizmiş
	d.Yenile(t.Context())
	d.bekle(t, "162.159.128.233", "162.159.129.233") // ortak adres engelli ad için kalır
}

func TestKorunanEklenmez(t *testing.T) {
	arayuz := ag.Arayuz{
		GecitV4:  netip.MustParseAddr("198.51.100.1"),
		DNS:      []netip.Addr{netip.MustParseAddr("198.51.100.53"), netip.MustParseAddr("2001:db8::53")},
		AltAglar: []netip.Prefix{netip.MustParsePrefix("151.101.0.0/22"), netip.MustParsePrefix("2001:db8::/64")},
	}
	for ad, ip := range map[string]string{
		"geri döngü":              "127.0.0.1",
		"boş adres":               "0.0.0.0",
		"özel 10":                 "10.1.2.3",
		"özel 172.16":             "172.31.255.1",
		"özel 192.168":            "192.168.50.7",
		"taşıyıcı içi":            "100.64.0.1",
		"yerel bağlantı":          "169.254.1.1",
		"çoklu yayın":             "224.0.0.251",
		"yayın":                   "255.255.255.255",
		"sahte aralık başı":       "198.18.0.5",
		"sahte aralık sonu":       "198.19.255.254",
		"kartın ağı":              "172.19.0.2",
		"kartın ağı, 2. aday":     "10.255.255.1",
		"kartın ağı, 3. aday":     "192.168.255.253",
		"ağ geçidi":               "198.51.100.1",
		"ağın DNS'i":              "198.51.100.53",
		"fiziksel kartın alt ağı": "151.101.3.9",
		"Cloudflare DNS":          "1.1.1.1",
		"Quad9":                   "9.9.9.9",
		"Google DNS":              "8.8.8.8",
	} {
		d := kur(t, map[string][]string{"site.com": {ip, "203.0.113.5"}}, "site.com")
		d.arayuz = arayuz
		d.Yenile(t.Context())
		if v := d.tablo.liste(); !slices.Equal(v, []string{"203.0.113.5"}) {
			t.Errorf("%s (%s): rotalar %v", ad, ip, v)
		}
	}
}

// Ağ değişince yeni ağın adresleri, eskiden eklenmiş olsalar da düşer.
func TestAgDegisinceKorunur(t *testing.T) {
	d := kur(t, map[string][]string{"site.com": {"203.0.113.5", "203.0.114.5"}}, "site.com")
	d.Yenile(t.Context())
	d.bekle(t, "203.0.113.5", "203.0.114.5")
	d.arayuz.AltAglar = []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")}
	d.Yenile(t.Context())
	d.bekle(t, "203.0.114.5")
}

func aralik(n int, ilk string) []string {
	var out []string
	for ip := netip.MustParseAddr(ilk); len(out) < n; ip = ip.Next() {
		out = append(out, ip.String())
	}
	return out
}

func TestSinir(t *testing.T) {
	d := kur(t, map[string][]string{"site.com": aralik(40, "20.0.0.1")}, "site.com")
	d.Yenile(t.Context())
	if d.Sayi() != 32 {
		t.Fatalf("site başına %d rota", d.Sayi())
	}
	ilk, once := d.tablo.liste(), d.tablo.islemler
	d.Yenile(t.Context())
	if d.tablo.islemler != once {
		t.Fatal("sınırdaki seçim her yenilemede değişiyor")
	}
	d.saat = d.saat.Add(time.Hour)
	d.dns["site.com"] = aralik(10, "30.0.0.1")
	d.Yenile(t.Context())
	v := d.tablo.liste()
	if len(v) != 32 || slices.ContainsFunc(aralik(10, "30.0.0.1"), func(s string) bool { return !slices.Contains(v, s) }) {
		t.Fatalf("yeni adresler eskilerin yerini almadı: %v (önce %v)", v, ilk)
	}

	d = kur(t, map[string][]string{})
	for i := range 70 {
		ad := fmt.Sprintf("s%d.com", i)
		d.siteler = append(d.siteler, ad)
		d.dns[ad] = aralik(32, fmt.Sprintf("20.0.%d.1", i))
	}
	d.Yenile(t.Context())
	if d.Sayi() != 2048 || len(d.tablo.liste()) != 2048 {
		t.Fatalf("toplam %d rota", d.Sayi())
	}
}

// Rastgele alt adlar (video sunucuları) her yenilemede binlerce DNS sorusuna dönüşmemeli.
func TestAltAdSinir(t *testing.T) {
	d := kur(t, map[string][]string{"site.com": {}}, "site.com")
	for i := range 100 {
		ad := fmt.Sprintf("r%d.site.com", i)
		d.dns[ad] = []string{fmt.Sprintf("20.0.0.%d", i+1)}
		d.saat = d.saat.Add(time.Second)
		d.Goruldu(ad)
		d.Goruldu("r0.site.com") // hep kullanılan ad düşmez
	}
	d.Yenile(t.Context())
	d.bekle(t, append(aralik(31, "20.0.0.70"), "20.0.0.1")...)
}

func TestEskiyenDuser(t *testing.T) {
	d := kur(t, map[string][]string{"site.com": {"20.0.0.1", "20.0.0.2"}}, "site.com")
	d.Yenile(t.Context())
	d.saat = d.saat.Add(time.Hour)
	d.Yenile(t.Context()) // ikisi de bir saat sonra yeniden görüldü
	d.dns["site.com"] = []string{"20.0.0.2"}
	d.saat = d.saat.Add(24*time.Hour - time.Second)
	d.Yenile(t.Context())
	d.bekle(t, "20.0.0.1", "20.0.0.2")
	d.saat = d.saat.Add(time.Second)
	d.Yenile(t.Context())
	d.bekle(t, "20.0.0.2")
}

func TestUnutulanSilinir(t *testing.T) {
	d := kur(t, map[string][]string{
		"discord.com":     {"162.159.128.233", "20.0.0.1"},
		"cdn.discord.com": {"162.159.129.233"},
		"pastebin.com":    {"104.22.68.199", "20.0.0.1"},
	}, "discord.com", "pastebin.com")
	d.Goruldu("cdn.discord.com")
	d.Yenile(t.Context())
	d.bekle(t, "162.159.128.233", "162.159.129.233", "104.22.68.199", "20.0.0.1")
	d.siteler = []string{"pastebin.com"}
	d.Yenile(t.Context())
	d.bekle(t, "104.22.68.199", "20.0.0.1")
	d.siteler = []string{"discord.com", "pastebin.com"} // alt adı da unutulmuştu
	d.Yenile(t.Context())
	d.bekle(t, "162.159.128.233", "104.22.68.199", "20.0.0.1")
}

func TestDNSHatasiSilmez(t *testing.T) {
	d := kur(t, map[string][]string{"a.com": {"20.0.0.1"}, "b.com": {"20.0.0.2"}}, "a.com", "b.com")
	d.Yenile(t.Context())
	delete(d.dns, "a.com")
	d.saat = d.saat.Add(5 * time.Minute)
	d.Yenile(t.Context())
	d.bekle(t, "20.0.0.1", "20.0.0.2")
}

func TestPaylasimdaRotaYok(t *testing.T) {
	d := kur(t, map[string][]string{"a.com": {"20.0.0.1"}}, "a.com")
	d.arayuz.Iletir = true
	d.Yenile(t.Context())
	d.bekle(t)
	d.arayuz.Iletir = false
	d.Yenile(t.Context())
	d.bekle(t, "20.0.0.1")
	d.arayuz.Iletir = true // sonradan açılınca var olanlar da gider
	d.Yenile(t.Context())
	d.bekle(t)
}

// Paylaşım açılınca trafik kendine döner: silmek yavaş DNS'i beklemez.
func TestSilmeDNSBeklemez(t *testing.T) {
	d := kur(t, map[string][]string{"a.com": {"20.0.0.1"}}, "a.com")
	d.Yenile(t.Context())
	d.arayuz.Iletir = true
	kalan := -1
	d.Coz = func(context.Context, string) ([]netip.Addr, error) {
		kalan = d.Sayi()
		return nil, errors.New("zaman aşımı")
	}
	d.Yenile(t.Context())
	if kalan != 0 {
		t.Fatalf("DNS sorulurken %d rota duruyordu", kalan)
	}
}

func TestEkleHatasiDurdurmaz(t *testing.T) {
	d := kur(t, map[string][]string{"a.com": {"20.0.0.1", "20.0.0.2", "20.0.0.3"}}, "a.com")
	kotu := netip.MustParsePrefix("20.0.0.2/32")
	d.tablo.bozuk[kotu] = true
	d.Yenile(t.Context())
	d.bekle(t, "20.0.0.1", "20.0.0.3")
	delete(d.tablo.bozuk, kotu)
	d.Yenile(t.Context())
	d.bekle(t, "20.0.0.1", "20.0.0.2", "20.0.0.3")

	d.tablo.bozuk[kotu] = true // silinemeyen de unutulmaz
	d.siteler = nil
	d.Yenile(t.Context())
	d.bekle(t, "20.0.0.2")
	delete(d.tablo.bozuk, kotu)
	d.Yenile(t.Context())
	d.bekle(t)
}

func TestKapat(t *testing.T) {
	d := kur(t, map[string][]string{"a.com": {"20.0.0.1"}, "b.com": {"20.0.0.2"}}, "a.com", "b.com")
	d.Yenile(t.Context())
	d.Kapat()
	d.bekle(t)
	d.Yenile(t.Context())
	d.bekle(t)
}

func TestKapatYenilemeyiYener(t *testing.T) {
	d := kur(t, nil, "a.com")
	basladi, birak := make(chan struct{}), make(chan struct{})
	d.Coz = func(context.Context, string) ([]netip.Addr, error) {
		close(basladi)
		<-birak
		return []netip.Addr{netip.MustParseAddr("20.0.0.1")}, nil
	}
	bitti := make(chan struct{})
	go func() { defer close(bitti); d.Yenile(context.Background()) }()
	<-basladi
	d.Kapat()
	close(birak)
	<-bitti
	d.bekle(t)
}

func TestIptalDegistirmez(t *testing.T) {
	d := kur(t, map[string][]string{"a.com": {"20.0.0.1"}}, "a.com")
	d.Yenile(t.Context())
	ctx, iptal := context.WithCancel(t.Context())
	iptal()
	d.saat = d.saat.Add(48 * time.Hour)
	d.Yenile(ctx)
	d.bekle(t, "20.0.0.1")
}

func TestEszamanli(t *testing.T) {
	dns := map[string][]string{}
	var siteler []string
	for i := range 20 {
		ad := fmt.Sprintf("s%d.com", i)
		siteler = append(siteler, ad)
		dns[ad] = []string{fmt.Sprintf("20.0.0.%d", i+1)}
		dns["cdn."+ad] = []string{fmt.Sprintf("20.0.1.%d", i+1)}
	}
	d := kur(t, dns, siteler...)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { d.Yenile(t.Context()) })
		wg.Go(func() {
			for _, s := range siteler {
				d.Goruldu("cdn." + s)
				d.Sayi()
			}
		})
	}
	wg.Wait()
	d.Yenile(t.Context())
	var hepsi []string
	for l := range maps.Values(dns) {
		hepsi = append(hepsi, l...)
	}
	d.bekle(t, hepsi...)
}
