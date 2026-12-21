package beyin

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
)

// ogrenSure öğrenme testlerinde deneme süresidir: sessizlik bunu bekler,
// cevaplar yük altında bile bunun içinde gelir.
const ogrenSure = 700 * time.Millisecond

func ogrenOrtami(t *testing.T, kural sansurcu.Kural) *ortam {
	t.Helper()
	o := kur(t, kural, 50*time.Millisecond)
	o.b.T.Sure = ogrenSure
	return o
}

func TestOgrenEngelli(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	son, site, err := o.b.Ogren(context.Background(), "yasak.test")
	if err != nil {
		t.Fatal(err)
	}
	if son.Tur != teshis.SNISessiz || site == nil {
		t.Fatalf("tür %q, site %+v; kanıt %q", son.Tur, site, son.Kanit)
	}
	if site.Yontem != "bol:2" || site.Tur != "sni-sessiz" || !site.Dogrulandi.Equal(o.saat.Simdi()) {
		t.Fatalf("site = %+v", site)
	}
	if k, ok := o.d.Site("ev", "yasak.test"); !ok || k != *site {
		t.Fatalf("depodaki kayıt = %+v", k)
	}
	if n := o.d.Dogrulanan("ev", "bol:2"); n != 1 {
		t.Fatalf("bol:2 bir sitede doğrulanmış sayılmalı: %d", n)
	}
	if h := o.d.Hat("ev", "sni-sessiz")["bol:2"]; h == nil || h.Basari < 1 {
		t.Fatalf("hat bilgisi işlenmeli: %+v", h)
	}
	// Canlı yol artık kayıtlı yöntemi kullanır.
	if a := o.ac(t, "yasak.test"); a.err != nil || a.karar.Sebep != "kayıtlı yöntem: bol:2" {
		t.Fatalf("%+v", a)
	}
}

func TestOgrenTemizYazmaz(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	son, site, err := o.b.Ogren(context.Background(), "serbest.test")
	if err != nil || son.Tur != teshis.Acik || site != nil {
		t.Fatalf("tür %q, site %+v, hata %v", son.Tur, site, err)
	}
	hafizaBos(t, o)
}

func hafizaBos(t *testing.T, o *ortam) {
	t.Helper()
	o.b.Bitir()
	if s := o.d.Siteler("ev"); len(s) != 0 {
		t.Fatalf("site yazılmamalı: %+v", s)
	}
	for _, tur := range teshis.Turler() {
		if h := o.d.Hat("ev", string(tur)); len(h) != 0 {
			t.Fatalf("hat bilgisi yazılmamalı: %s %+v", tur, h)
		}
	}
}

func TestOgrenKapaliYazmaz(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, sansurcu.Kural{})
	o.b.T.Sure = 300 * time.Millisecond // her şey sessiz; cevap beklenmiyor
	o.s.Kapat("olu.test")
	son, site, err := o.b.Ogren(context.Background(), "olu.test")
	if err != nil || son.Tur != teshis.SiteKapali || site != nil {
		t.Fatalf("tür %q, site %+v, hata %v", son.Tur, site, err)
	}
	hafizaBos(t, o)
	ip := o.s.Adresler("olu.test")[0]
	for _, k := range []string{"bol:1", "bol:2", "bol:3"} {
		if o.d.Kusur("ev", ip, k) {
			t.Fatalf("kapalı sitede kusur yazılmamalı: %s", k)
		}
	}
}

func TestOgrenSahteSertifika(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sahte-sertifika", Yakala: sansurcu.Superonline()})
	son, site, err := o.b.Ogren(context.Background(), "yasak.test")
	if err != nil {
		t.Fatal(err)
	}
	if son.Tur != teshis.SahteSertifika || site == nil || site.Yontem != "bol:2" || site.Tur != "sahte-sertifika" {
		t.Fatalf("tür %q, site %+v; kanıt %q", son.Tur, site, son.Kanit)
	}
}

func TestArchivePh(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	ip := o.s.Adresler("yasak.test")[0]
	o.s.SunucuKusuru(netip.PrefixFrom(ip, 32), func(p [][]byte) bool { return len(p) > 1 && len(p[0]) == 1 })
	_, site, err := o.b.Ogren(context.Background(), "yasak.test")
	if err != nil {
		t.Fatal(err)
	}
	if site == nil || site.Yontem != "bol:2" {
		t.Fatalf("site = %+v", site)
	}
	if !o.d.Kusur("ev", ip, "bol:1") {
		t.Fatal("1 bayta RST veren sunucuda bol:1 kusurlu yazılmalı")
	}
	if o.d.Kusur("ev", ip, "bol:2") || o.d.Kusur("ev", ip, "bol:3") {
		t.Fatal("açan yöntemler kusurlu sayılmamalı")
	}
	if got := kimlikler(o.b.Adaylar("ev", "yasak.test", ip, "")); contains(got, "bol:1") {
		t.Fatalf("kusurlu yöntem aday olmamalı: %v", got)
	}
}

