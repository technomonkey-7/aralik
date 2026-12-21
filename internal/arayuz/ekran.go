package arayuz

import (
	"cmp"
	"context"
	"slices"
	"time"

	"aralik/internal/iletisim"
	"aralik/internal/kume"
)

// Istemci motor kanalıdır (gerçeği iletisim.Sor; testte sahte).
type Istemci interface {
	Sor(ctx context.Context, i iletisim.Istek) (iletisim.Cevap, error)
}

// Kanal gerçek motor kanalıdır.
type Kanal struct{}

func (Kanal) Sor(ctx context.Context, i iletisim.Istek) (iletisim.Cevap, error) {
	return iletisim.Sor(ctx, i)
}

// Ekran ekranda ve simgede gösterilen durumdur (belge bölüm 4).
// Hal: acik, aciliyor, kapali, vpn, hata, ag-yok, servis-yok, izin-yok.
// Kod yalnız hata'da: kart, kart-yenileniyor, vpn-yoklama, zaman-asimi.
// Sayi açık ve VPN beklerken kayıtlı site (küme) sayısı, öbürlerinde 0.
type Ekran struct {
	Hal      string `json:"hal"`
	Kod      string `json:"kod,omitempty"`
	VPN      string `json:"vpn,omitempty"`
	Sayi     int    `json:"sayi"`
	GizliDNS bool   `json:"gizliDns"`
	IPTV     bool   `json:"iptv"` // engelli yayınları aç
	// Tanınan ve engelli yayın sunucusu sayısı: değişince ekran listeyi yeniden alır.
	Yayin        int    `json:"yayin"`
	YayinEngelli int    `json:"yayinEngelli"`
	Surum        string `json:"surum,omitempty"`
}

// Site kullanıcının gördüğü sitedir: aynı siteye düşen adlar bir aradadır.
type Site struct {
	Ad          string    `json:"ad"`
	Alan        string    `json:"alan"`
	Renk        string    `json:"renk"`
	Tur         string    `json:"tur,omitempty"`
	Yontem      string    `json:"yontem,omitempty"`
	Adlar       []string  `json:"adlar"`
	Dogrulandi  time.Time `json:"dogrulandi,omitzero"`
	SonKullanim time.Time `json:"sonKullanim,omitzero"`
	BuAgda      bool      `json:"buAgda"`
}

// siteler motorun ham listesini kümelere çevirir ve son kullanıma, yoksa son
// doğrulamaya göre sıralar. Tür ve yöntem, bu ağda öğrenilmiş en yeni kayıttan.
func siteler(ham []iletisim.SiteBilgi) []Site {
	bilgi := map[string]iletisim.SiteBilgi{}
	var adlar []string
	for _, s := range ham {
		bilgi[s.Ad] = s
		adlar = append(adlar, s.Ad)
	}
	var out []Site
	for _, k := range kume.Topla(adlar) {
		s := Site{Ad: k.Ad, Alan: k.Alan, Renk: kume.Renk(k.Alan), Adlar: k.Adlar}
		var temsil iletisim.SiteBilgi
		for i, ad := range k.Adlar {
			b := bilgi[ad]
			if b.Dogrulandi.After(s.Dogrulandi) {
				s.Dogrulandi = b.Dogrulandi
			}
			if b.SonKullanim.After(s.SonKullanim) {
				s.SonKullanim = b.SonKullanim
			}
			s.BuAgda = s.BuAgda || b.BuAgda
			if i == 0 || b.BuAgda && !temsil.BuAgda || b.BuAgda == temsil.BuAgda && b.Dogrulandi.After(temsil.Dogrulandi) {
				temsil = b
			}
		}
		s.Tur, s.Yontem = temsil.Tur, temsil.Yontem
		out = append(out, s)
	}
	slices.SortStableFunc(out, func(a, b Site) int {
		return cmp.Or(b.SonKullanim.Compare(a.SonKullanim), b.Dogrulandi.Compare(a.Dogrulandi))
	})
	return out
}

// YayinSunucu tanınan bir IPTV sunucusudur.
type YayinSunucu struct {
	Ad      string `json:"ad"`
	Renk    string `json:"renk"`
	Engelli bool   `json:"engelli"`
}

// Yayinlar motorun sunucu listesini ekrana çevirir.
func Yayinlar(l []iletisim.YayinBilgi) []YayinSunucu {
	var out []YayinSunucu
	for _, y := range l {
		out = append(out, YayinSunucu{Ad: y.Ad, Renk: kume.Renk(y.Ad), Engelli: y.Engelli})
	}
	return out
}

// Haric hariç tutulan bir sitedir; adları birlikte çıkarılır.
type Haric struct {
	Ad    string   `json:"ad"`
	Alan  string   `json:"alan"`
	Adlar []string `json:"adlar"`
}

// HaricKumele hariç tutulan adları siteye toplar (Discord'un beş adı bir satır).
func HaricKumele(adlar []string) []Haric {
	var out []Haric
	for _, k := range kume.Topla(adlar) {
		out = append(out, Haric{Ad: k.Ad, Alan: k.Alan, Adlar: k.Adlar})
	}
	return out
}
