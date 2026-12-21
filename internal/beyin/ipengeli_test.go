package beyin

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
	"aralik/internal/yontem"
)

// adresine bağlanıldı mı: kayıtçının gördüğü isteklerden.
func baglanildi(c []cevirme, ip netip.Addr) bool {
	hedef := netip.AddrPortFrom(ip, 443).String()
	for _, x := range c {
		if x.adres == hedef {
			return true
		}
	}
	return false
}

// Superonline bazı sunucuları IP'den engelliyor: aynı adın öbür adresi açıkken
// canlı yol yalnız ilk adresi denememeli.
func TestCokluIP(t *testing.T) {
	t.Parallel()
	const ad = "cok.test"
	o := kur(t, sansurcu.Kural{Yasak: []string{ad}, Tepki: "ip"}, 3*time.Second) // adaylar karışmasın
	ipler := o.s.Adresler(ad)
	a := o.ac(t, ad)
	if a.err != nil {
		t.Fatalf("ikinci adres açıktı: %v (%+v)", a.err, a.karar)
	}
	if a.karar.Yontem.Kimlik() != "dogrudan" {
		t.Fatalf("karar = %+v", a.karar)
	}
	if a.sure > 1500*time.Millisecond {
		t.Fatalf("ikinci adrese geçmek %v sürdü; 250 ms aralık beklenirdi", a.sure)
	}
	if !baglanildi(o.k.liste(), ipler[1]) {
		t.Fatalf("ikinci adrese bağlanılmadı: %+v", o.k.liste())
	}

	// Son çalışan adres öne alınır: ikinci bağlantı engelli adresi hiç beklemez.
	once := len(o.k.liste())
	a = o.ac(t, ad)
	if a.err != nil {
		t.Fatal(a.err)
	}
	if yeni := o.k.liste()[once:]; len(yeni) == 0 || yeni[0].adres != netip.AddrPortFrom(ipler[1], 443).String() {
		t.Fatalf("ilk istek çalışan adrese gitmeliydi: %+v", yeni)
	}
	if baglanildi(o.k.liste()[once:], ipler[0]) {
		t.Fatalf("engelli adres yeniden denendi: %+v", o.k.liste()[once:])
	}
}

// Adın bütün adresleri engelliyse ve ad Google ailesindense kardeş sunucu
// asıl adın sertifikasıyla açar; hat bilgisi boşken de.
func TestKardesIPEngelinde(t *testing.T) {
	t.Parallel()
	const ad = "lh4.ggpht.com"
	o := kur(t, sansurcu.Kural{}, 50*time.Millisecond)
	for _, ip := range o.s.Adresler(ad) {
		o.s.Engelle(ip)
	}
	a := o.ac(t, ad)
	if a.err != nil {
		t.Fatalf("kardeş sunucu açmalıydı: %v (%+v)", a.err, a.karar)
	}
	if a.karar.Yontem.Kimlik() != "kardes" || !a.karar.Yeni {
		t.Fatalf("karar = %+v", a.karar)
	}
	if a.sure > 3*time.Second {
		t.Fatalf("kardeşe geçmek %v sürdü", a.sure)
	}
	if !baglanildi(o.k.liste(), o.s.Adresler("www.google.com")[0]) {
		t.Fatalf("kardeş adrese bağlanılmadı: %+v", o.k.liste())
	}
}

// googletagmanager: kendi adresleri engelli, kardeş adreste de ad engeli var.
func TestKardesBolIPEngelinde(t *testing.T) {
	t.Parallel()
	const ad = "www.googletagmanager.com"
	o := kur(t, sansurcu.Kural{Yasak: []string{ad}, Tepki: "sessiz", Yakala: sansurcu.Superonline()}, 50*time.Millisecond)
	for _, ip := range o.s.Adresler(ad) {
		o.s.Engelle(ip)
	}
	a := o.ac(t, ad)
	if a.err != nil {
		t.Fatalf("kardeş + bölme açmalıydı: %v (%+v)", a.err, a.karar)
	}
	if a.karar.Yontem.Kimlik() != "bol:2;h=kardes" {
		t.Fatalf("karar = %+v", a.karar)
	}
}

// TCP kurulabiliyorsa engel IP'de değildir: kardeş sunucuya hiç gidilmez
// (kazanan sertifikaya bakılmadan seçildiği için gereksiz kardeş riskli).
func TestKardesTCPVarkenDenenmez(t *testing.T) {
	t.Parallel()
	const ad = "x.ggpht.com"
	o := kur(t, sansurcu.Kural{Yasak: []string{ad}, Tepki: "sessiz"}, 50*time.Millisecond) // hiçbir bölme geçmez
	o.b.T.Sure = kisaSure
	a := o.ac(t, ad)
	if a.err == nil {
		t.Fatalf("açılmamalıydı: %+v", a.karar)
	}
	for _, ip := range o.s.Adresler("www.google.com") {
		if baglanildi(o.k.liste(), ip) {
			t.Fatalf("TCP kurulmuşken kardeş denendi: %+v", o.k.liste())
		}
	}
}

