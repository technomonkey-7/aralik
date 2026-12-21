package beyin

import (
	"context"
	"fmt"
	"time"

	"aralik/internal/teshis"
	"aralik/internal/yontem"
)

const (
	yavasTur  = 2 // her yol bu kadar kez ölçülür
	yavasOran = 4 // doğrudan yol bölmeden bu kadar kat yavaşsa hat kısıyordur
	// kiyasAdi bölme de yavaşken "hat mı, site mi yavaş" ayrımında indirilen sitedir.
	kiyasAdi = "www.google.com"
)

// hiz bayt/saniyedir.
type hiz float64

func (h hiz) String() string { return fmt.Sprintf("%.1f Mbit/sn", float64(h)*8/1e6) }

func (b *Beyin) hizOlc(ctx context.Context, ad string, y yontem.Yontem) (hiz, error) {
	ipler, err := b.Adresler(ctx, ad)
	if err != nil {
		return 0, err
	}
	n, sure, err := b.T.Hiz(ctx, ad, ipler[0], y)
	if err != nil {
		return 0, err
	}
	return hiz(float64(n) / sure.Seconds()), nil
}

// YavasMi açılan ama ağır gelen sitede bant daraltma olup olmadığını ölçer:
// aynı sayfa doğrudan ve en iyi bölme yöntemiyle, sırayla ikişer kez indirilir.
// Doğrudan yol iki turda da bölmenin dörtte birinden yavaşsa site bölmeyle
// öğrenilir; daha önce öğrenilmiş ve artık yavaş değilse kayıt silinir.
// Sayfa indirdiği için yalnız kullanıcı isteyince çağrılır.
func (b *Beyin) YavasMi(ctx context.Context, ad string) (yavas bool, y yontem.Yontem, kanit []string, err error) {
	ad = norm(ad)
	ag := b.ag()
	ipler, err := b.Adresler(ctx, ad)
	if err != nil {
		return false, y, nil, err
	}
	y = yontem.Temel()[1]
	if l := b.Adaylar(ag, ad, ipler[0], ""); len(l) > 0 {
		y = l[0]
	}
	yavas = true
	var enIyiBolme hiz
	for range yavasTur {
		d, err := b.hizOlc(ctx, ad, yontem.Dogrudan())
		if err != nil {
			return false, y, kanit, err
		}
		h, err := b.hizOlc(ctx, ad, y)
		if err != nil {
			return false, y, kanit, err
		}
		kanit = append(kanit, fmt.Sprintf("Sayfa doğrudan %s, bölmeyle %s hızla indi", d, h))
		yavas = yavas && d*yavasOran < h
		enIyiBolme = max(enIyiBolme, h)
	}
	if yavas {
		kanit = append(kanit, "Doğrudan yol iki ölçümde de çok daha yavaş: hat bu siteyi kısıyor")
		if err := b.yavasYaz(ag, ad, y); err != nil {
			return true, y, kanit, err
		}
		return true, y, kanit, nil
	}
	if s, ok := b.D.Site(ag, ad); ok && s.Ad == ad && s.Tur == string(teshis.Yavaslatma) && !s.Kilitli {
		if err := b.D.SiteSil(ag, ad); err != nil {
			return false, y, kanit, err
		}
		kanit = append(kanit, "Yavaşlatma kalkmış; kayıt silindi")
	}
	if k, err := b.hizOlc(ctx, kiyasAdi, yontem.Dogrudan()); err == nil && enIyiBolme*yavasOran < k {
		kanit = append(kanit, fmt.Sprintf("Site bölmeyle de yavaş (%s ise %s): ya sitenin kendisi yavaş ya da bölme bu kısmayı aşmıyor", kiyasAdi, k))
	}
	return false, y, kanit, nil
}

func (b *Beyin) yavasYaz(ag, ad string, y yontem.Yontem) error {
	if s, ok := b.D.Site(ag, ad); ok && s.Kilitli {
		return nil
	}
	if _, err := b.siteYaz(ag, ad, y, string(teshis.Yavaslatma)); err != nil {
		return err
	}
	b.temizSil(ag, ad)
	return b.D.HatEkle(ag, string(teshis.Yavaslatma), y.Kimlik(), true, time.Duration(0), b.simdi())
}
