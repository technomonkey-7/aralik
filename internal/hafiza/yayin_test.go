package hafiza

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestIPTVAyari(t *testing.T) {
	yol := filepath.Join(t.TempDir(), "h.json")
	d := ac(t, yol)
	if !d.IPTV() {
		t.Fatal("ayar açık gelmeli")
	}
	for _, acik := range []bool{false, true} {
		if err := d.IPTVYaz(acik); err != nil {
			t.Fatal(err)
		}
		if err := d.Kaydet(); err != nil {
			t.Fatal(err)
		}
		if y := ac(t, yol); y.IPTV() != acik {
			t.Fatalf("%v yazıldı, %v okundu", acik, y.IPTV())
		}
	}
}

func TestYayinAgaOzel(t *testing.T) {
	yol := filepath.Join(t.TempDir(), "h.json")
	d := ac(t, yol)
	an := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	for _, ag := range []string{"ev", "okul"} {
		if err := d.YayinYaz(ag, "Yayin.Example.", an); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.YayinYaz("ev", "b.example", an); err != nil {
		t.Fatal(err)
	}
	if err := d.Kaydet(); err != nil {
		t.Fatal(err)
	}
	y := ac(t, yol)
	if !y.YayinEngelli("ev", "yayin.example") || !y.YayinEngelli("ev", "YAYIN.example") {
		t.Fatal("kayıt kalıcı değil")
	}
	if y.YayinEngelli("mobil", "yayin.example") || y.YayinEngelli("ev", "alt.yayin.example") {
		t.Fatal("kayıt başka ağa ya da alt ada geçti")
	}
	if l := y.Yayinlar(); !slices.Equal(l, []string{"b.example", "yayin.example"}) {
		t.Fatalf("%v", l)
	}
	if len(y.TumAdlar()) != 0 {
		t.Fatal("yayın sunucusu site listesine girdi: onun yöntemi TLS için değil")
	}
	if err := y.YayinlariSil(); err != nil {
		t.Fatal(err)
	}
	if err := y.Kaydet(); err != nil {
		t.Fatal(err)
	}
	if l := ac(t, yol).Yayinlar(); len(l) != 0 {
		t.Fatalf("silinmedi: %v", l)
	}
}
