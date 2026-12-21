// Package islem kullanıcının istediği işlemleri (teşhis, ekleme, listeleme,
// kurallar) yapar. Motor servisi de, servis yokken komut satırı da bunu kullanır.
package islem

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"aralik/internal/anlat"
	"aralik/internal/beyin"
	"aralik/internal/iletisim"
	"aralik/internal/teshis"
)

// Yap isteği beyin ve hafıza üzerinde uygular. Kartla ilgili işlemler (durum,
// duraklat, surdur) servisindir; burada reddedilir.
func Yap(ctx context.Context, b *beyin.Beyin, i iletisim.Istek) iletisim.Cevap {
	var satirlar []string
	yaz := func(bicim string, a ...any) { satirlar = append(satirlar, fmt.Sprintf(bicim, a...)) }
	var err error
	c := iletisim.Cevap{}
	switch i.Is {
	case "tani":
		c.Tani, err = tani(ctx, b, i.Ad, yaz)
	case "ekle":
		err = ekle(ctx, b, i.Ad, i.Ornek, yaz)
	case "liste":
		c.Siteler = liste(b, yaz)
	case "unut":
		err = unut(b, i.Ad, yaz)
	case "haric":
		c.Haricler, err = haric(b, i.Ad, yaz)
	case "haric-sil":
		err = haricSil(b, i.Ad, yaz)
	case "gizlilik":
		err = gizlilik(b, i.Ad, yaz)
	case "baslangic":
		c.Metin, err = baslangic(b, i.Ad, yaz)
	case "iptv":
		c.Metin, c.Yayinlar, err = iptv(b, i.Ad, yaz)
	default:
		err = errors.New("bu işlem için servis çalışmalı")
	}
	c.Tamam, c.Satirlar = err == nil, satirlar
	if err != nil {
		c.Hata = err.Error()
	}
	return c
}

type yazici func(bicim string, a ...any)

func agi(b *beyin.Beyin) string {
	if b.Ag == nil {
		return ""
	}
	return b.Ag()
}

func tani(ctx context.Context, b *beyin.Beyin, ad string, yaz yazici) (*iletisim.TaniSonuc, error) {
	s, site, err := b.Ogren(ctx, ad)
	ogrenHata, yavasYontem := err, ""
	yaz("%s: %s", ad, anlat.Tur(s.Tur))
	for _, k := range s.Kanit {
		yaz("  - %s", k)
	}
	if err != nil {
		yaz("  öğrenilemedi: %v", err)
	}
	if site != nil {
		yaz("  öğrenildi: %s", anlat.Yontem(site.Yontem))
	}
	if s.Tur == teshis.Acik {
		yavas, y, kanit, err := b.YavasMi(ctx, ad)
		for _, k := range kanit {
			yaz("  - %s", k)
		}
		switch {
		case err != nil:
			yaz("  - %v", err)
		case yavas:
			yavasYontem = y.Kimlik()
			yaz("  öğrenildi: %s", anlat.Yontem(y.Kimlik()))
		}
	}
	a := AcDene(ctx, b, ad)
	ts := taniSonucu(ad, s.Tur, yavasYontem, ogrenHata, a)
	if !a.Acik {
		return &ts, fmt.Errorf("AÇILMIYOR: %s", a.Hata)
	}
	yaz("AÇILIYOR (%d ms, %s)", a.SureMs, anlat.Yontem(a.Yontem))
	return &ts, nil
}

// taniSonucu teşhisi ve açma denemesini arayüzün okuyacağı sonuca çevirir.
func taniSonucu(ad string, tur teshis.Tur, yavasYontem string, ogrenHata error, a AcSonuc) iletisim.TaniSonuc {
	t := iletisim.TaniSonuc{Ad: ad, Tur: string(tur)}
	if a.Acik {
		t.SureMs = a.SureMs
	}
	switch {
	case tur == teshis.SiteKapali:
		t.Sonuc = "kapali"
	case tur == teshis.Bilinmiyor, ogrenHata != nil && !a.Acik:
		t.Sonuc = "bilinmiyor"
	case tur == teshis.Acik && yavasYontem != "":
		t.Tur = string(teshis.Yavaslatma)
		if t.Sonuc = "acilamadi"; a.Acik {
			t.Sonuc, t.Yontem = "acildi", yavasYontem
		}
	case tur == teshis.Acik:
		if t.Sonuc = "bilinmiyor"; a.Acik {
			t.Sonuc = "engelsiz"
		}
	case a.Acik:
		t.Sonuc, t.Yontem = "acildi", a.Yontem
	default:
		t.Sonuc = "acilamadi"
	}
	return t
}

func ekle(ctx context.Context, b *beyin.Beyin, ad, ornek string, yaz yazici) error {
	if ornek == "" {
		ornek = ad
	}
	s, site, err := b.Ogren(ctx, ornek)
	if err != nil {
		return fmt.Errorf("%s eklenmedi: %s (%w)", ad, anlat.Tur(s.Tur), err)
	}
	if site == nil {
		return fmt.Errorf("%s eklenmedi: %s", ad, anlat.Tur(s.Tur))
	}
	kayit := *site
	kayit.Ad = ad
	if err := b.D.SiteYaz(agi(b), kayit); err != nil {
		return err
	}
	yaz("%s eklendi: %s, %s", ad, anlat.Tur(teshis.Tur(kayit.Tur)), anlat.Yontem(kayit.Yontem))
	return nil
}

