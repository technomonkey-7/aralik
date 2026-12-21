package beyin

import (
	"net/netip"
	"testing"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
)

// TestKendiniOnarir: bol:2 ile öğrenilmiş 5 site; sansürcü kuralını değiştirir
// (yalnız en az 3 parçaya bölünmüş açılış geçer). Canlı bağlantılar başarısız
// olur; başka müdahale olmadan sanal 2 dakika içinde 5 site yeniden açılır ve
// depodaki yöntem değişir. Sanal saat; gerçek bekleme yok.
func TestKendiniOnarir(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	o.b.T.Sure = ogrenSure
	adlar := []string{"a.yasak.test", "b.yasak.test", "c.yasak.test", "d.yasak.test", "e.yasak.test"}
	for _, ad := range adlar {
		if err := o.d.SiteYaz("ev", hafiza.Site{Ad: ad, Yontem: "bol:2", Tur: "sni-sessiz", Dogrulandi: o.saat.Simdi()}); err != nil {
			t.Fatal(err)
		}
	}
	o.hatOgret(t, "sni-sessiz", "bol:2", 5)
	for _, ad := range adlar {
		if a := o.ac(t, ad); a.err != nil || a.karar.Sebep != "kayıtlı yöntem: bol:2" {
			t.Fatalf("başta %s kayıtlı yöntemle açılmalı: %+v", ad, a)
		}
	}

	basla := o.saat.Simdi()
	o.s.KuralDegis(sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "rst", Yakala: func(p [][]byte) bool { return len(p) < 3 }})
	for _, ad := range adlar {
		o.saat.Ilerle(10 * time.Second)
		if a := o.ac(t, ad); a.err == nil {
			t.Fatalf("%s yeni kuralda eski yöntemle açılmamalıydı: %+v", ad, a.karar)
		}
	}

	o.b.Bitir() // arka plandaki onarımın bitmesini bekle; sanal saat ilerlemiyor
	o.saat.Ilerle(10 * time.Second)
	for _, ad := range adlar {
		a := o.ac(t, ad)
		if a.err != nil {
			t.Fatalf("%s onarımdan sonra açılmalı: %v", ad, a.err)
		}
		s, ok := o.d.Site("ev", ad)
		if !ok || s.Yontem == "bol:2" {
			t.Fatalf("%s: depodaki yöntem değişmeliydi: %+v", ad, s)
		}
		if a.karar.Sebep != "kayıtlı yöntem: "+s.Yontem {
			t.Fatalf("%s yeni kayıtlı yöntemle açılmalı: %+v", ad, a.karar)
		}
	}
	if gecen := o.saat.Simdi().Sub(basla); gecen > 2*time.Minute {
		t.Fatalf("sanal 2 dakika içinde onarılmalıydı: %v", gecen)
	}
	if n := o.b.labKosu.Load(); n == 0 {
		t.Fatal("hat değişti: laboratuvar koşmalıydı")
	}
	if kalan := o.b.labSinir.Kalan(o.saat.Simdi()); kalan < 0 || kalan > 60 {
		t.Fatalf("laboratuvar sınırı: %d", kalan)
	}
}

// TestTekSiteYenidenTeshis: yalnız bir site bozulursa yalnız o site yeniden
// teşhis edilir; laboratuvar koşmaz.
func TestTekSiteYenidenTeshis(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	o.b.T.Sure = ogrenSure
	for _, ad := range []string{"bozuk.yasak.test", "saglam.yasak.test"} {
		if err := o.d.SiteYaz("ev", hafiza.Site{Ad: ad, Yontem: "bol:2", Tur: "sni-sessiz", Dogrulandi: o.saat.Simdi()}); err != nil {
			t.Fatal(err)
		}
	}
	// Yalnız bu sitenin sunucusu bol:2'yi RST ile kesiyor (archive.ph gibi).
	ip := o.s.Adresler("bozuk.yasak.test")[0]
	o.s.SunucuKusuru(netip.PrefixFrom(ip, 32), func(p [][]byte) bool { return len(p) > 1 && len(p[0]) == 2 })
	if a := o.ac(t, "bozuk.yasak.test"); a.err == nil && a.karar.Sebep == "kayıtlı yöntem: bol:2" {
		t.Fatalf("kayıtlı yöntem tutmamalıydı: %+v", a.karar)
	}
	o.b.Bitir()
	if n := o.b.labKosu.Load(); n != 0 {
		t.Fatalf("tek site için laboratuvar koşmamalı: %d", n)
	}
	s, _ := o.d.Site("ev", "bozuk.yasak.test")
	if s.Yontem == "bol:2" {
		t.Fatalf("bozulan site yeniden öğrenilmeli: %+v", s)
	}
	if s, _ := o.d.Site("ev", "saglam.yasak.test"); s.Yontem != "bol:2" {
		t.Fatalf("sağlam siteye dokunulmamalı: %+v", s)
	}
}

// TestDurdur: süren bir onarım Durdur ile kesilir; Durdur beklemeden döner.
func TestDurdur(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	o.b.T.Sure = time.Second
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: "olu.yasak.test", Yontem: "bol:2", Tur: "sni-sessiz", Dogrulandi: o.saat.Simdi()}); err != nil {
		t.Fatal(err)
	}
	o.s.Kapat("olu.yasak.test") // yeniden teşhis saniyeler sürer (her şey sessiz)
	if a := o.ac(t, "olu.yasak.test"); a.err == nil {
		t.Fatal("kapalı site açılmamalı")
	}
	basla := time.Now()
	o.b.Durdur()
	if gecen := time.Since(basla); gecen > time.Second {
		t.Fatalf("Durdur süren onarımı kesmeliydi: %v", gecen)
	}
	o.b.onarimIste("olu.yasak.test") // durdurulmuş beyin yeni onarım başlatmaz
	o.b.mu.Lock()
	calisiyor := o.b.on.calisiyor
	o.b.mu.Unlock()
	if calisiyor {
		t.Fatal("Durdur'dan sonra onarım başlamamalı")
	}
}
