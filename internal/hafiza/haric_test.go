package hafiza

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHaricKalici(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	d := surecAc(t, yol)
	for _, ad := range []string{"Okul.EXAMPLE.", "banka.test", "okul.example"} {
		if err := d.HaricEkle(ad); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.HaricEkle(" "); err == nil {
		t.Error("boş ad kabul edilmemeli")
	}
	kaydet(t, d)
	d = surecAc(t, yol)
	if a := strings.Join(d.Haricler(), " "); a != "banka.test okul.example" {
		t.Fatalf("yeniden açınca = %q", a)
	}
	if err := d.HaricSil("OKUL.example"); err != nil {
		t.Fatal(err)
	}
	if err := d.HaricSil("hic-yok.test"); err != nil {
		t.Fatal(err)
	}
	kaydet(t, d)
	d = surecAc(t, yol)
	if a := strings.Join(d.Haricler(), " "); a != "banka.test" || d.Haric("okul.example") {
		t.Fatalf("silinen geri geldi: %q", a)
	}
}

func TestHaricSonEk(t *testing.T) {
	d := surecAc(t, filepath.Join(gecici(t), "h.json"))
	if d.Haric("okul.example") {
		t.Fatal("boş listede hariç ad olmaz")
	}
	if err := d.HaricEkle("okul.example"); err != nil {
		t.Fatal(err)
	}
	for ad, beklenen := range map[string]bool{
		"okul.example": true, "www.okul.example": true, "a.b.OKUL.example.": true,
		"xokul.example": false, "okul.example.test": false, "example": false, "": false,
	} {
		if g := d.Haric(ad); g != beklenen {
			t.Errorf("Haric(%q) = %v", ad, g)
		}
	}
}

func TestHariclerKopya(t *testing.T) {
	d := surecAc(t, filepath.Join(gecici(t), "h.json"))
	_ = d.HaricEkle("okul.example")
	d.Haricler()[0] = "baska.test"
	if !d.Haric("okul.example") {
		t.Fatal("dönen liste depoyu değiştirmemeli")
	}
}

func TestGizliDNS(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	d := surecAc(t, yol)
	if !d.GizliDNS() {
		t.Fatal("yazılmamışsa açık olmalı")
	}
	for _, acik := range []bool{false, true} {
		if err := d.GizliDNSYaz(acik); err != nil {
			t.Fatal(err)
		}
		kaydet(t, d)
		if d = surecAc(t, yol); d.GizliDNS() != acik {
			t.Fatalf("yeniden açınca %v olmalı", acik)
		}
	}
}

func TestEskiDosyaOkunur(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	eski := `{
 "surum": 1,
 "aglar": {
  "ev": {
   "siteler": {
    "discord.com": {"ad": "discord.com", "yontem": "bol:2", "tur": "sni-sessiz", "dogrulandi": "2026-12-17T10:00:00Z", "kilitli": false}
   }
  }
 }
}`
	if err := os.WriteFile(yol, []byte(eski), 0o600); err != nil {
		t.Fatal(err)
	}
	d := surecAc(t, yol)
	if !d.GizliDNS() || len(d.Haricler()) != 0 || d.Haric("discord.com") {
		t.Fatal("alanları olmayan dosyada gizli DNS açık, hariç listesi boş olmalı")
	}
	if s, ok := d.Site("ev", "discord.com"); !ok || s.Yontem != "bol:2" {
		t.Fatalf("eski kayıt okunmadı: %+v %v", s, ok)
	}
	_ = d.SiteYaz("ev", Site{Ad: "yeni.test", Yontem: "bol:1"})
	kaydet(t, d)
	b, err := os.ReadFile(yol)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "haric") || strings.Contains(string(b), "gizli") || !strings.Contains(string(b), `"surum": 1`) {
		t.Fatalf("kural yazılmamışken dosya eski biçimde kalmalı:\n%s", b)
	}
}

func TestKurallarIkiSurecBirlesir(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	motor, komut := surecAc(t, yol), surecAc(t, yol)
	_ = komut.HaricEkle("okul.example")
	_ = komut.GizliDNSYaz(false)
	kaydet(t, komut)
	_ = motor.HaricEkle("banka.test")
	_ = motor.SiteYaz("ev", Site{Ad: "x.test", Yontem: "bol:2"})
	kaydet(t, motor)
	for ad, d := range map[string]*Depo{"diskteki": surecAc(t, yol), "motorun belleğindeki": motor} {
		if a := strings.Join(d.Haricler(), " "); a != "banka.test okul.example" || d.GizliDNS() {
			t.Errorf("%s: hariçler = %q, gizli = %v", ad, a, d.GizliDNS())
		}
	}
	_ = komut.HaricSil("okul.example")
	_ = komut.HaricSil("banka.test") // komutun belleğinde yok, dosyada var
	kaydet(t, komut)
	_ = motor.HaricEkle("son.test")
	kaydet(t, motor)
	if a := strings.Join(surecAc(t, yol).Haricler(), " "); a != "son.test" {
		t.Errorf("silinen ad öbür sürecin yazımıyla geri geldi: %q", a)
	}
}

func TestSahteTuz(t *testing.T) {
	yol := filepath.Join(gecici(t), "hafiza.json")
	d, err := Ac(yol)
	if err != nil {
		t.Fatal(err)
	}
	a, err := d.SahteTuz()
	if err != nil || len(a) != 16 {
		t.Fatalf("%x, %v", a, err)
	}
	if err := d.Kapat(); err != nil {
		t.Fatal(err)
	}
	y, err := Ac(yol)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := y.SahteTuz(); err != nil || string(a) != string(b) {
		t.Fatalf("yeniden açılınca değişti: %x %x, %v", a, b, err)
	}
	if b, _ := func() ([]byte, error) { d, _ := Ac(filepath.Join(gecici(t), "x.json")); return d.SahteTuz() }(); string(a) == string(b) {
		t.Fatal("iki kurulum aynı değeri aldı")
	}
}
