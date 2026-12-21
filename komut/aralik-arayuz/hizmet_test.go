package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"aralik/internal/arayuz"
	"aralik/internal/iletisim"
	"aralik/internal/motor"
)

// sahteMotor hariç listesini ve kayıtları bellekte tutan motor kanalıdır.
type sahteMotor struct {
	haric []string
	site  []string
	bozuk func(i iletisim.Istek) bool // doğruysa istek hata döner
	istek []iletisim.Istek
	iptv  string // son iptv isteği
}

func (s *sahteMotor) Sor(_ context.Context, i iletisim.Istek) (iletisim.Cevap, error) {
	s.istek = append(s.istek, i)
	if s.bozuk != nil && s.bozuk(i) {
		return iletisim.Cevap{}, errors.New("servis cevap vermedi")
	}
	switch i.Is {
	case "haric":
		if i.Ad == "" {
			return iletisim.Cevap{Tamam: true, Haricler: slices.Clone(s.haric)}, nil
		}
		if !slices.Contains(s.haric, i.Ad) {
			s.haric = append(s.haric, i.Ad)
		}
	case "haric-sil":
		n := slices.Index(s.haric, i.Ad)
		if n < 0 {
			return iletisim.Cevap{Hata: "hariç listesinde yok"}, nil
		}
		s.haric = slices.Delete(s.haric, n, n+1)
	case "liste":
		var l []iletisim.SiteBilgi
		for _, ad := range s.site {
			l = append(l, iletisim.SiteBilgi{Ad: ad})
		}
		return iletisim.Cevap{Tamam: true, Siteler: l}, nil
	case "unut":
		s.site = slices.DeleteFunc(s.site, func(a string) bool { return a == i.Ad || i.Ad == "-hepsi" })
	case "iptv":
		s.iptv = i.Ad
		return iletisim.Cevap{Tamam: true, Metin: "acik", Yayinlar: []iletisim.YayinBilgi{{Ad: "yayin.test", Engelli: true}}}, nil
	case "hat-testi":
		return iletisim.Cevap{Tamam: true, Hat: []iletisim.HatSonucu{{Ad: "discord.com", Tur: "dns"}}}, nil
	case "tani-dosyasi":
		return iletisim.Cevap{Tamam: true, Metin: "motor kaydı"}, nil
	case "tani":
		return iletisim.Cevap{Tamam: true, Tani: &iletisim.TaniSonuc{Ad: i.Ad, Sonuc: "engelsiz"}}, nil
	}
	return iletisim.Cevap{Tamam: true, Durum: &motor.Durum{Hal: motor.Calisiyor, Site: len(s.site)}}, nil
}

func kurHizmet(t *testing.T, s *sahteMotor) (*Hizmet, *[]string) {
	t.Helper()
	var olaylar []string
	h := &Hizmet{kanal: s, y: &arayuz.Yoklayici{Kanal: s}, yay: func(ad string, _ ...any) { olaylar = append(olaylar, ad) }}
	h.y.Yokla(t.Context())
	return h, &olaylar
}

// Geri al yalnız bu basışta eklenenleri geri almalı.
func TestHaricTutEskiyeDokunmaz(t *testing.T) {
	s := &sahteMotor{haric: []string{"discord.gg", "okul.example"}, site: []string{"cdn.discordapp.com", "discord.com"}}
	h, _ := kurHizmet(t, s)
	eklenen, err := h.HaricTut("discord.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(eklenen) != 4 || slices.Contains(eklenen, "discord.gg") || len(s.haric) != 6 || len(s.site) != 0 {
		t.Fatalf("eklenen %v, hariç %v, kayıt %v", eklenen, s.haric, s.site)
	}
	if err := h.HaricSil(eklenen); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.haric, []string{"discord.gg", "okul.example"}) {
		t.Fatalf("geri alınca %v", s.haric)
	}
}

// Yarıda kalan hariç tutma sitenin bir kısmını hariç bırakmamalı.
func TestHaricTutYaridaKalirsaGeriAlinir(t *testing.T) {
	for ad, bozuk := range map[string]func(iletisim.Istek) bool{
		"üçüncü adda":    func(i iletisim.Istek) bool { return i.Is == "haric" && i.Ad == "discordapp.com" },
		"kayıt silerken": func(i iletisim.Istek) bool { return i.Is == "unut" },
	} {
		s := &sahteMotor{haric: []string{"discord.gg"}, site: []string{"discord.com"}, bozuk: bozuk}
		h, olaylar := kurHizmet(t, s)
		*olaylar = nil
		eklenen, err := h.HaricTut("discord.com")
		if err == nil || len(eklenen) != 0 || !slices.Equal(s.haric, []string{"discord.gg"}) {
			t.Errorf("%s: %v, eklenen %v, hariç %v", ad, err, eklenen, s.haric)
		}
		if !slices.Contains(*olaylar, "siteler") {
			t.Errorf("%s: pencerelere haber verilmedi", ad)
		}
	}
}