func TestOgrenDigerIP(t *testing.T) {
	t.Parallel()
	const ad = "ipli.test"
	o := ogrenOrtami(t, sansurcu.Kural{Yasak: []string{ad}, Tepki: "ip"})
	son, site, err := o.b.Ogren(context.Background(), ad)
	if err != nil {
		t.Fatal(err)
	}
	if son.Tur != teshis.IPEngeli || site == nil {
		t.Fatalf("tür %q, site %+v; kanıt %q", son.Tur, site, son.Kanit)
	}
	if site.Yontem != "h=diger-ip" || site.Tur != "ip" {
		t.Fatalf("site = %+v", site)
	}
	if a := o.ac(t, ad); a.err != nil || a.karar.Sebep != "kayıtlı yöntem: h=diger-ip" {
		t.Fatalf("%+v", a)
	}
}

func TestOgrenKardesBol(t *testing.T) {
	t.Parallel()
	const ad = "www.googletagmanager.com"
	o := ogrenOrtami(t, sansurcu.Kural{Yasak: []string{ad}, Tepki: "sessiz", Yakala: sansurcu.Superonline()})
	for _, ip := range o.s.Adresler(ad) {
		o.s.Engelle(ip)
	}
	son, site, err := o.b.Ogren(context.Background(), ad)
	if err != nil {
		t.Fatal(err)
	}
	if son.Tur != teshis.IPEngeli || site == nil {
		t.Fatalf("tür %q, site %+v; kanıt %q", son.Tur, site, son.Kanit)
	}
	if site.Yontem != "bol:2;h=kardes" || site.Tur != "ip" {
		t.Fatalf("site = %+v", site)
	}
}

// Kardeş sunucunun sertifikası asıl adı tutmuyorsa bu "sitenin kendi bozuk
// sertifikası" değildir: kardeş yol yalnız geçerli sertifikayla sayılır.
func TestKardesBozukSertifikaSayilmaz(t *testing.T) {
	t.Parallel()
	const ad = "lh9.ggpht.com"
	o := ogrenOrtami(t, sansurcu.Kural{})
	o.s.KendiSertifikasi("www.google.com")
	var y yontem.Yontem
	for _, x := range yontem.Temel() {
		if x.Kimlik() == "kardes" {
			y = x
		}
	}
	ok, _, _, _ := o.b.ikiKez(context.Background(), ad, o.s.Adresler("www.google.com")[0], y)
	if ok {
		t.Fatal("yanlış sertifikalı kardeş yol başarılı sayıldı")
	}
}

// Teşhis DNS engeli dedikten sonra doğru adres de kapanabilir (gerçek hatta
// googletagmanager: adresleri ayrıca IP'den engelli). Öğrenme bırakmamalı:
// site listeye girmezse tarayıcı sistem DNS'inden 127.0.0.1 alır.
func TestOgrenDNSAdresKapandi(t *testing.T) {
	t.Parallel()
	const ad = "www.googletagmanager.com"
	o := ogrenOrtami(t, sansurcu.Kural{Yasak: []string{ad}, Tepki: "sessiz", Yakala: sansurcu.Superonline()})
	ipler := o.s.Adresler(ad)
	for _, ip := range ipler {
		o.s.Engelle(ip)
	}
	site, err := o.b.ogren(context.Background(), ad, teshis.Sonuc{Ad: ad, Tur: teshis.DNSEngeli, IPler: ipler})
	if err != nil {
		t.Fatal(err)
	}
	if site == nil || site.Yontem != "bol:2;h=kardes" || site.Tur != "ip" {
		t.Fatalf("site = %+v", site)
	}
}

// DNS engelinde doğru adreslerden biri kapalıysa öbürü yeter.
func TestOgrenDNSCokluAdres(t *testing.T) {
	t.Parallel()
	const ad = "dnsli.test"
	o := ogrenOrtami(t, sansurcu.Kural{})
	ipler := o.s.Adresler(ad)
	o.s.Engelle(ipler[0])
	site, err := o.b.ogren(context.Background(), ad, teshis.Sonuc{Ad: ad, Tur: teshis.DNSEngeli, IPler: ipler})
	if err != nil {
		t.Fatal(err)
	}
	if site == nil || site.Yontem != "dogrudan" || site.Tur != "dns" {
		t.Fatalf("site = %+v", site)
	}
}
