package dns

import (
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"
)

var aralik = netip.MustParsePrefix("198.18.0.0/15")

func TestAyniAdAyniIP(t *testing.T) {
	a, b := YeniTablo(aralik, nil), YeniTablo(aralik, nil)
	b.Al("once.baska.test")
	for _, ad := range []string{"t24.com.tr", "discord.com", "a.b.c.test"} {
		ip := a.Al(ad)
		if !ip.IsValid() || !a.Icinde(ip) || ip != b.Al(ad) || ip != a.Al(ad) {
			t.Errorf("%s: iki tablo aynı IP'yi vermeli: %v %v", ad, ip, b.Al(ad))
		}
	}
	if a.Al("T24.Com.TR.") != a.Al("t24.com.tr") {
		t.Error("büyük harf ve sondaki nokta fark etmemeli")
	}
	if ad, ok := a.Ad(a.Al("T24.com.tr.")); !ok || ad != "t24.com.tr" {
		t.Errorf("IP'den ada = %q %v", ad, ok)
	}
	if ad, ok := a.Ad(netip.MustParseAddr("::ffff:" + a.Al("discord.com").String())); !ok || ad != "discord.com" {
		t.Errorf("IPv6 içinde IPv4 = %q %v", ad, ok)
	}
	if _, ok := a.Ad(netip.MustParseAddr("198.18.0.0")); ok {
		t.Error("verilmemiş IP'nin adı olmaz")
	}
	if a.Icinde(netip.MustParseAddr("198.20.0.0")) || a.Icinde(netip.MustParseAddr("::1")) || a.Icinde(netip.Addr{}) {
		t.Error("aralık dışı")
	}
}

func TestCakisma(t *testing.T) {
	tb := YeniTablo(netip.MustParsePrefix("198.18.0.0/28"), nil)
	ilk := "ad0.test"
	var ikinci string
	for i := 1; ikinci == ""; i++ {
		if ad := fmt.Sprintf("ad%d.test", i); tb.yer(ad) == tb.yer(ilk) {
			ikinci = ad
		}
	}
	a, b := tb.Al(ilk), tb.Al(ikinci)
	if a == b || !b.IsValid() {
		t.Fatalf("çakışan adlar ayrı IP almalı: %v %v", a, b)
	}
	for ip, ad := range map[netip.Addr]string{a: ilk, b: ikinci} {
		if g, _ := tb.Ad(ip); g != ad {
			t.Errorf("%v → %q, beklenen %q", ip, g, ad)
		}
	}
	if tb.Al(ilk) != a || tb.Al(ikinci) != b {
		t.Error("verilen IP değişmemeli")
	}
}

func TestAralikKenari(t *testing.T) {
	yasak := func(p netip.Prefix, ip netip.Addr) bool {
		ilk := p.Masked().Addr()
		return ip == ilk || ip == ilk.Next() || !p.Contains(ip.Next())
	}
	kucuk := netip.MustParsePrefix("198.18.0.0/28")
	tb, gorulen := YeniTablo(kucuk, nil), map[netip.Addr]bool{}
	for i := range 13 {
		ip := tb.Al(fmt.Sprintf("k%d.test", i))
		if !ip.IsValid() || yasak(kucuk, ip) || gorulen[ip] {
			t.Fatalf("%d. ad: %v", i, ip)
		}
		gorulen[ip] = true
	}
	if len(gorulen) != 13 {
		t.Fatalf("/28'de 13 adres kullanılabilir: %d", len(gorulen))
	}
	tb = YeniTablo(aralik, nil)
	for _, n := range []uint32{0, tb.boy - 1} { // ilk ve son konum
		if ip := tb.adres(n); yasak(aralik, ip) || !tb.Icinde(ip) {
			t.Errorf("konum %d → %v", n, ip)
		}
	}
	if a := tb.adres(tb.boy - 1); a.String() != "198.19.255.254" {
		t.Errorf("son adres = %v", a)
	}
	for _, p := range []string{"198.18.0.0/31", "198.18.0.0/32", "198.18.0.0/30", "fc00::/18"} {
		n := 0
		tb := YeniTablo(netip.MustParsePrefix(p), nil)
		for i := range 4 {
			if ip := tb.Al(fmt.Sprint(i, ".test")); ip.IsValid() {
				n++
				if yasak(tb.aralik, ip) {
					t.Errorf("%s: %v", p, ip)
				}
			}
		}
		if (n > 0) != (p == "198.18.0.0/30") {
			t.Errorf("%s: %d adres verildi", p, n)
		}
	}
	if (YeniTablo(netip.Prefix{}, nil)).Al("a.test").IsValid() {
		t.Error("geçersiz aralık adres vermemeli")
	}
}

