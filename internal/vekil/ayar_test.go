package vekil

import (
	"testing"
	"time"
)

func TestPacDegeri(t *testing.T) {
	an := time.Unix(1781000000, 0)
	const yeni = "http://127.0.0.1:1090/liste.pac?v=1781000000"
	cases := []struct {
		mevcut string
		want   string
		hata   bool
	}{
		{"", yeni, false},
		{"http://127.0.0.1:1090/liste.pac?v=1", yeni, false},
		{"http://127.0.0.2:1091/liste.pac?v=5", yeni, false}, // bizim, başka loopback kapısında
		{"http://[::1]:1090/liste.pac?v=5", yeni, false},
		{"http://127.0.0.1:9999/baska.pac", "", true}, // yerel ama başka bir programın betiği
		{"http://localhost:1090/liste.pac", "", true}, // biz ad yazmayız
		{"http://proxy.sirket.com/wpad.pac", "", true},
		{"file:///c:/x.pac", "", true},
	}
	for _, c := range cases {
		got, err := pacDegeri(c.mevcut, "127.0.0.1:1090", an)
		if (err != nil) != c.hata || got != c.want {
			t.Errorf("%q: got %q, %v", c.mevcut, got, err)
		}
	}
}

// Yazılabilen her değer kapanışta silinebilmeli; silinemeyecek değer hiç yazılmamalı.
func TestPacYazilanSilinir(t *testing.T) {
	an := time.Unix(1781000000, 0)
	for _, adres := range []string{"127.0.0.1:1090", "127.0.0.2:1090", "127.5.6.7:2000", "[::1]:1090"} {
		yeni, err := pacDegeri("", adres, an)
		if err != nil {
			t.Errorf("%s: yazılamadı: %v", adres, err)
			continue
		}
		if sil, err := pacKaldirilsin(yeni); err != nil || !sil {
			t.Errorf("%s: yazılan %q silinmiyor (%v, %v)", adres, yeni, sil, err)
		}
	}
	for _, adres := range []string{"0.0.0.0:1090", "192.168.1.5:1090", "localhost:1090", ":1090", "127.0.0.1", "127.0.0.1:1090/x"} {
		if yeni, err := pacDegeri("", adres, an); err == nil {
			t.Errorf("%s: %q yazılmamalıydı", adres, yeni)
		}
	}
}

func TestPacKaldirilsin(t *testing.T) {
	for mevcut, want := range map[string]bool{
		"":                                    false,
		"http://127.0.0.1:1090/liste.pac?v=1": true,
		"http://127.0.0.1:1090/liste.pac":     true, // eski geçici aracın değeri
		"http://[::1]:1090/liste.pac?v=1":     true,
	} {
		if got, err := pacKaldirilsin(mevcut); err != nil || got != want {
			t.Errorf("%q: %v %v", mevcut, got, err)
		}
	}
	for _, mevcut := range []string{"http://x.com/a.pac", "http://127.0.0.1:9999/baska.pac", "http://127.0.0.1:1090/liste.pac/../x", "https://127.0.0.1:1090/liste.pac"} {
		if _, err := pacKaldirilsin(mevcut); err == nil {
			t.Errorf("%q başkasının betiği sayılmalıydı", mevcut)
		}
	}
}
