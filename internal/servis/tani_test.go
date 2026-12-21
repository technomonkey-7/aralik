package servis

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/motor"
	"aralik/internal/teshis"
)

func taniOrnegi(t *testing.T) tani {
	t.Helper()
	k := t.TempDir()
	yaz := func(ad, metin string) {
		if err := os.WriteFile(filepath.Join(k, ad), []byte(metin), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	yaz(gunlukDosyasi, "20.12.2026 04:07:43 kart açıldı\n")
	yaz(ayrintiDosyasi, "20.12.2026 04:08:00 teşhis gizli-site.test: DNS engeli\n")
	an := time.Date(2026, 12, 20, 4, 8, 0, 0, time.Local)
	return tani{
		durum:  motor.Durum{Hal: motor.Hata, Kod: "kart", Surum: "0.4.1"},
		sistem: []string{"Windows 26H2"}, hat: []string{"DNS 192.168.1.1"}, sayac: []string{"yol dogrudan: 12"},
		siteler: []hafiza.SiteAg{
			{Site: hafiza.Site{Ad: "gizli-site.test", Tur: "dns", Yontem: "dogrudan", Dogrulandi: an}, BuAgda: true},
			{Site: hafiza.Site{Ad: "obur-ag.test", Tur: "sni-sessiz", Yontem: "bol:2", Dogrulandi: an}},
		},
		yayinlar: []string{"gizli-yayin.test"},
		klasor:   k, adlar: true,
	}
}

func TestTaniDosyasi(t *testing.T) {
	g := taniOrnegi(t)
	m := g.metin()
	for _, p := range []string{"0.4.1", "(kart)", "Windows 26H2", "DNS 192.168.1.1", "yol dogrudan: 12", "Hat testi", "yapılmadı", "kart açıldı",
		"Kayıtlı siteler (2)", "gizli-site.test  dns  dogrudan  20.12.2026 04:08", "obur-ag.test  sni-sessiz  bol:2  20.12.2026 04:08  (başka ağda)",
		"gizli-yayin.test", "teşhis gizli-site.test"} {
		if !strings.Contains(m, p) {
			t.Errorf("%q yok", p)
		}
	}
	if strings.Contains(m, "Çökme") || strings.Contains(m, "Takılma") {
		t.Error("olmayan kayıtların bölümü var")
	}
	if t.Failed() {
		t.Log(m)
	}
}

func TestTaniDosyasiAdsiz(t *testing.T) {
	g := taniOrnegi(t)
	g.adlar = false
	if m := g.metin(); strings.Contains(m, "gizli-") || strings.Contains(m, "obur-ag") || !strings.Contains(m, "2 kayıtlı site") {
		t.Fatalf("istenmeden ad girdi ya da sayı yok:\n%s", m)
	}
}

func TestTaniHatTesti(t *testing.T) {
	g := taniOrnegi(t)
	g.testAn = time.Date(2026, 12, 20, 4, 9, 0, 0, time.Local)
	g.test = []teshis.Sonuc{{Ad: "discord.com", Tur: teshis.DNSEngeli, Kanit: []string{"Ağın DNS'i 195.175.254.2 dedi"}}}
	m := g.metin()
	for _, p := range []string{"04:09", "discord.com: DNS engeli", "  - Ağın DNS'i 195.175.254.2 dedi"} {
		if !strings.Contains(m, p) {
			t.Errorf("%q yok:\n%s", p, m)
		}
	}
}

// Dosya kanaldan tek cevapta geçer (1 MB, JSON olarak): her bölüm sınırlıdır.
func TestTaniDosyasiSinirli(t *testing.T) {
	g := taniOrnegi(t)
	uzun := strings.Repeat("e", 99) + "\n"
	for _, ad := range []string{gunlukDosyasi, ayrintiDosyasi, ayrintiDosyasi + ".eski", cokmeDosyasi, cokmeDosyasi + ".eski", takilmaDosyasi} {
		if err := os.WriteFile(filepath.Join(g.klasor, ad), []byte("baş "+ad+"\n"+strings.Repeat(uzun, 40_000)+"son "+ad+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	g.siteler = nil
	for i := range 20_000 {
		g.siteler = append(g.siteler, hafiza.SiteAg{Site: hafiza.Site{Ad: fmt.Sprintf("site-%d.test", i)}})
	}
	m := g.metin()
	if len(m) > 900<<10 {
		t.Fatalf("%d bayt", len(m))
	}
	for _, p := range []string{"son " + gunlukDosyasi, "son " + ayrintiDosyasi, "baş " + cokmeDosyasi, "baş " + takilmaDosyasi, "Kayıtlı siteler (20000)"} {
		if !strings.Contains(m, p) {
			t.Errorf("%q yok", p)
		}
	}
}

// Yeni başlayan ayrıntılı kayıt kısaysa bir öncekinin sonu da girer.
func TestTaniEskiAyrinti(t *testing.T) {
	g := taniOrnegi(t)
	if err := os.WriteFile(filepath.Join(g.klasor, ayrintiDosyasi+".eski"), []byte("önceki kayıt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := g.metin()
	if a, b := strings.Index(m, "önceki kayıt"), strings.Index(m, "teşhis gizli-site.test"); a < 0 || a > b {
		t.Fatal(m)
	}
}

func TestArkaGunluk(t *testing.T) {
	yol := filepath.Join(t.TempDir(), "ayrinti.log")
	g := arkaGunlukAc(yol, 1<<20)
	for i := range 100 {
		g.Yaz(fmt.Sprintf("satır %d", i))
	}
	g.Bekle()
	b, err := os.ReadFile(yol)
	if err != nil {
		t.Fatal(err)
	}
	l := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(l) != 100 || !strings.HasSuffix(l[99], " satır 99") || !strings.HasPrefix(l[99], time.Now().Format("02.01.2006 ")) {
		t.Fatalf("%d satır, son %q", len(l), l[len(l)-1])
	}
	if err := os.WriteFile(yol+".eski", []byte("eski"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.Sil()
	for _, y := range []string{yol, yol + ".eski"} {
		if _, err := os.Stat(y); !os.IsNotExist(err) {
			t.Errorf("%s silinmedi: %v", y, err)
		}
	}
	g.Yaz("silindikten sonra")
	g.Bekle()
	if b, _ := os.ReadFile(yol); !strings.Contains(string(b), "silindikten sonra") {
		t.Fatal("silindikten sonra yazılmıyor")
	}
}

func TestSistemBilgisi(t *testing.T) {
	m := strings.Join(sistemBilgisi(), "\n")
	for _, p := range []string{"Windows", "İşlemci", "çekirdek", "Bellek", "Antivirüs", "Ağa karışabilecek"} {
		if !strings.Contains(m, p) {
			t.Errorf("%q yok:\n%s", p, m)
		}
	}
	t.Log("\n" + m)
}