func TestDoluncaEski(t *testing.T) {
	tb := YeniTablo(aralik, nil)
	basla := time.Now()
	engelli := tb.al("engelli.test", true)
	ad := func(i int) string { return fmt.Sprintf("ad%d.test", i) }
	ipler := make([]netip.Addr, enCok+1)
	for i := 1; i < enCok; i++ {
		if ipler[i] = tb.Al(ad(i)); !ipler[i].IsValid() {
			t.Fatalf("%d. adda adres kalmadı", i)
		}
	}
	tb.Al(ad(1)) // yeniden soruldu: en eski artık 2
	tb.Al("yeni.test")
	if a, ok := tb.Ad(ipler[2]); ok && a == ad(2) {
		t.Error("en uzun süredir sorulmayan düşmeli")
	}
	for ip, a := range map[netip.Addr]string{ipler[1]: ad(1), ipler[3]: ad(3), engelli: "engelli.test"} {
		if g, _ := tb.Ad(ip); g != a {
			t.Errorf("%s kalmalıydı: %q", a, g)
		}
	}
	for i := range enCok {
		tb.Al(fmt.Sprintf("ikinci%d.test", i))
	}
	if g, _ := tb.Ad(engelli); g != "engelli.test" {
		t.Error("engelli ad düşmemeli")
	}
	if n := len(tb.adlar); n != enCok || len(tb.konumlar) != n || tb.sira.Len() != n-1 {
		t.Errorf("tablo sınırı aşıldı: %d %d %d", n, len(tb.konumlar), tb.sira.Len())
	}
	if g := time.Since(basla); g > 10*time.Second {
		t.Errorf("200.000 ad %v sürdü", g)
	}
}

