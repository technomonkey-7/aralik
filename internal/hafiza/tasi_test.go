package hafiza

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTasi(t *testing.T) {
	k, h := filepath.Join(gecici(t), "hafiza.json"), filepath.Join(gecici(t), "hafiza.json")
	d, err := Ac(k)
	if err != nil {
		t.Fatal(err)
	}
	an := time.Now().Round(time.Second)
	for _, ad := range []string{"discord.com", "t24.com.tr", "www.roblox.com"} {
		if err := d.SiteYaz("ev", Site{Ad: ad, Yontem: "bol:2", Tur: "sni-sessiz", Dogrulandi: an}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.HatEkle("ev", "sni-sessiz", "bol:2", true, time.Second, an); err != nil {
		t.Fatal(err)
	}
	d.Dogrula("ev", "bol:2", "discord.com")
	if err := d.Kapat(); err != nil {
		t.Fatal(err)
	}
	once, _ := os.ReadFile(k)
	if n, err := Tasi(k, h); err != nil || n != 3 {
		t.Fatalf("%d site, %v", n, err)
	}
	if sonra, _ := os.ReadFile(k); string(once) != string(sonra) {
		t.Fatal("kaynak değişti")
	}
	y, err := Ac(h)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := y.Site("ev", "discord.com")
	if !ok || s.Yontem != "bol:2" || !s.Dogrulandi.Equal(an) || len(y.Hat("ev", "sni-sessiz")) != 1 || y.Dogrulanan("ev", "bol:2") != 1 {
		t.Fatalf("eksik taşındı: %+v", s)
	}
}

func TestTasiBozukKayit(t *testing.T) {
	// Kaynak dosyayı sıradan kullanıcı yazabilir: servise yalnız geçerli kayıtlar geçer.
	k, h := filepath.Join(gecici(t), "hafiza.json"), filepath.Join(gecici(t), "hafiza.json")
	if err := os.WriteFile(k, []byte(`{"surum":1,"aglar":{"ev":{
 "siteler":{"iyi.test":{"ad":"iyi.test","yontem":"bol:2","tur":"sni-sessiz"},
  "..\\kotu":{"ad":"..\\kotu","yontem":"bol:2"}, "yontem.test":{"ad":"yontem.test","yontem":"calistir"},
  "farkli.test":{"ad":"baska.test","yontem":"bol:2"}},
 "hat":{"sni-sessiz":{"bol:2":{"Basari":1,"Deneme":1},"bozuk":{"Basari":1,"Deneme":1},"bol:3":null}},
 "kusur":{"10.0.0.0/24":["bol:1","bozuk"],"x":["bol:1"]}}, "bos": null}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if n, err := Tasi(k, h); err != nil || n != 1 {
		t.Fatalf("%d site, %v", n, err)
	}
	d, err := Ac(h)
	if err != nil {
		t.Fatal(err)
	}
	if l := d.TumAdlar(); len(l) != 1 || l[0] != "iyi.test" {
		t.Fatalf("%v", l)
	}
	if l := d.Hat("ev", "sni-sessiz"); len(l) != 1 {
		t.Fatalf("%v", l)
	}
}

func TestTasiUstuneYazmaz(t *testing.T) {
	k, h := filepath.Join(gecici(t), "a.json"), filepath.Join(gecici(t), "b.json")
	os.WriteFile(k, []byte(`{"surum":1,"aglar":{"ev":{"siteler":{"iyi.test":{"ad":"iyi.test","yontem":"bol:2"}}}}}`), 0o600)
	os.WriteFile(h, []byte(`{"surum":1,"aglar":{}}`), 0o600)
	if n, err := Tasi(k, h); err != nil || n != 0 {
		t.Fatalf("%d, %v", n, err)
	}
	if b, _ := os.ReadFile(h); string(b) != `{"surum":1,"aglar":{}}` {
		t.Fatalf("var olan hafızanın üstüne yazıldı: %s", b)
	}
}

func TestTasiKaynakYok(t *testing.T) {
	if n, err := Tasi(filepath.Join(gecici(t), "yok.json"), filepath.Join(gecici(t), "h.json")); err != nil || n != 0 {
		t.Fatalf("ilk kurulumda hafıza olmayabilir: %d, %v", n, err)
	}
}
