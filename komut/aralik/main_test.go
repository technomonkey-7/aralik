package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aralik/internal/iletisim"
)

// kos komut satırını, servisin cevabı taklit edilerek çalıştırır.
func kos(t *testing.T, veri string, sor func(context.Context, iletisim.Istek) (iletisim.Cevap, error), arg ...string) (kod int, cik, hata string) {
	t.Helper()
	eski := servisSor
	servisSor = sor
	defer func() { servisSor = eski }()
	var c, h bytes.Buffer
	kod = calistir(append([]string{"-veri", veri}, arg...), &c, &h)
	return kod, c.String(), h.String()
}

func servisYok(context.Context, iletisim.Istek) (iletisim.Cevap, error) {
	return iletisim.Cevap{}, iletisim.ErrServisYok
}

func TestServisVarkenKanaldan(t *testing.T) {
	veri := filepath.Join(t.TempDir(), "veri")
	for _, d := range []struct {
		arg  []string
		want iletisim.Istek
	}{
		{[]string{"durum"}, iletisim.Istek{Is: "durum"}},
		{[]string{"liste"}, iletisim.Istek{Is: "liste"}},
		{[]string{"tani", "https://T24.com.tr/haber"}, iletisim.Istek{Is: "tani", Ad: "t24.com.tr"}},
		{[]string{"ekle", "roblox.com", "www.roblox.com"}, iletisim.Istek{Is: "ekle", Ad: "roblox.com", Ornek: "www.roblox.com"}},
		{[]string{"unut", "-hepsi"}, iletisim.Istek{Is: "unut", Ad: "-hepsi"}},
		{[]string{"haric"}, iletisim.Istek{Is: "haric"}},
		{[]string{"haric", "okul.example"}, iletisim.Istek{Is: "haric", Ad: "okul.example"}},
		{[]string{"haric", "-sil", "okul.example"}, iletisim.Istek{Is: "haric-sil", Ad: "okul.example"}},
		{[]string{"gizlilik"}, iletisim.Istek{Is: "gizlilik"}},
		{[]string{"gizlilik", "dns", "ag"}, iletisim.Istek{Is: "gizlilik", Ad: "ag"}},
		{[]string{"iptv"}, iletisim.Istek{Is: "iptv"}},
		{[]string{"iptv", "ac"}, iletisim.Istek{Is: "iptv", Ad: "acik"}},
		{[]string{"iptv", "kapat"}, iletisim.Istek{Is: "iptv", Ad: "kapali"}},
		{[]string{"duraklat"}, iletisim.Istek{Is: "duraklat"}},
		{[]string{"surdur"}, iletisim.Istek{Is: "surdur"}},
	} {
		var gelen iletisim.Istek
		kod, cik, hata := kos(t, veri, func(_ context.Context, i iletisim.Istek) (iletisim.Cevap, error) {
			gelen = i
			return iletisim.Cevap{Tamam: true, Satirlar: []string{"bir", "iki"}}, nil
		}, d.arg...)
		if kod != 0 || gelen != d.want || cik != "bir\niki\n" {
			t.Errorf("%v: kod %d, istek %+v, çıktı %q, hata %q", d.arg, kod, gelen, cik, hata)
		}
	}
	if _, err := os.Stat(veri); err == nil {
		t.Error("servis varken yerel hafıza açıldı")
	}
}

func TestServisHatasi(t *testing.T) {
	kod, cik, hata := kos(t, t.TempDir(), func(context.Context, iletisim.Istek) (iletisim.Cevap, error) {
		return iletisim.Cevap{Hata: "eklenmedi", Satirlar: []string{"ayrıntı"}}, nil
	}, "ekle", "a.test")
	if kod != 1 || cik != "ayrıntı\n" || !strings.Contains(hata, "eklenmedi") {
		t.Fatalf("%d %q %q", kod, cik, hata)
	}
}

func TestServisYoksaYerel(t *testing.T) {
	veri := t.TempDir()
	if kod, _, hata := kos(t, veri, servisYok, "haric", "okul.example"); kod != 0 {
		t.Fatalf("%d %q", kod, hata)
	}
	if _, cik, _ := kos(t, veri, servisYok, "haric"); !strings.Contains(cik, "okul.example") {
		t.Fatalf("yerel hafızaya yazılmadı: %q", cik)
	}
	if kod, _, hata := kos(t, veri, servisYok, "durum"); kod != 1 || !strings.Contains(hata, "servisi çalışmıyor") {
		t.Fatalf("%d %q", kod, hata)
	}
}

func TestYerelZorla(t *testing.T) {
	kod, cik, _ := kos(t, t.TempDir(), func(context.Context, iletisim.Istek) (iletisim.Cevap, error) {
		t.Error("-yerel varken servise soruldu")
		return iletisim.Cevap{}, nil
	}, "-yerel", "liste")
	if kod != 0 || !strings.Contains(cik, "0 site") {
		t.Fatalf("%d %q", kod, cik)
	}
}

func TestHataliKullanim(t *testing.T) {
	for _, arg := range [][]string{{"tani"}, {"ekle"}, {"ekle", "a", "b", "c"}, {"unut"}, {"gizlilik", "dns"}, {"gizlilik", "ag"}, {"haric", "-sil"}, {"iptv", "x"}, {"iptv", "ac", "kapat"}, {"durum", "x"}, {"yok"}, {}} {
		if kod, _, _ := kos(t, t.TempDir(), servisYok, arg...); kod != 2 {
			t.Errorf("%v: kod %d, beklenen 2", arg, kod)
		}
	}
}

func TestTasi(t *testing.T) {
	k, h := filepath.Join(t.TempDir(), "eski.json"), filepath.Join(t.TempDir(), "hafiza.json")
	if err := os.WriteFile(k, []byte(`{"surum":1,"aglar":{"ev":{"siteler":{"iyi.test":{"ad":"iyi.test","yontem":"bol:2"},"kotu":{"ad":"kotu","yontem":"x"}}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	kod, cik, hata := kos(t, t.TempDir(), servisYok, "tasi", k, h)
	if b, err := os.ReadFile(h); kod != 0 || err != nil || !strings.Contains(string(b), "iyi.test") || strings.Contains(string(b), "kotu") || !strings.Contains(cik, "1 site") {
		t.Fatalf("%d %q %q %v", kod, cik, hata, err)
	}
	if kod, _, _ := kos(t, t.TempDir(), servisYok, "tasi", k); kod != 2 {
		t.Fatalf("eksik seçenekte kod %d", kod)
	}
}
