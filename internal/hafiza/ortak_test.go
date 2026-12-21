package hafiza

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Vekil hep açıkken komut satırı da aynı dosyayı kullanır: her Depo bir süreci taklit eder.

// gecici t.TempDir gibidir, silmeyi yeniden dener: virüs taraması yeni dosyayı
// tutarken Windows klasörü "boş değil" sayar; testing bu hatada yeniden denemez.
func gecici(t testing.TB) string {
	t.Helper()
	d, err := os.MkdirTemp("", "aralik-hafiza")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		err := os.RemoveAll(d)
		for son := time.Now().Add(5 * time.Second); err != nil && time.Now().Before(son); err = os.RemoveAll(d) {
			time.Sleep(20 * time.Millisecond)
		}
		if err != nil {
			t.Errorf("geçici klasör silinemedi: %v", err)
		}
	})
	return d
}

func surecAc(t *testing.T, yol string) *Depo {
	t.Helper()
	d, err := Ac(yol)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func kaydet(t *testing.T, d *Depo) {
	t.Helper()
	if err := d.Kaydet(); err != nil {
		t.Fatal(err)
	}
}

func TestIkiSurecBirlesir(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	vekil, komut := surecAc(t, yol), surecAc(t, yol)
	an := time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC)
	_ = komut.SiteYaz("ev", Site{Ad: "komut.test", Yontem: "bol:2"})
	_ = komut.HatEkle("ev", "sni-sessiz", "bol:2", true, 0, an)
	kaydet(t, komut)
	_ = vekil.SiteYaz("ev", Site{Ad: "vekil.test", Yontem: "bol:1"})
	_ = vekil.HatEkle("ev", "sni-sessiz", "bol:2", false, 0, an)
	kaydet(t, vekil)
	for ad, d := range map[string]*Depo{"diskteki": surecAc(t, yol), "vekilin belleğindeki": vekil} {
		if a := strings.Join(d.TumAdlar(), " "); a != "komut.test vekil.test" {
			t.Errorf("%s adlar = %q", ad, a)
		}
		if s := d.Hat("ev", "sni-sessiz")["bol:2"]; s == nil || s.Deneme != 2 || s.Basari != 1 {
			t.Errorf("%s sayaç iki sürecin toplamı olmalı: %+v", ad, s)
		}
	}
}

func TestUnutulanGeriGelmez(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	ilk := surecAc(t, yol)
	_ = ilk.SiteYaz("ev", Site{Ad: "x.test", Yontem: "bol:2"})
	kaydet(t, ilk)
	vekil, komut := surecAc(t, yol), surecAc(t, yol)
	if n, err := komut.Unut("x.test"); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	kaydet(t, komut)
	_ = vekil.SiteYaz("ev", Site{Ad: "y.test", Yontem: "bol:2"})
	kaydet(t, vekil)
	if a := strings.Join(surecAc(t, yol).TumAdlar(), " "); a != "y.test" {
		t.Fatalf("unutulan site vekilin kaydıyla geri geldi: %q", a)
	}
}

func TestEszamanliSurecler(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	var wg sync.WaitGroup
	for s := range 4 {
		d := surecAc(t, yol)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 15 {
				_ = d.SiteYaz("ev", Site{Ad: fmt.Sprintf("s%d-%d.test", s, i), Yontem: "bol:2"})
				if err := d.Kaydet(); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	if n := len(surecAc(t, yol).TumAdlar()); n != 60 {
		t.Fatalf("eşzamanlı yazımda kayıt kayboldu: %d/60", n)
	}
}

func TestTazele(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	vekil, komut := surecAc(t, yol), surecAc(t, yol)
	_ = vekil.SiteYaz("ev", Site{Ad: "bekleyen.test", Yontem: "bol:1"}) // henüz yazılmadı
	_ = komut.SiteYaz("ev", Site{Ad: "yeni.test", Yontem: "bol:2"})
	kaydet(t, komut)
	vekil.Tazele()
	if a := strings.Join(vekil.TumAdlar(), " "); a != "bekleyen.test yeni.test" {
		t.Fatalf("tazeledikten sonra = %q", a)
	}
	kaydet(t, vekil)
	if a := strings.Join(surecAc(t, yol).TumAdlar(), " "); a != "bekleyen.test yeni.test" {
		t.Fatalf("diskte = %q", a)
	}
}