func TestEngelKalkti(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	if _, site, err := o.b.Ogren(context.Background(), "yasak.test"); err != nil || site == nil {
		t.Fatalf("öğrenilemedi: %+v %v", site, err)
	}
	o.s.KuralDegis(sansurcu.Kural{})
	o.saat.Ilerle(25 * time.Hour)
	// 24 saati dolmamış kayıt yeniden sınanmaz.
	taze := hafiza.Site{Ad: "taze.test", Yontem: "bol:2", Tur: "sni-sessiz", Dogrulandi: o.saat.Simdi().Add(-time.Hour)}
	if err := o.d.SiteYaz("ev", taze); err != nil {
		t.Fatal(err)
	}
	o.b.YenidenSina(context.Background())
	if s, ok := o.d.Site("ev", "yasak.test"); ok {
		t.Fatalf("engel kalkınca kayıt silinmeliydi: %+v", s)
	}
	if s, ok := o.d.Site("ev", "taze.test"); !ok || s != taze {
		t.Fatalf("taze kayıt değişmemeli: %+v", s)
	}
}

func TestYenidenSinaTazeler(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	if _, site, err := o.b.Ogren(context.Background(), "yasak.test"); err != nil || site == nil {
		t.Fatalf("öğrenilemedi: %+v %v", site, err)
	}
	o.saat.Ilerle(25 * time.Hour)
	o.b.YenidenSina(context.Background())
	s, ok := o.d.Site("ev", "yasak.test")
	if !ok || s.Yontem != "bol:2" || !s.Dogrulandi.Equal(o.saat.Simdi()) {
		t.Fatalf("engel sürüyorsa kayıt tazelenmeli: %+v %v", s, ok)
	}
}

func TestKilitli(t *testing.T) {
	t.Parallel()
	o := ogrenOrtami(t, engel)
	kilitli := hafiza.Site{Ad: "yasak.test", Yontem: "bol:3", Tur: "sni-sessiz", Dogrulandi: o.saat.Simdi(), Kilitli: true}
	if err := o.d.SiteYaz("ev", kilitli); err != nil {
		t.Fatal(err)
	}
	if _, site, err := o.b.Ogren(context.Background(), "yasak.test"); err != nil || site != nil {
		t.Fatalf("kilitli kayıt üzerine öğrenilmemeli: %+v %v", site, err)
	}
	o.s.KuralDegis(sansurcu.Kural{})
	o.saat.Ilerle(48 * time.Hour)
	o.b.YenidenSina(context.Background())
	if s, ok := o.d.Site("ev", "yasak.test"); !ok || s != kilitli {
		t.Fatalf("kilitli kayıt değişmemeli: %+v %v", s, ok)
	}
}

// TestUcSiteKurali: temel üçlü dışındaki bir yöntem, 3 farklı sitede 2/2
// doğrulanmadan canlı adaylara girmez.
func TestUcSiteKurali(t *testing.T) {
	t.Parallel()
	// Sansürcü yalnız en az 3 parçaya bölünmüş açılışı kaçırıyor: temel üçlü
	// geçmez, Temel()'deki bol:1,40 geçer.
	uc := sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: func(p [][]byte) bool { return len(p) < 3 }}
	o := ogrenOrtami(t, uc)
	ctx := context.Background()
	ogren := func(ad string) {
		t.Helper()
		// teşhisi atla (aynı sonucu verir, süreyi kısaltır)
		son := teshis.Sonuc{Ad: ad, Tur: teshis.SNISessiz, IPler: o.s.Adresler(ad)}
		site, err := o.b.ogren(ctx, ad, son)
		if err != nil || site == nil || site.Yontem != "bol:1,40" {
			t.Fatalf("%s: site %+v, hata %v", ad, site, err)
		}
	}
	adayMi := func() bool {
		return contains(kimlikler(o.b.Adaylar("ev", "x.yasak.test", netip.MustParseAddr("10.9.9.9"), "")), "bol:1,40")
	}
	ogren("a.yasak.test")
	ogren("a.yasak.test") // aynı site iki kez sayılmaz
	ogren("b.yasak.test")
	if adayMi() {
		t.Fatalf("2 sitede doğrulanmış yöntem aday olmamalı (doğrulanan %d)", o.d.Dogrulanan("ev", "bol:1,40"))
	}
	ogren("c.yasak.test")
	if !adayMi() {
		t.Fatalf("3 sitede doğrulanınca aday olmalı (doğrulanan %d)", o.d.Dogrulanan("ev", "bol:1,40"))
	}
	if got := kimlikler(o.b.Adaylar("ev", "x.yasak.test", netip.MustParseAddr("10.9.9.9"), "")); got[0] != "bol:1,40" {
		t.Fatalf("doğrulanmış ve başarılı yöntem önde olmalı: %v", got)
	}
}
