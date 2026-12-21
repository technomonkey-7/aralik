package beyin

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/puan"
	"aralik/internal/teshis"
	"aralik/internal/yontem"
)

// yenidenSinaAraligi bir kaydın yeniden sınanmadan önce geçmesi gereken süredir.
const yenidenSinaAraligi = 24 * time.Hour

// Ogren adı teşhis eder; engelliyse canlı yoldan ayrı bağlantılarla (yalnız el
// sıkışması) yöntem arar ve doğrulananı hafızaya yazar. Teşhis acik ya da
// site-kapali ise hafızaya hiçbir şey yazılmaz; acik ad bellekteki temiz
// listesine girer. Yazmak için doğrudan yol 2/2 başarısız,
// yöntem 2/2 başarılı olmalıdır (acik, ya da iki denemede aynı sertifikayla
// bozuk-sertifika: sitenin kendi sertifikası bozuk). DNS engelinde doğru adresle
// doğrudan yol 2/2 açıksa "dogrudan" yazılır (şifreli DNS yeter). Kilitli kayıt
// değişmez. Yazılmadıysa site nil döner.
func (b *Beyin) Ogren(ctx context.Context, ad string) (teshis.Sonuc, *hafiza.Site, error) {
	if b.T == nil {
		return teshis.Sonuc{}, nil, errors.New("teşhisçi tanımlı değil")
	}
	ag := b.ag()
	son := b.T.Bak(ctx, norm(ad))
	site, err := (*hafiza.Site)(nil), ctx.Err()
	if err == nil && b.ag() != ag {
		err = errAgDegisti
	}
	if err == nil {
		site, err = b.ogren(ctx, ad, son)
	}
	b.sinandi(son, site, err)
	return son, site, err
}

var errAgDegisti = errors.New("teşhis sürerken ağ değişti")

func (b *Beyin) sinandi(son teshis.Sonuc, site *hafiza.Site, err error) {
	if b.Sinandi != nil {
		b.Sinandi(son, site, err)
	}
}

// adayDenemesi öğrenmede denenen tek bir yöntem ve sonucudur.
type adayDenemesi struct {
	y     yontem.Yontem
	ip    netip.Addr
	ok    bool // 2/2 başarılı
	rst   bool // bir denemede RST
	iptal bool // sonuç bilinmiyor (bağlam bitti ya da iptal edildi)
	sure  time.Duration
}

