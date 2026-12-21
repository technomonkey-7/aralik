package arayuz

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAyarVarsayilan(t *testing.T) {
	yol := filepath.Join(t.TempDir(), "Aralik", "arayuz.json")
	for dil, want := range map[string]string{"tr-TR": "tr", "en-US": "en", "de-DE": "en", "": "en"} {
		if a := AyarOku(yol, dil); a.Tema != "sistem" || a.Dil != want || a.Pencere != nil || a.IlkAcilis {
			t.Errorf("%q: %+v", dil, a)
		}
	}
}

func TestAyarBozukDosya(t *testing.T) {
	yol := filepath.Join(t.TempDir(), "arayuz.json")
	os.WriteFile(yol, []byte(`{"tema": "mor", "dil": "fr", "pencere": {"genislik": 10}`), 0o600)
	if a := AyarOku(yol, "tr-TR"); a.Tema != "sistem" || a.Dil != "tr" {
		t.Fatalf("%+v", a)
	}
	os.WriteFile(yol, []byte(`{"tema": "mor", "dil": "fr", "pencere": {"x": 5, "y": 6, "genislik": 10, "yukseklik": 10}}`), 0o600)
	if a := AyarOku(yol, "en-US"); a.Tema != "sistem" || a.Dil != "en" || a.Pencere == nil || a.Pencere.Genislik != 860 || a.Pencere.Yukseklik != 560 {
		t.Fatalf("geçersiz değerler düzeltilmedi: %+v %+v", a, a.Pencere)
	}
}

func TestAyarYazOku(t *testing.T) {
	yol := filepath.Join(t.TempDir(), "Aralik", "arayuz.json")
	a := Ayar{Tema: "koyu", Dil: "en", Pencere: &PencereYeri{X: 40, Y: 50, Genislik: 1000, Yukseklik: 700}, IlkAcilis: true}
	if err := AyarYaz(yol, a); err != nil {
		t.Fatal(err)
	}
	if b := AyarOku(yol, "tr-TR"); b.Tema != "koyu" || b.Dil != "en" || *b.Pencere != *a.Pencere || !b.IlkAcilis {
		t.Fatalf("%+v", b)
	}
}

func TestIpucu(t *testing.T) {
	for _, d := range []struct {
		e        Ekran
		dil, has string
	}{
		{Ekran{Hal: "acik", Sayi: 42}, "tr", "Aralık açık, 42 engelli site açılıyor"},
		{Ekran{Hal: "acik", Sayi: 42}, "en", "Aralık is on, opening 42 blocked sites"},
		{Ekran{Hal: "kapali"}, "tr", "Aralık kapalı"},
		{Ekran{Hal: "vpn", VPN: "Proton VPN"}, "tr", "Proton VPN"},
		{Ekran{Hal: "hata", Kod: "kart"}, "tr", "Aralık açılamadı"},
		{Ekran{Hal: "servis-yok"}, "tr", "Aralık servisi çalışmıyor"},
	} {
		if s := Ipucu(d.e, d.dil); !strings.Contains(s, d.has) {
			t.Errorf("%+v %s: %q", d.e, d.dil, s)
		}
	}
	s := Ipucu(Ekran{Hal: "vpn", VPN: strings.Repeat("ş", 300)}, "tr")
	if utf8.RuneCountInString(s) > 127 || !utf8.ValidString(s) {
		t.Fatalf("ipucu Windows sınırını aşıyor: %d", utf8.RuneCountInString(s))
	}
}

func TestSimgeHali(t *testing.T) {
	for hal, want := range map[string]SimgeHal{
		"acik": SimgeAcik, "aciliyor": SimgeKapali, "kapali": SimgeKapali, "vpn": SimgeBekliyor,
		"ag-yok": SimgeBekliyor, "hata": SimgeHata, "servis-yok": SimgeHata, "izin-yok": SimgeHata,
	} {
		if got := SimgeHali(hal); got != want {
			t.Errorf("%s: %v", hal, got)
		}
	}
}

func TestMenuEtiketleri(t *testing.T) {
	if m := Menu("kapali", "tr"); m.AcKapat != "Aralık'ı aç" || m.Cik != "Çık" || m.TamPencere != "Tam pencerede aç" || m.Ayarlar != "Ayarlar" {
		t.Fatalf("%+v", m)
	}
	if m := Menu("hata", "tr"); m.AcKapat != "Aralık'ı kapat" {
		t.Fatalf("%+v", m)
	}
	if m := Menu("acik", "en"); m.AcKapat != "Turn Aralık off" || m.Cik != "Quit" {
		t.Fatalf("%+v", m)
	}
}

func TestIlkDil(t *testing.T) {
	for _, d := range []struct {
		ui    []string
		bolge string
		want  string
	}{
		{[]string{"tr-TR"}, "tr-TR", "tr"},
		{[]string{"en-GB"}, "tr-TR", "tr"}, // İngilizce Windows, Türkiye bölgesi
		{[]string{"en-US", "tr-TR"}, "en-US", "tr"},
		{[]string{"en-US"}, "en-US", "en"},
		{nil, "", "en"},
	} {
		if got := IlkDil(d.ui, d.bolge); got != d.want {
			t.Errorf("%v %s: %s", d.ui, d.bolge, got)
		}
	}
}
