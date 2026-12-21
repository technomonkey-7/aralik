package beyin

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
)

// baglaHedef ad'a hedefle bağlanır, bağlantıyı kapatır; kararı, süreyi ve bu
// çağrının bağlanmaya çalıştığı adresleri verir.
func (o *ortam) baglaHedef(t *testing.T, ad string, hedef netip.AddrPort) (k Karar, adresler []string, sure time.Duration, err error) {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), 10*time.Second)
	defer iptal()
	kayit := clientHello(t, ad)
	once := len(o.k.liste())
	basla := time.Now()
	c, k, err := o.b.BaglaHedef(ctx, ad, hedef, kayit)
	sure = time.Since(basla)
	if err == nil {
		c.Close()
	}
	for _, x := range o.k.liste()[once:] {
		adresler = append(adresler, x.adres)
	}
	return k, adresler, sure, err
}

func kapi443(ip netip.Addr) netip.AddrPort { return netip.AddrPortFrom(ip, 443) }

func TestHedefOnce(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 3*time.Second) // adaylar karışmasın
	const ad = "serbest.test"
	ipler := o.s.Adresler(ad)
	if a := o.ac(t, ad); a.err != nil { // son iyi adres artık ipler[0]
		t.Fatal(a.err)
	}

	disarida := netip.MustParseAddr("10.250.0.9")
	for _, hedef := range []netip.Addr{ipler[1], disarida, netip.AddrFrom16(ipler[1].As16())} {
		k, gidilen, _, err := o.baglaHedef(t, ad, kapi443(hedef))
		if err != nil {
			t.Fatalf("hedef %s: %v", hedef, err)
		}
		if k.Sebep != "doğrudan açıldı" || k.Yeni {
			t.Fatalf("karar = %+v", k)
		}
		if len(gidilen) == 0 || gidilen[0] != kapi443(hedef.Unmap()).String() {
			t.Fatalf("ilk deneme hedefe (%s) olmalıydı: %v", hedef, gidilen)
		}
	}

	// Kayıtlı sitede de: kayıtlı yöntem hedefin kendisine gider.
	const engelli = "yasak.test"
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: engelli, Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
		t.Fatal(err)
	}
	if a := o.ac(t, engelli); a.err != nil {
		t.Fatal(a.err)
	}
	hedef := o.s.Adresler(engelli)[1]
	k, gidilen, _, err := o.baglaHedef(t, engelli, kapi443(hedef))
	if err != nil || k.Sebep != "kayıtlı yöntem: bol:2" {
		t.Fatalf("%+v, %v", k, err)
	}
	if gidilen[0] != kapi443(hedef).String() {
		t.Fatalf("kayıtlı yöntem önce hedefe gitmeliydi: %v", gidilen)
	}
}

// Hedefin IP'si engelliyse adın öbür adresleri yine denenir.
func TestHedefEngelliyseOburAdres(t *testing.T) {
	t.Parallel()
	o := kur(t, sansurcu.Kural{}, 3*time.Second)
	const ad = "serbest.test"
	ipler := o.s.Adresler(ad)
	o.s.Engelle(ipler[1])
	_, gidilen, _, err := o.baglaHedef(t, ad, kapi443(ipler[1]))
	if err != nil {
		t.Fatalf("öbür adres açıktı: %v (%v)", err, gidilen)
	}
	if len(gidilen) < 2 || gidilen[0] != kapi443(ipler[1]).String() || gidilen[1] != kapi443(ipler[0]).String() {
		t.Fatalf("önce hedef, sonra öbür adres beklenirdi: %v", gidilen)
	}
}

func TestHedefKapisi(t *testing.T) {
	t.Parallel()
	o := kur(t, sansurcu.Kural{}, 3*time.Second)
	const ad = "serbest.test"
	ip := o.s.Adresler(ad)[0]
	for _, d := range []struct {
		hedef netip.AddrPort
		giden netip.AddrPort
	}{
		{netip.AddrPortFrom(ip, 8443), netip.AddrPortFrom(ip, 8443)},
		{netip.AddrPort{}, kapi443(ip)},
	} {
		if _, gidilen, _, err := o.baglaHedef(t, ad, d.hedef); err != nil || gidilen[0] != d.giden.String() {
			t.Fatalf("hedef %v: gidilen %v, hata %v", d.hedef, gidilen, err)
		}
	}
	once := len(o.k.liste())
	c, _, err := o.b.Bagla(context.Background(), ad, 8443, clientHello(t, ad))
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if g := o.k.liste()[once].adres; g != netip.AddrPortFrom(ip, 8443).String() {
		t.Fatalf("Bagla verilen kapıya gitmeliydi: %s", g)
	}
}

// asiliCozucu hiç cevap vermeyen şifreli DNS'tir.
type asiliCozucu struct{}