func TestTabloDolu(t *testing.T) {
	// Engelli bir sitenin sonsuz sayıda alt adı sorulabilir (ör. bir web sayfası
	// yaptırır): tablo dolunca en uzun süredir sorulmayan engelli ad düşer.
	tb := YeniTablo(netip.MustParsePrefix("198.18.0.0/28"), nil)
	ilk := tb.al("e0.test", true)
	for i := 1; i < 13; i++ {
		if !tb.al(fmt.Sprintf("e%d.test", i), true).IsValid() {
			t.Fatal("yer olmalı")
		}
	}
	tb.al("e0.test", true) // kullanılıyor: düşmemeli
	bitti := make(chan bool, 1)
	go func() {
		tamam := true
		for i := range 100 {
			tb.al("e0.test", true)
			tamam = tamam && tb.al(fmt.Sprintf("rastgele%d.test", i), true).IsValid()
		}
		bitti <- tamam
	}()
	select {
	case tamam := <-bitti:
		if !tamam {
			t.Fatal("dolu tabloda engelli ada adres verilmedi")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("dolu tabloda arama bitmedi")
	}
	if ad, _ := tb.Ad(ilk); ad != "e0.test" {
		t.Fatalf("kullanılan engelli ad düştü: %q", ad)
	}
}

func TestDusenAdresBekler(t *testing.T) {
	// Düşen adın IP'si bir programın elinde olabilir: hemen başka ada verilirse
	// program yanlış siteye bağlanır. Süre dolana kadar "bilinmiyor" denir.
	an := time.Unix(1000, 0)
	tb := YeniTablo(aralik, nil)
	tb.saat = func() time.Time { return an }
	tb.sinir = 3
	eski := tb.Al("eski.test")
	for i := range 3 {
		tb.Al(fmt.Sprintf("ad%d.test", i))
	}
	if ad, ok := tb.Ad(eski); ok {
		t.Fatalf("düşen adın IP'si %q oldu", ad)
	}
	tb.yeriSabitle = func(string) uint32 { return tb.konum(eski) } // yeni adlar aynı yere düşsün
	if ip := tb.Al("baska.test"); ip == eski {
		t.Fatal("düşen adın IP'si hemen başka ada verildi")
	}
	if ip := tb.Al("eski.test"); ip != eski {
		t.Fatalf("aynı ad geri gelince eski IP'sini almalı: %v", ip)
	}
	tb.Al("x1.test")
	tb.Al("x2.test")
	tb.Al("x3.test")
	an = an.Add(dusenBekler)
	if ip := tb.Al("sonra.test"); ip != eski {
		t.Fatalf("süre dolunca IP yeniden kullanılmalı: %v, beklenen %v", ip, eski)
	}
}

func TestTabloEszamanli(t *testing.T) {
	tb := YeniTablo(netip.MustParsePrefix("198.18.0.0/26"), nil)
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 2000 {
				ip := tb.al(fmt.Sprintf("ad%d.test", (i*7+g)%200), i%50 == 0)
				tb.Ad(ip)
			}
		}()
	}
	wg.Wait()
	if len(tb.adlar) != len(tb.konumlar) {
		t.Fatalf("tablolar ayrıştı: %d %d", len(tb.adlar), len(tb.konumlar))
	}
}

func TestTuzluYer(t *testing.T) {
	// Sahte IP yalnız addan hesaplanabilseydi bir web sayfası o IP'ye bağlanıp
	// siteye girilip girilmediğini anlayabilirdi.
	bir, iki := YeniTablo(aralik, []byte("bir")), YeniTablo(aralik, []byte("iki"))
	if bir.Al("a.test") == iki.Al("a.test") {
		t.Fatal("gizli değer sahte IP'yi değiştirmiyor")
	}
	if bir.Al("a.test") != YeniTablo(aralik, []byte("bir")).Al("a.test") {
		t.Fatal("yeniden başlayınca IP korunmalı")
	}
}

func TestBekciAdresi(t *testing.T) {
	// Bekçinin sahte IP'si hiçbir ada verilmez ve hep bekçi adına çevrilir.
	tb := YeniTablo(aralik, []byte("tuz"))
	b := tb.BekciAdresi()
	if b != netip.MustParseAddr("198.18.0.1") || !tb.Icinde(b) {
		t.Fatalf("bekçi adresi = %v", b)
	}
	if ad, ok := tb.Ad(b); !ok || ad != Bekci {
		t.Fatalf("bekçi adresinin adı = %q %v", ad, ok)
	}
	kucuk := YeniTablo(netip.MustParsePrefix("198.18.0.0/28"), nil)
	for i := range 40 {
		if ip := kucuk.Al(fmt.Sprintf("d%d.test", i)); ip == kucuk.BekciAdresi() {
			t.Fatalf("%d. ada bekçi adresi verildi", i)
		}
	}
	if ad, _ := kucuk.Ad(kucuk.BekciAdresi()); ad != Bekci {
		t.Fatalf("dolu tabloda bekçi adresinin adı = %q", ad)
	}
	for _, p := range []string{"198.18.0.0/31", "fc00::/18"} {
		if YeniTablo(netip.MustParsePrefix(p), nil).BekciAdresi().IsValid() {
			t.Errorf("%s: ad verilemeyen aralıkta bekçi adresi olmaz", p)
		}
	}
}