// ogren hazır bir teşhis sonucuyla öğrenir (bkz. Ogren).
func (b *Beyin) ogren(ctx context.Context, ad string, son teshis.Sonuc) (*hafiza.Site, error) {
	if b.D == nil || b.T == nil {
		return nil, errors.New("hafıza ya da teşhisçi tanımlı değil")
	}
	ad = norm(ad)
	ag := b.ag()
	switch son.Tur {
	case teshis.Acik:
		b.temizEkle(ag, ad) // öğrenilecek bir şey yok; yalnız bellekte temiz sayılır
		return nil, nil
	case teshis.SiteKapali:
		return nil, nil
	}
	if len(son.IPler) == 0 {
		return nil, nil // denenecek adres yok
	}
	if s, ok := b.D.Site(ag, ad); ok && s.Kilitli {
		return nil, nil
	}
	ipler := son.IPler
	tur := string(son.Tur)
	// sni-rst'de RST sansürcüden de gelebilir: sunucu kusuru sayılmaz.
	kusurSay := son.Tur != teshis.SNIRST

	if son.Tur == teshis.DNSEngeli {
		// Doğru adresle doğrudan yol (şifreli DNS yeter), ilk 3 adreste.
		var dog []adayDenemesi
		for _, ip := range ipler[:min(len(ipler), 3)] {
			dog = append(dog, adayDenemesi{y: yontem.Dogrudan(), ip: ip})
		}
		i := b.adaylariDene(ctx, ad, dog, false)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b.isle(ag, tur, ad, dog, false)
		if i >= 0 {
			return b.siteYaz(ag, ad, dog[i].y, tur)
		}
		// Doğru adresler de kapalı (ayrıca IP engeli olabilir): öbür yollar denenir.
	} else if b.dogrudanAciliyor(ctx, ad, ipler[0]) {
		return nil, ctx.Err() // engel 2/2 görülmedi: öğrenilecek bir şey yok
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	denenen := map[string]bool{"dogrudan": true}
	hazirla := func(liste []yontem.Yontem) []adayDenemesi {
		var out []adayDenemesi
		for _, y := range liste {
			k := y.Kimlik()
			if denenen[k] {
				continue
			}
			denenen[k] = true
			if ip, ok := b.hedefSec(ctx, ag, ad, ipler, y); ok {
				out = append(out, adayDenemesi{y: y, ip: ip})
			}
		}
		return out
	}
	canli := b.Adaylar(ag, ad, ipler[0], tur)
	kalan := append(tunelsiz(yontem.Temel()[1:]), tunelsiz(b.hatYontemleri(ag, tur))...)
	asamalar := []struct {
		hazir       func() []adayDenemesi // geç çağrılır: önceki aşamada yazılan kusurlar sayılsın
		sonunaKadar bool
	}{
		// IP engelinde önce sitenin kendi öbür adresleri.
		{func() []adayDenemesi { return b.digerAdresler(ag, son.Tur, ipler, denenen) }, false},
		// A: canlı adaylar; hepsi sonuna kadar denenir (kusurları da öğrenilsin).
		{func() []adayDenemesi { return hazirla(canli) }, true},
		// B: Temel()'in kalanı ve hat bilgisindeki henüz doğrulanmamış yöntemler.
		{func() []adayDenemesi { return hazirla(kalan) }, false},
		// C: tünel, son çare.
		{func() []adayDenemesi { return hazirla([]yontem.Yontem{tunel()}) }, true},
	}
	for _, a := range asamalar {
		liste := a.hazir()
		if len(liste) == 0 {
			continue
		}
		i := b.adaylariDene(ctx, ad, liste, a.sonunaKadar)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b.isle(ag, tur, ad, liste, kusurSay)
		if i >= 0 {
			return b.siteYaz(ag, ad, liste[i].y, kayitTuru(son.Tur, liste[i].y))
		}
	}
	return nil, nil
}

// digerAdresler IP engelinde sitenin ilk adres dışındaki adreslerini (en çok
// 3) "diger-ip" ile, düz ve 2. bayttan bölünmüş olarak sırayla verir.
// DNS sırası sorgudan sorguya değiştiği için hangi adresin açık olduğu
// sabit değildir: canlı yol bu yöntemle de adresleri yarıştırır.
func (b *Beyin) digerAdresler(ag string, t teshis.Tur, ipler []netip.Addr, denenen map[string]bool) []adayDenemesi {
	if (t != teshis.IPEngeli && t != teshis.Bilinmiyor) || len(ipler) < 2 {
		return nil
	}
	diger := yontem.Dogrudan()
	diger.Hedef = "diger-ip"
	bol := diger
	bol.Bolme = []int{2}
	var out []adayDenemesi
	for _, y := range []yontem.Yontem{diger, bol} {
		k := y.Kimlik()
		if denenen[k] {
			continue
		}
		denenen[k] = true
		for _, ip := range ipler[1:min(len(ipler), 4)] {
			if !b.D.Kusur(ag, ip, k) {
				out = append(out, adayDenemesi{y: y, ip: ip})
			}
		}
	}
	return out
}

func tunel() yontem.Yontem {
	y := yontem.Dogrudan()
	y.Tasima = "tunel"
	return y
}

func tunelsiz(l []yontem.Yontem) []yontem.Yontem {
	return slices.DeleteFunc(slices.Clone(l), func(y yontem.Yontem) bool { return y.Tasima == "tunel" })
}

// kayitTuru kaydın türünü verir: TCP hiç kurulamayan (bilinmiyor) ya da
// doğru adresi de kapalı çıkan (dns) site başka adres ya da tünelle açıldıysa
// engel IP'dedir.
func kayitTuru(t teshis.Tur, y yontem.Yontem) string {
	if (t == teshis.Bilinmiyor || t == teshis.DNSEngeli) && (y.Tasima == "tunel" || y.Hedef == "diger-ip" || y.Hedef == "kardes") {
		return string(teshis.IPEngeli)
	}
	return string(t)
}

// hatYontemleri bu türün hat bilgisindeki yöntemleri puan sırasıyla verir.
func (b *Beyin) hatYontemleri(ag, tur string) []yontem.Yontem {
	an := b.simdi()
	type p struct {
		y yontem.Yontem
		k string
		p float64
	}
	var liste []p
	for k, s := range b.D.Hat(ag, tur) {
		if y, err := yontem.Coz(k); err == nil && s != nil {
			liste = append(liste, p{y, y.Kimlik(), puan.Canli(*s, y, an)})
		}
	}
	slices.SortFunc(liste, func(a, c p) int {
		switch {
		case a.p > c.p:
			return -1
		case a.p < c.p:
			return 1
		}
		return strings.Compare(a.k, c.k)
	})
	out := make([]yontem.Yontem, len(liste))
	for i, x := range liste {
		out[i] = x.y
	}
	return out
}

// hedefSec yöntemin deneneceği adresi seçer; denenemiyorsa false (ikinci adres
// yok, kardeş yok, tünel yok ya da yöntem o önekte kusurlu).
func (b *Beyin) hedefSec(ctx context.Context, ag, ad string, ipler []netip.Addr, y yontem.Yontem) (netip.Addr, bool) {
	if y.Tasima == "tunel" && b.T.Tunel == nil {
		return netip.Addr{}, false
	}
	if y.Hedef == "diger-ip" && len(ipler) < 2 {
		return netip.Addr{}, false
	}
	ip, err := b.hedef(ctx, ag, ad, ipler, y)
	if err != nil || b.D.Kusur(ag, ip, y.Kimlik()) {
		return netip.Addr{}, false
	}
	return ip, true
}

// cevapVerdi doğrudan denemenin engelsiz olduğunu gösterir.
func cevapVerdi(d teshis.Deneme) bool {
	return d.Durum == teshis.DurumAcik || d.Durum == teshis.DurumBozuk || d.Durum == teshis.DurumAlarm
}

// dogrudanAciliyor doğrudan yolu iki kez (aynı anda) dener; biri bile
// cevap alırsa true: engel 2/2 görülmedi.
func (b *Beyin) dogrudanAciliyor(ctx context.Context, ad string, ip netip.Addr) bool {
	sonuc := make(chan teshis.Deneme, 2)
	for range 2 {
		go func() { sonuc <- b.T.Dene(ctx, ad, ip, yontem.Dogrudan()) }()
	}
	acik := false
	for range 2 {
		acik = cevapVerdi(<-sonuc) || acik
	}
	return acik
}

// ikiKez yöntemi art arda iki kez dener. Başarı: iki kez acik, ya da iki kez
// aynı (boş olmayan) sertifikayla bozuk-sertifika. Kardeş adreste yalnız acik
// sayılır: orada tutmayan sertifika başka sitenindir. İlk deneme başarısızsa
// ikincisi yapılmaz.
func (b *Beyin) ikiKez(ctx context.Context, ad string, ip netip.Addr, y yontem.Yontem) (ok, rst, iptal bool, sure time.Duration) {
	var sifir [32]byte
	gecer := func(d teshis.Deneme) bool {
		if y.Hedef == "kardes" {
			return d.Durum == teshis.DurumAcik
		}
		return d.Durum == teshis.DurumAcik || (d.Durum == teshis.DurumBozuk && d.Sertifika != sifir)
	}
	d1 := b.T.Dene(ctx, ad, ip, y)
	if d1.Durum == teshis.DurumIptal {
		return false, false, true, 0
	}
	if !gecer(d1) {
		return false, d1.Durum == teshis.DurumRST, false, 0
	}
	d2 := b.T.Dene(ctx, ad, ip, y)
	switch {
	case d2.Durum == teshis.DurumIptal:
		return false, false, true, 0
	case d1.Durum == teshis.DurumAcik && d2.Durum == teshis.DurumAcik,
		d1.Durum == teshis.DurumBozuk && d2.Durum == teshis.DurumBozuk && d1.Sertifika == d2.Sertifika:
		return true, false, false, (d1.Sure + d2.Sure) / 2
	}
	return false, d2.Durum == teshis.DurumRST, false, 0
}

// adaylariDene adayları paralel dener (aynı adrese en çok 3: Dene'nin sınırı)
// ve 2/2 geçen en küçük sıradakini verir; yoksa -1. sonunaKadar değilse,
// geçen bir adaydan sonraki adaylar iptal edilir.
func (b *Beyin) adaylariDene(ctx context.Context, ad string, adaylar []adayDenemesi, sonunaKadar bool) int {
	n := len(adaylar)
	iptaller := make([]context.CancelFunc, n)
	biten := make(chan int, n)
	for i := range adaylar {
		actx, iptal := context.WithCancel(ctx)
		iptaller[i] = iptal
		go func() {
			a := &adaylar[i]
			a.ok, a.rst, a.iptal, a.sure = b.ikiKez(actx, ad, a.ip, a.y)
			biten <- i
		}()
	}
	enIyi := -1
	for range n {
		i := <-biten
		if adaylar[i].ok && (enIyi < 0 || i < enIyi) {
			enIyi = i
			if !sonunaKadar {
				for j := i + 1; j < n; j++ {
					iptaller[j]()
				}
			}
		}
	}
	for _, iptal := range iptaller {
		iptal()
	}
	return enIyi
}

// isle denemelerin sonuçlarını hafızaya işler: hat sayaçları, 2/2 geçenlerin
// site doğrulaması, RST alanların sunucu kusuru. Aynı yöntem birkaç adreste
// denendiyse hat bilgisine bir kez işlenir (biri geçtiyse başarılı).
func (b *Beyin) isle(ag, tur, ad string, liste []adayDenemesi, kusurSay bool) {
	an := b.simdi()
	type ozet struct {
		ok   bool
		sure time.Duration
	}
	ozetler := map[string]*ozet{}
	var sira []string
	for _, a := range liste {
		if a.iptal {
			continue
		}
		k := a.y.Kimlik()
		o, vardi := ozetler[k]
		if !vardi {
			o = &ozet{}
			ozetler[k] = o
			sira = append(sira, k)
		}
		if a.ok && !o.ok {
			o.ok, o.sure = true, a.sure
		}
		if a.rst && kusurSay && a.y.Tasima != "tunel" {
			_ = b.D.KusurYaz(ag, a.ip, k)
		}
	}
	for _, k := range sira {
		o := ozetler[k]
		_ = b.D.HatEkle(ag, tur, k, o.ok, o.sure, an)
		if o.ok {
			b.D.Dogrula(ag, k, ad)
		}
	}
}

func (b *Beyin) siteYaz(ag, ad string, y yontem.Yontem, tur string) (*hafiza.Site, error) {
	s := hafiza.Site{Ad: ad, Yontem: y.Kimlik(), Tur: tur, Dogrulandi: b.simdi()}
	if err := b.D.SiteYaz(ag, s); err != nil {
		return nil, err
	}
	if s.Yontem == "dogrudan" {
		b.temizEkle(ag, ad) // yalnız DNS'i engelli (bkz. DNSEngelli)
	} else {
		b.temizSil(ag, ad)
	}
	return &s, nil
}

// YenidenSina bu ağda 24 saati dolmuş, kilitsiz kayıtları yeniden sınar:
// engel kalkmışsa kayıt silinir; kayıtlı yöntem hâlâ 2/2 açıyorsa kayıt
// tazelenir; açmıyorsa yeniden öğrenilir. Teşhis yapılamazsa (internet yok)
// ya da site kapalıysa kayda dokunulmaz.
func (b *Beyin) YenidenSina(ctx context.Context) {
	if b.D == nil || b.T == nil {
		return
	}
	ag := b.ag()
	for _, s := range b.D.Siteler(ag) {
		if ctx.Err() != nil {
			return
		}
		if s.Tur == string(teshis.Yavaslatma) {
			continue // el sıkışma yavaşlatmayı göstermez; yalnız kullanıcı isteyince ölçülür (YavasMi)
		}
		if s.Kilitli || b.simdi().Sub(s.Dogrulandi) < yenidenSinaAraligi {
			continue
		}
		son := b.T.Bak(ctx, s.Ad)
		if ctx.Err() != nil {
			return
		}
		switch son.Tur {
		case teshis.Acik:
			b.sinandi(son, nil, b.D.SiteSil(ag, s.Ad)) // engel kalktı: doğrudan yola dönülür
			continue
		case teshis.SiteKapali, teshis.Bilinmiyor:
			b.sinandi(son, nil, nil)
			continue
		}
		if y, err := yontem.Coz(s.Yontem); err == nil && len(son.IPler) > 0 {
			if ip, ok := b.hedefSec(ctx, ag, s.Ad, son.IPler, y); ok {
				if ok, _, _, _ := b.ikiKez(ctx, s.Ad, ip, y); ok {
					s.Dogrulandi = b.simdi()
					_ = b.D.SiteYaz(ag, s)
					b.D.Dogrula(ag, s.Yontem, s.Ad)
					b.sinandi(son, &s, nil)
					continue
				}
			}
		}
		site, err := b.ogren(ctx, s.Ad, son) // kayıtlı yöntem tutmuyor
		b.sinandi(son, site, err)
	}
}