func (asiliCozucu) Ad() string { return "asili" }
func (asiliCozucu) Coz(ctx context.Context, _ string) ([]netip.Addr, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// Şifreli DNS yokken hedef tek başına yeter ve DNS'in zaman aşımı beklenmez.
func TestHedefDNSsiz(t *testing.T) {
	t.Parallel()
	o := kur(t, sansurcu.Kural{}, 3*time.Second)
	const ad = "serbest.test"
	hedef := kapi443(o.s.Adresler(ad)[0])
	o.b.T.Sure = 5 * time.Second

	o.b.T.Sifreli = kopukCozucu{}
	if _, gidilen, _, err := o.baglaHedef(t, ad, hedef); err != nil || len(gidilen) != 1 {
		t.Fatalf("hedef yetmeliydi: %v, %v", gidilen, err)
	}
	if _, _, _, err := o.baglaHedef(t, ad, netip.AddrPort{}); err == nil {
		t.Fatal("hedef de DNS de yokken açılmamalı")
	}
	o.b.T.Sifreli = asiliCozucu{}
	if _, _, sure, err := o.baglaHedef(t, ad, hedef); err != nil || sure > 3*time.Second {
		t.Fatalf("cevapsız DNS hedefi bekletmemeli: %v, %v", sure, err)
	}
}

func TestHedefKardesteKullanilmaz(t *testing.T) {
	t.Parallel()
	const ad = "lh4.ggpht.com"
	o := kur(t, sansurcu.Kural{}, 3*time.Second)
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: ad, Yontem: "kardes", Tur: "ip"}); err != nil {
		t.Fatal(err)
	}
	k, gidilen, _, err := o.baglaHedef(t, ad, kapi443(o.s.Adresler(ad)[0]))
	if err != nil || k.Sebep != "kayıtlı yöntem: kardes" {
		t.Fatalf("%+v, %v", k, err)
	}
	if gidilen[0] != kapi443(o.s.Adresler("www.google.com")[0]).String() {
		t.Fatalf("kardeş adrese gidilmeliydi: %v", gidilen)
	}
}

// Yöntemi "diger-ip" olan sitede ilk adres TCP kuruyor ama el sıkışmayı
// kesiyor: hedef o adresse yöntem hedefe değil öbür adrese gitmeli, yoksa
// öğrenilmiş site hiç açılmaz.
func TestHedefDigerIP(t *testing.T) {
	t.Parallel()
	const ad = "ipli.test"
	o := ogrenOrtami(t, sansurcu.Kural{})
	ipler := o.s.Adresler(ad)
	o.s.SunucuKusuru(netip.PrefixFrom(ipler[0], 32), func([][]byte) bool { return true })
	if _, site, err := o.b.Ogren(context.Background(), ad); err != nil || site == nil || site.Yontem != "h=diger-ip" {
		t.Fatalf("hazırlık: %+v %v", site, err)
	}
	k, gidilen, _, err := o.baglaHedef(t, ad, kapi443(ipler[0]))
	if err != nil || k.Sebep != "kayıtlı yöntem: h=diger-ip" {
		t.Fatalf("%+v, %v (%v)", k, err, gidilen)
	}
}

// ---- sabır ----

const (
	sabirSure = 500 * time.Millisecond
	cokSabir  = 20 * time.Second
)

func TestYavasTemizSite(t *testing.T) {
	t.Parallel()
	for _, d := range []struct {
		ad    string
		sabir time.Duration
		acik  bool
	}{{"sabırlı", cokSabir, true}, {"sabırsız", 0, false}} {
		t.Run(d.ad, func(t *testing.T) {
			t.Parallel()
			o := kur(t, engel, 50*time.Millisecond)
			o.b.T.Sure = sabirSure
			o.b.Sabir = d.sabir
			o.s.Yavaslat("yavas.test", 5*sabirSure)
			a := o.ac(t, "yavas.test")
			if acik := a.err == nil; acik != d.acik {
				t.Fatalf("açıldı mı: %v, beklenen %v (%v, %+v)", acik, d.acik, a.err, a.karar)
			}
			if d.acik && a.karar.Sebep != "doğrudan açıldı" {
				t.Fatalf("karar = %+v", a.karar)
			}
		})
	}
}

func TestEngelliHizli(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	o.b.Sabir = cokSabir
	a := o.ac(t, "yasak.test")
	if a.err != nil || a.karar.Yontem.Kimlik() == "dogrudan" {
		t.Fatalf("%v, %+v", a.err, a.karar)
	}
	if a.sure >= time.Second {
		t.Fatalf("sabır engelli siteyi yavaşlatmamalı: %v", a.sure)
	}
}

// Kayıtlı sitede doğrudan deneme sabırlı değildir.
func TestSabirYalnizBilinmeyende(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	o.b.T.Sure = sabirSure
	o.b.Sabir = cokSabir
	if err := o.d.SiteYaz("ev", hafiza.Site{Ad: "yavas.test", Yontem: "dogrudan", Tur: "dns"}); err != nil {
		t.Fatal(err)
	}
	o.s.Yavaslat("yavas.test", 5*sabirSure)
	if a := o.ac(t, "yavas.test"); a.err == nil {
		t.Fatalf("kayıtlı sitede sabır olmamalı: %+v", a.karar)
	}
	o.b.Durdur()
}

