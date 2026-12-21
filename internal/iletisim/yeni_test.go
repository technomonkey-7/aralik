package iletisim

import "testing"

func TestYeniIsteklerDenetlenir(t *testing.T) {
	for _, i := range []Istek{{Is: "baslangic"}, {Is: "baslangic", Ad: "acik"}, {Is: "baslangic", Ad: "kapali"}, {Is: "tani-dosyasi"}, {Is: "tani-dosyasi", Ad: "siteler"}, {Is: "oturum-acildi"}, {Is: "iptv"}, {Is: "iptv", Ad: "acik"}, {Is: "iptv", Ad: "kapali"}} {
		if err := denetle(i); err != nil {
			t.Errorf("%+v reddedildi: %v", i, err)
		}
	}
	for _, i := range []Istek{{Is: "baslangic", Ad: "x"}, {Is: "baslangic", Ad: "acik", Ornek: "a.b"}, {Is: "tani-dosyasi", Ad: `C:\x`}, {Is: "tani-dosyasi", Ad: "siteler", Ornek: "a.b"}, {Is: "oturum-acildi", Ad: "a.b"}, {Is: "iptv", Ad: "yayin.test"}, {Is: "iptv", Ad: "acik", Ornek: "a.b"}} {
		if err := denetle(i); err == nil {
			t.Errorf("%+v kabul edildi", i)
		}
	}
}