func liste(b *beyin.Beyin, yaz yazici) []iletisim.SiteBilgi {
	s := b.D.Siteler(agi(b))
	for _, k := range s {
		yaz("%-40s %-32s %s", k.Ad, anlat.Yontem(k.Yontem), k.Dogrulandi.Local().Format("02.01.2006 15:04"))
	}
	yaz("%d site", len(s))
	var out []iletisim.SiteBilgi
	for _, k := range b.D.SitelerHepsi(agi(b)) {
		out = append(out, iletisim.SiteBilgi{Ad: k.Ad, Tur: k.Tur, Yontem: k.Yontem, Dogrulandi: k.Dogrulandi, BuAgda: k.BuAgda})
	}
	return out
}

func unut(b *beyin.Beyin, ad string, yaz yazici) error {
	adlar := []string{ad}
	if ad == "-hepsi" {
		adlar = b.D.TumAdlar()
	}
	silinen := 0
	for _, a := range adlar {
		n, err := b.D.Unut(a)
		if err != nil {
			return err
		}
		silinen += n
	}
	if ad == "-hepsi" {
		silinen += len(b.D.Yayinlar())
		if err := b.D.YayinlariSil(); err != nil {
			return err
		}
	}
	yaz("%d kayıt silindi", silinen)
	return nil
}

func haric(b *beyin.Beyin, ad string, yaz yazici) ([]string, error) {
	if ad == "" {
		l := b.D.Haricler()
		for _, a := range l {
			yaz("%s", a)
		}
		yaz("%d ad hariç tutuluyor; bunlara hiç dokunulmaz", len(l))
		return l, nil
	}
	if err := b.D.HaricEkle(ad); err != nil {
		return nil, err
	}
	yaz("%s ve alt adlarına dokunulmayacak", ad)
	return nil, nil
}

func haricSil(b *beyin.Beyin, ad string, yaz yazici) error {
	if !slices.Contains(b.D.Haricler(), ad) {
		return fmt.Errorf("%s hariç listesinde yok", ad)
	}
	if err := b.D.HaricSil(ad); err != nil {
		return err
	}
	yaz("%s artık hariç değil", ad)
	return nil
}

func gizlilik(b *beyin.Beyin, sec string, yaz yazici) error {
	if sec != "" {
		if err := b.D.GizliDNSYaz(sec == "sifreli"); err != nil {
			return err
		}
	}
	if b.D.GizliDNS() {
		yaz("DNS: şifreli (Cloudflare; geç kalırsa Quad9, yeni sitelerde son olarak Google)")
		yaz("İnternet sağlayıcın cevapları değiştiremez. Bağlandığın sunucunun IP'sini ve sitelerin")
		yaz("çoğunda adını (SNI) yine görür; yeni site bir kez ağın DNS'ine de sorulur: engelin türü")
		yaz("böyle anlaşılır. DNS sorularını soruyu cevaplayan şirket görür.")
	} else {
		yaz("DNS: ağın kendi DNS'i (modem)")
		yaz("İnternet sağlayıcın sorduğun bütün adları görür ve cevabı değiştirebilir.")
		yaz("Engelli ve yeni siteler yine şifreli DNS ile çözülür.")
	}
	yaz("Değiştirmek için: aralik gizlilik dns sifreli | ag")
	return nil
}

// baslangic "Bilgisayarla birlikte başlat" ayarını okur ya da yazar; Metin
// "acik" ya da "kapali"dır.
func baslangic(b *beyin.Beyin, sec string, yaz yazici) (string, error) {
	if sec != "" {
		if err := b.D.BaslangicYaz(sec == "kapali"); err != nil {
			return "", err
		}
	}
	if b.D.BaslangicKapali() {
		yaz("bilgisayar açılınca Aralık duraklatılmış bekler")
		return "kapali", nil
	}
	yaz("bilgisayar açılınca Aralık kendiliğinden açılır")
	return "acik", nil
}

// iptv "Engelli yayınları aç" ayarını okur ya da yazar; Metin "acik" ya da
// "kapali"dır. Yayınlar bu ağda engelli olduğu öğrenilen sunuculardır; servis
// kendi gördüklerini de ekler.
func iptv(b *beyin.Beyin, sec string, yaz yazici) (string, []iletisim.YayinBilgi, error) {
	if sec != "" {
		if err := b.D.IPTVYaz(sec == "acik"); err != nil {
			return "", nil, err
		}
	}
	if !b.D.IPTV() {
		yaz("engelli IPTV yayınlarına dokunulmaz")
		return "kapali", nil, nil
	}
	if sec == "acik" {
		b.TemizBosalt() // kapalıyken engelsiz sayılan yayın sunucuları yeniden görülsün
	}
	yaz("engelli IPTV yayınları açılır")
	var l []iletisim.YayinBilgi
	for _, ad := range b.D.Yayinlar() {
		if b.D.YayinEngelli(agi(b), ad) && !b.D.Haric(ad) {
			l = append(l, iletisim.YayinBilgi{Ad: ad, Engelli: true})
			yaz("  %s: engelliydi, açılıyor", ad)
		}
	}
	return "acik", l, nil
}