// TCP kurulamıyorsa sabır beklenmez.
func TestSabirTCPyiUzatmaz(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	o.b.T.Sure = sabirSure
	o.b.Sabir = cokSabir
	for _, ip := range o.s.Adresler("kapali.test") {
		o.s.Engelle(ip)
	}
	_, _, sure, err := o.baglaHedef(t, "kapali.test", netip.AddrPort{})
	if err == nil || sure > 5*time.Second {
		t.Fatalf("hata %v, %v", err, sure)
	}
}

// Adaylar tükendiyse ve tünel varsa doğrudan yalnız T.Sure kadar daha beklenir.
func TestSabirTunel(t *testing.T) {
	t.Parallel()
	o := kur(t, sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz"}, 50*time.Millisecond)
	o.b.T.Sure = sabirSure
	o.b.Sabir = cokSabir
	cikis := yeniKayitci(sansurcu.Yeni(t, sansurcu.Kural{}).Cevir)
	o.b.Tunel = cikis.Cevir
	k, gidilen, sure, err := o.baglaHedef(t, "yasak.test", netip.AddrPort{})
	if err != nil || k.Yontem.Tasima != "tunel" {
		t.Fatalf("%v, %+v", err, k)
	}
	if len(gidilen) != 4 {
		t.Fatalf("tünelden önce doğrudan ve 3 aday denenmeliydi: %v", gidilen)
	}
	if sure < 2*sabirSure || sure > 5*time.Second {
		t.Fatalf("tünele geçiş %v sürdü", sure)
	}
}

// Tünel varken de yavaş ama temiz site, adaylar tükendikten sonraki T.Sure
// içinde cevap verirse doğrudan açılır.
func TestSabirTuneldenOnce(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	o.b.T.Sure = 1500 * time.Millisecond
	o.b.Sabir = cokSabir
	o.s.Yavaslat("yavas.test", 2200*time.Millisecond) // adaylar ~1,85 sn'de tükenir, tünel ~3,35'te
	tk := yeniKayitci(o.s.Cevir)
	o.b.Tunel = tk.Cevir
	k, _, _, err := o.baglaHedef(t, "yavas.test", netip.AddrPort{})
	if err != nil || k.Yontem.Kimlik() != "dogrudan" || len(tk.liste()) != 0 {
		t.Fatalf("%v, %+v, tünel %d", err, k, len(tk.liste()))
	}
}

// ---- Ham ve Adresler ----

func TestHam(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	o.b.T.Sure = sabirSure
	const ad = "posta.test"
	ipler := o.s.Adresler(ad)
	dene := func(ad string, hedef netip.AddrPort) ([]string, error) {
		once := len(o.k.liste())
		c, err := o.b.Ham(context.Background(), ad, hedef)
		if err == nil {
			c.Close()
		}
		var g []string
		for _, x := range o.k.liste()[once:] {
			g = append(g, x.adres)
		}
		return g, err
	}
	gercek := netip.AddrPortFrom(ipler[1], 22)
	if g, err := dene("", gercek); err != nil || len(g) != 1 || g[0] != gercek.String() {
		t.Fatalf("gerçek hedef: %v, %v", g, err)
	}
	// Hedefin adresi yoksa (sahte IP) kapı korunur, adres şifreli DNS'ten gelir.
	o.s.Engelle(ipler[0])
	g, err := dene(ad, netip.AddrPortFrom(netip.Addr{}, 587))
	if err != nil || len(g) != 2 || g[0] != netip.AddrPortFrom(ipler[0], 587).String() || g[1] != netip.AddrPortFrom(ipler[1], 587).String() {
		t.Fatalf("adla: %v, %v", g, err)
	}
	// Verilen adres kapalıysa başka adrese geçilmez: program gerçek hatayı görür.
	if g, err := dene(ad, netip.AddrPortFrom(ipler[0], 22)); err == nil || len(g) != 1 {
		t.Fatalf("kapalı hedef: %v, %v", g, err)
	}
}

func TestAdresler(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	say := &sayanCozucu{ic: o.s}
	o.b.T.Sifreli = say
	beklenen := o.s.Adresler("a.test")
	for range 2 {
		ipler, err := o.b.Adresler(context.Background(), "A.test.")
		if err != nil || len(ipler) != 2 || ipler[0] != beklenen[0] || ipler[1] != beklenen[1] {
			t.Fatalf("%v, %v", ipler, err)
		}
		ipler[0] = netip.Addr{} // çağıran değiştirse de önbellek bozulmaz
	}
	if n := say.n.Load(); n != 1 {
		t.Fatalf("önbellekten gelmeliydi: %d sorgu", n)
	}
	o.b.T.Sifreli = kopukCozucu{}
	if _, err := o.b.Adresler(context.Background(), "b.test"); err == nil {
		t.Fatal("DNS hatası dönmeliydi")
	}
}