// Panel ve tam pencere ayrı sayfalardır: birinde değişen öbürüne bildirilir.
func TestDegisiklikPencerelereBildirilir(t *testing.T) {
	for ad, is := range map[string]func(h *Hizmet) error{
		"HaricTut":     func(h *Hizmet) error { _, err := h.HaricTut("t24.com.tr"); return err },
		"HaricSil":     func(h *Hizmet) error { return h.HaricSil([]string{"okul.example"}) },
		"Unut":         func(h *Hizmet) error { return h.Unut("t24.com.tr") },
		"HepsiniSil":   func(h *Hizmet) error { return h.HepsiniSil() },
		"BaslangicYaz": func(h *Hizmet) error { return h.BaslangicYaz(false) },
		"Kontrol":      func(h *Hizmet) error { _, err := h.Kontrol("x.example"); return err },
	} {
		h, olaylar := kurHizmet(t, &sahteMotor{haric: []string{"okul.example"}, site: []string{"t24.com.tr"}})
		*olaylar = nil
		if err := is(h); err != nil {
			t.Errorf("%s: %v", ad, err)
		}
		if !slices.Contains(*olaylar, "siteler") {
			t.Errorf("%s: haber verilmedi", ad)
		}
	}
}

func TestHatTesti(t *testing.T) {
	s := &sahteMotor{}
	h, _ := kurHizmet(t, s)
	if l, err := h.HatTesti(); err != nil || len(l) != 1 || l[0].Tur != "dns" {
		t.Fatalf("%+v, %v", l, err)
	}
	s.bozuk = func(iletisim.Istek) bool { return true }
	if _, err := h.HatTesti(); err == nil {
		t.Fatal("hata ekrana bildirilmedi")
	}
}

// Masaüstü başka yerde (OneDrive) olabilir ya da hiç olmayabilir; olmayan
// klasör verilirse Windows'un kaydetme penceresi hiç açılmıyor.
func TestIPTV(t *testing.T) {
	s := &sahteMotor{}
	h, _ := kurHizmet(t, s)
	l, err := h.Yayinlar()
	if err != nil || len(l) != 1 || l[0].Ad != "yayin.test" || !l[0].Engelli || l[0].Renk == "" {
		t.Fatalf("%+v, %v", l, err)
	}
	for acik, want := range map[bool]string{true: "acik", false: "kapali"} {
		if err := h.IPTVYaz(acik); err != nil || s.iptv != want {
			t.Fatalf("%v: motora %q gitti, %v", acik, s.iptv, err)
		}
	}
	s.bozuk = func(iletisim.Istek) bool { return true }
	if err := h.IPTVYaz(true); err == nil {
		t.Fatal("hata ekrana bildirilmedi: anahtar geri dönmez")
	}
}

func TestKayitKlasoru(t *testing.T) {
	var_ := t.TempDir()
	dosya := filepath.Join(var_, "dosya")
	if err := os.WriteFile(dosya, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ver := func(yol string, err error) func() (string, error) {
		return func() (string, error) { return yol, err }
	}
	yok, hatali, dosyaYeri := ver(filepath.Join(var_, "yok"), nil), ver("", errors.New("bulunamadı")), ver(dosya, nil)
	for _, d := range []struct {
		aday []func() (string, error)
		want string
	}{
		{[]func() (string, error){ver(var_, nil), hatali}, var_},
		{[]func() (string, error){yok, hatali, dosyaYeri, ver(var_, nil)}, var_}, // masaüstü yoksa sıradaki
		{[]func() (string, error){yok, hatali, dosyaYeri}, ""},
	} {
		if y := kayitKlasoru(d.aday...); y != d.want {
			t.Errorf("%q, beklenen %q", y, d.want)
		}
	}
	if y := kayitKlasoru(masaustu); y == "" {
		t.Error("bu bilgisayarın masaüstü bulunamadı")
	}
}

// Kaydetme penceresinde vazgeçmek hata değildir: ekran "kaydedilemedi" dememeli.
func TestTaniKaydet(t *testing.T) {
	yol := filepath.Join(t.TempDir(), "tani.txt")
	acildi := 0
	for _, d := range []struct {
		ad   string
		sec  func(string) (string, error)
		want string
		hata bool
	}{
		{"vazgeçti", func(string) (string, error) { return "", errors.New("cancelled by user") }, "", false},
		{"seçti", func(string) (string, error) { return yol, nil }, yol, false},
		{"pencere açılmadı", func(string) (string, error) { return "", errors.New("klasör yok") }, "", true},
		{"yazılamadı", func(string) (string, error) { return filepath.Join(yol, "olmaz"), nil }, "", true},
	} {
		h, _ := kurHizmet(t, &sahteMotor{})
		h.yerSor = d.sec
		h.taniBitti = func() { acildi++ }
		y, err := h.TaniKaydet(false)
		if y != d.want || (err != nil) != d.hata {
			t.Errorf("%s: %q, %v", d.ad, y, err)
		}
	}
	if b, err := os.ReadFile(yol); err != nil || string(b) != "motor kaydı" {
		t.Errorf("dosya: %q, %v", b, err)
	}
	if acildi != 4 {
		t.Errorf("sonuç %d kez gösterildi", acildi)
	}
}
