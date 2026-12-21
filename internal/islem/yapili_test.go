package islem

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/iletisim"
	"aralik/internal/teshis"
)

func TestListeYapili(t *testing.T) {
	_, b := kur(t)
	for _, k := range []struct {
		ag string
		s  hafiza.Site
	}{
		{"ev", hafiza.Site{Ad: "iki.test", Yontem: "bol:2", Tur: "sni-sessiz"}},
		{"is", hafiza.Site{Ad: "iki.test", Yontem: "ip:1", Tur: "ip"}},
		{"is", hafiza.Site{Ad: "baska.test", Yontem: "bol:1", Tur: "sni-rst"}},
	} {
		if err := b.D.SiteYaz(k.ag, k.s); err != nil {
			t.Fatal(err)
		}
	}
	c, s := yap(t, b, "liste", "", "")
	if !c.Tamam || len(c.Siteler) != 2 {
		t.Fatalf("%+v", c)
	}
	if x := c.Siteler[0]; x.Ad != "baska.test" || x.BuAgda || x.Tur != "sni-rst" {
		t.Fatalf("başka ağdaki: %+v", x)
	}
	if x := c.Siteler[1]; x.Ad != "iki.test" || !x.BuAgda || x.Yontem != "bol:2" {
		t.Fatalf("iki ağdaki bu ağın kaydını vermeli: %+v", x)
	}
	// Komut satırının çıktısı değişmez: yalnız bu ağ.
	if want := "1 site"; !slices.Contains(c.Satirlar, want) || len(s) == 0 {
		t.Fatalf("satırlar değişti: %q", c.Satirlar)
	}
}

func TestTaniSonuclari(t *testing.T) {
	acik := AcSonuc{Acik: true, Yontem: "bol:2", SureMs: 310}
	kapali := AcSonuc{Hata: "zaman aşımı"}
	for _, d := range []struct {
		ad    string
		tur   teshis.Tur
		yavas string
		hata  error
		a     AcSonuc
		want  iletisim.TaniSonuc
	}{
		{"engelliydi, açıldı", teshis.SNISessiz, "", nil, acik, iletisim.TaniSonuc{Sonuc: "acildi", Tur: "sni-sessiz", Yontem: "bol:2", SureMs: 310}},
		{"engel yok", teshis.Acik, "", nil, AcSonuc{Acik: true, Yontem: "dogrudan", SureMs: 90}, iletisim.TaniSonuc{Sonuc: "engelsiz", Tur: "acik", SureMs: 90}},
		{"kısılıyordu, açıldı", teshis.Acik, "bol:1", nil, acik, iletisim.TaniSonuc{Sonuc: "acildi", Tur: "yavaslatma", Yontem: "bol:1", SureMs: 310}},
		{"engelli, açılamadı", teshis.IPEngeli, "", nil, kapali, iletisim.TaniSonuc{Sonuc: "acilamadi", Tur: "ip"}},
		{"site kapalı", teshis.SiteKapali, "", nil, kapali, iletisim.TaniSonuc{Sonuc: "kapali", Tur: "site-kapali"}},
		{"anlaşılamadı", teshis.Bilinmiyor, "", nil, kapali, iletisim.TaniSonuc{Sonuc: "bilinmiyor", Tur: "bilinmiyor"}},
		{"ağ değişti", teshis.SNISessiz, "", errors.New("teşhis sürerken ağ değişti"), kapali, iletisim.TaniSonuc{Sonuc: "bilinmiyor", Tur: "sni-sessiz"}},
	} {
		t.Run(d.ad, func(t *testing.T) {
			d.want.Ad = "x.test"
			if got := taniSonucu("x.test", d.tur, d.yavas, d.hata, d.a); got != d.want {
				t.Fatalf("\n got %+v\nwant %+v", got, d.want)
			}
		})
	}
}

func TestTaniYapili(t *testing.T) {
	_, b := kur(t)
	if c, _ := yap(t, b, "tani", "yasak.test", ""); c.Tani == nil || c.Tani.Sonuc != "acildi" || c.Tani.Tur != "sni-sessiz" || c.Tani.Yontem == "" {
		t.Fatalf("%+v", c.Tani)
	}
	if c, _ := yap(t, b, "tani", "temiz.test", ""); c.Tani == nil || c.Tani.Sonuc != "engelsiz" {
		t.Fatalf("%+v", c.Tani)
	}
	ctx, iptal := context.WithCancel(context.Background())
	iptal()
	if c := Yap(ctx, b, iletisim.Istek{Is: "tani", Ad: "yasak.test"}); c.Tani == nil || c.Tani.Sonuc != "bilinmiyor" {
		t.Fatalf("iptal: %+v", c.Tani)
	}
}

func TestHaricYapili(t *testing.T) {
	_, b := kur(t)
	for _, ad := range []string{"okul.example", "banka.com.tr"} {
		if c, _ := yap(t, b, "haric", ad, ""); !c.Tamam {
			t.Fatal(c.Hata)
		}
	}
	if c, _ := yap(t, b, "haric", "", ""); !slices.Equal(c.Haricler, []string{"banka.com.tr", "okul.example"}) {
		t.Fatalf("%+v", c)
	}
}

func TestIPTV(t *testing.T) {
	_, b := kur(t)
	if err := b.D.YayinYaz(b.Ag(), "yayin.test", time.Now()); err != nil {
		t.Fatal(err)
	}
	c, m := yap(t, b, "iptv", "", "")
	if !c.Tamam || c.Metin != "acik" || len(c.Yayinlar) != 1 || c.Yayinlar[0] != (iletisim.YayinBilgi{Ad: "yayin.test", Engelli: true}) || !strings.Contains(m, "yayin.test") {
		t.Fatalf("%+v", c)
	}
	if c, _ := yap(t, b, "iptv", "kapali", ""); c.Metin != "kapali" || b.D.IPTV() {
		t.Fatalf("%+v", c)
	}
	// Kapalıyken "temiz" sayılan yayın sunucusu açılınca yeniden karta gelmeli.
	b.TemizEkle("yayin2.test")
	if c, _ := yap(t, b, "iptv", "acik", ""); c.Metin != "acik" || !b.D.IPTV() || b.Temiz("yayin2.test") {
		t.Fatalf("%+v, temiz %v", c, b.Temiz("yayin2.test"))
	}
	if c, _ := yap(t, b, "unut", "-hepsi", ""); !c.Tamam || len(b.D.Yayinlar()) != 0 {
		t.Fatalf("%+v, kalan %v", c, b.D.Yayinlar())
	}
}

func TestBaslangic(t *testing.T) {
	_, b := kur(t)
	if c, _ := yap(t, b, "baslangic", "", ""); c.Metin != "acik" {
		t.Fatalf("varsayılan: %+v", c)
	}
	if c, _ := yap(t, b, "baslangic", "kapali", ""); !c.Tamam || c.Metin != "kapali" || !b.D.BaslangicKapali() {
		t.Fatalf("%+v", c)
	}
	if c, _ := yap(t, b, "baslangic", "acik", ""); c.Metin != "acik" || b.D.BaslangicKapali() {
		t.Fatalf("%+v", c)
	}
}
