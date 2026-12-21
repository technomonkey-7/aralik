package beyin

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
)

// hizKur "yavas.test"i bölünmeyen bağlantıda kısan bir hatla beyni kurar.
func hizKur(t *testing.T, yakala func([][]byte) bool) (*sansurcu.Sansurcu, *Beyin) {
	t.Helper()
	s := sansurcu.Yeni(t, sansurcu.Kural{Yasak: []string{"yavas.test"}, Tepki: "kis", Yakala: yakala})
	s.Sayfa("yavas.test", 400<<10)
	s.Sayfa("www.google.com", 400<<10)
	d, err := hafiza.Ac(filepath.Join(t.TempDir(), "hafiza.json"))
	if err != nil {
		t.Fatal(err)
	}
	b := &Beyin{
		T:  &teshis.Teshisci{Cevir: s.Cevir, Sifreli: s, Kok: s.Kok(), ZararsizAd: "zararsiz.test", Sure: time.Second, HizSuresi: 400 * time.Millisecond},
		D:  d,
		Ag: func() string { return "ev" },
	}
	t.Cleanup(func() { b.Durdur(); _ = d.Kapat() })
	return s, b
}

func TestYavaslatmaBulunur(t *testing.T) {
	_, b := hizKur(t, sansurcu.Superonline())
	yavas, y, kanit, err := b.YavasMi(context.Background(), "yavas.test")
	if err != nil || !yavas || y.Kimlik() == "dogrudan" || len(kanit) == 0 {
		t.Fatalf("yavas=%v yöntem=%s kanıt=%v hata=%v", yavas, y.Kimlik(), kanit, err)
	}
	s, ok := b.D.Site("ev", "yavas.test")
	if !ok || s.Tur != string(teshis.Yavaslatma) || s.Yontem != y.Kimlik() {
		t.Fatalf("öğrenilmedi: %+v", s)
	}
}

func TestYavaslatmaKalkinca(t *testing.T) {
	s, b := hizKur(t, sansurcu.Superonline())
	if yavas, _, _, err := b.YavasMi(context.Background(), "yavas.test"); err != nil || !yavas {
		t.Fatal(yavas, err)
	}
	s.KuralDegis(sansurcu.Kural{})
	if yavas, _, _, err := b.YavasMi(context.Background(), "yavas.test"); err != nil || yavas {
		t.Fatal(yavas, err)
	}
	if _, ok := b.D.Site("ev", "yavas.test"); ok {
		t.Fatal("yavaşlatma kalktı ama kayıt duruyor")
	}
}

func TestYavaslatmaKaydiSinanmaz(t *testing.T) {
	// Günlük sınama yalnız el sıkışır; "açık" görüp yavaşlatma kaydını silmemeli.
	_, b := hizKur(t, sansurcu.Superonline())
	if err := b.D.SiteYaz("ev", hafiza.Site{Ad: "yavas.test", Yontem: "bol:2", Tur: string(teshis.Yavaslatma), Dogrulandi: time.Now().Add(-48 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	b.YenidenSina(context.Background())
	if _, ok := b.D.Site("ev", "yavas.test"); !ok {
		t.Fatal("yavaşlatma kaydı silindi")
	}
}

func TestSitesiYavas(t *testing.T) {
	// Sansürcü bölmeyi de görüyor (ya da sitenin kendisi yavaş): öğrenilecek yol yok.
	_, b := hizKur(t, nil)
	yavas, _, kanit, err := b.YavasMi(context.Background(), "yavas.test")
	if err != nil || yavas {
		t.Fatalf("yavas=%v %v", yavas, err)
	}
	if s := strings.Join(kanit, "\n"); !strings.Contains(s, "bölmeyle de yavaş") {
		t.Fatalf("kanıt: %s", s)
	}
	if len(b.D.TumAdlar()) != 0 {
		t.Fatal("bir şey öğrenildi")
	}
}

func TestKisaSayfa(t *testing.T) {
	s, b := hizKur(t, sansurcu.Superonline())
	s.Sayfa("yavas.test", 5<<10)
	s.KuralDegis(sansurcu.Kural{})
	if _, _, _, err := b.YavasMi(context.Background(), "yavas.test"); err == nil || !strings.Contains(err.Error(), "ölçülemedi") {
		t.Fatalf("5 KB'lik sayfadan hız çıkarıldı: %v", err)
	}
}

func TestTekSeferlikYavaslik(t *testing.T) {
	var n atomic.Int32
	_, b := hizKur(t, func([][]byte) bool { return n.Add(1) == 1 })
	if yavas, _, _, err := b.YavasMi(context.Background(), "yavas.test"); err != nil || yavas {
		t.Fatalf("bir kerelik yavaşlık engel sayıldı: %v, %v", yavas, err)
	}
}
