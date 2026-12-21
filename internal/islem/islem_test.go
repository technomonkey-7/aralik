package islem

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aralik/internal/beyin"
	"aralik/internal/hafiza"
	"aralik/internal/iletisim"
	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
)

func kur(t *testing.T) (*sansurcu.Sansurcu, *beyin.Beyin) {
	t.Helper()
	s := sansurcu.Yeni(t, sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: sansurcu.Superonline()})
	d, err := hafiza.Ac(filepath.Join(t.TempDir(), "hafiza.json"))
	if err != nil {
		t.Fatal(err)
	}
	b := &beyin.Beyin{
		T:     &teshis.Teshisci{Cevir: s.Cevir, Sifreli: s, Duz: s.DuzCozucu(), Kok: s.Kok(), ZararsizAd: "zararsiz.test", Sure: 300 * time.Millisecond},
		D:     d,
		Ag:    func() string { return "ev" },
		Bekle: 50 * time.Millisecond,
	}
	t.Cleanup(func() { b.Durdur(); _ = d.Kapat() })
	return s, b
}

func yap(t *testing.T, b *beyin.Beyin, is, ad, ornek string) (iletisim.Cevap, string) {
	t.Helper()
	c := Yap(context.Background(), b, iletisim.Istek{Is: is, Ad: ad, Ornek: ornek})
	return c, strings.Join(c.Satirlar, "\n")
}

func TestEkleListeUnut(t *testing.T) {
	_, b := kur(t)
	if c, s := yap(t, b, "ekle", "yasak.test", "www.yasak.test"); !c.Tamam || !strings.Contains(s, "yasak.test eklendi") {
		t.Fatalf("%+v", c)
	}
	if _, ok := b.D.Site("ev", "cdn.yasak.test"); !ok {
		t.Fatal("alt adlar kapsanmıyor")
	}
	if c, s := yap(t, b, "liste", "", ""); !c.Tamam || !strings.Contains(s, "yasak.test") || !strings.Contains(s, "2 site") {
		t.Fatalf("%+v", c)
	}
	if c, _ := yap(t, b, "ekle", "temiz.test", ""); c.Tamam {
		t.Fatalf("engelsiz site eklendi: %+v", c)
	}
	if c, s := yap(t, b, "unut", "-hepsi", ""); !c.Tamam || !strings.Contains(s, "2 kayıt silindi") {
		t.Fatalf("%+v", c)
	}
}

func TestTani(t *testing.T) {
	_, b := kur(t)
	if c, s := yap(t, b, "tani", "yasak.test", ""); !c.Tamam || !strings.Contains(s, "SNI engeli") || !strings.Contains(s, "öğrenildi") {
		t.Fatalf("%+v", c)
	}
	if c, s := yap(t, b, "tani", "temiz.test", ""); !c.Tamam || !strings.Contains(s, "engel yok") {
		t.Fatalf("%+v", c)
	}
}

func TestTaniYavaslatma(t *testing.T) {
	s, b := kur(t)
	s.KuralDegis(sansurcu.Kural{Yasak: []string{"agir.test"}, Tepki: "kis", Yakala: sansurcu.Superonline()})
	s.Sayfa("agir.test", 400<<10)
	b.T.HizSuresi = 400 * time.Millisecond
	c, m := yap(t, b, "tani", "agir.test", "")
	if !c.Tamam || !strings.Contains(m, "hat bu siteyi kısıyor") || !strings.Contains(m, "öğrenildi") {
		t.Fatalf("%+v", c)
	}
	if k, ok := b.D.Site("ev", "agir.test"); !ok || k.Tur != string(teshis.Yavaslatma) {
		t.Fatalf("%+v", k)
	}
	// Hız ölçülemeyen kısa sayfa tanıyı başarısız yapmaz.
	if c, m := yap(t, b, "tani", "temiz.test", ""); !c.Tamam || !strings.Contains(m, "ölçülemedi") {
		t.Fatalf("%+v", c)
	}
}

func TestHaric(t *testing.T) {
	_, b := kur(t)
	if c, _ := yap(t, b, "haric", "okul.example", ""); !c.Tamam || !b.D.Haric("www.okul.example") {
		t.Fatalf("%+v", c)
	}
	if _, s := yap(t, b, "haric", "", ""); !strings.Contains(s, "okul.example") {
		t.Fatal(s)
	}
	if c, _ := yap(t, b, "haric-sil", "okul.example", ""); !c.Tamam || b.D.Haric("okul.example") {
		t.Fatalf("%+v", c)
	}
	if c, _ := yap(t, b, "haric-sil", "okul.example", ""); c.Tamam {
		t.Fatal("olmayan ad silindi dendi")
	}
}

func TestGizlilik(t *testing.T) {
	_, b := kur(t)
	_, s := yap(t, b, "gizlilik", "", "")
	if !strings.Contains(s, "şifreli") || !strings.Contains(s, "sağlayıcın") {
		t.Fatalf("durum ve sağlayıcının ne gördüğü yazılmalı: %s", s)
	}
	for _, kim := range []string{"Cloudflare", "Quad9", "Google"} { // adları görebilen üç şirket
		if !strings.Contains(s, kim) {
			t.Errorf("%s yazılmamış: %s", kim, s)
		}
	}
	if c, _ := yap(t, b, "gizlilik", "ag", ""); !c.Tamam || b.D.GizliDNS() {
		t.Fatalf("%+v", c)
	}
	if c, _ := yap(t, b, "gizlilik", "sifreli", ""); !c.Tamam || !b.D.GizliDNS() {
		t.Fatalf("%+v", c)
	}
}

func TestAcDeneEngelSertifikasi(t *testing.T) {
	s, b := kur(t)
	s.KuralDegis(sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sahte-sertifika"})
	if a := AcDene(context.Background(), b, "yasak.test"); a.Acik {
		t.Fatalf("engel sertifikası açık sayıldı: %+v", a)
	}
}

func TestTaraSistemBeyinsiz(t *testing.T) {
	// Sıradan program gibi bağlanır: beyin ve şifreli DNS hiç kullanılmaz.
	s, _ := kur(t)
	var ad string
	k := Sistem{Coz: func(_ context.Context, a string) (string, error) { ad = a; return s.Adresler(a)[0].String(), nil }, Cevir: s.Cevir, Kok: s.Kok(), Sure: 500 * time.Millisecond}
	if a := k.Dene(context.Background(), "temiz.test"); !a.Acik || ad != "temiz.test" || a.IP == "" {
		t.Fatalf("%+v", a)
	}
	if a := k.Dene(context.Background(), "yasak.test"); a.Acik {
		t.Fatalf("engelli site yardımsız açıldı: %+v", a)
	}
}
