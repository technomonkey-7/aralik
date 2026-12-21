package arayuz

import (
	"fmt"
	"unicode/utf8"
)

// ipucuSiniri Windows'un simge ipucu sınırıdır (karakter).
const ipucuSiniri = 127

// SimgeHali ekran durumunun simgesidir (belge bölüm 4).
func SimgeHali(hal string) SimgeHal {
	switch hal {
	case "acik":
		return SimgeAcik
	case "vpn", "ag-yok":
		return SimgeBekliyor
	case "hata", "servis-yok", "izin-yok":
		return SimgeHata
	}
	return SimgeKapali
}

// Ipucu simgenin üstüne gelince çıkan yazıdır.
func Ipucu(e Ekran, dil string) string {
	en := dil == "en"
	vpn := e.VPN
	if vpn == "" {
		vpn = map[bool]string{false: "başka bir VPN", true: "another VPN"}[en]
	}
	var s string
	switch e.Hal {
	case "acik":
		s = map[bool]string{false: fmt.Sprintf("Aralık açık, %d engelli site açılıyor", e.Sayi), true: fmt.Sprintf("Aralık is on, opening %d blocked sites", e.Sayi)}[en]
	case "aciliyor":
		s = map[bool]string{false: "Aralık açılıyor", true: "Aralık is turning on"}[en]
	case "vpn":
		s = map[bool]string{false: "Aralık bekliyor: " + vpn + " açık", true: "Aralık is waiting: " + vpn + " is on"}[en]
	case "ag-yok":
		s = map[bool]string{false: "Aralık bekliyor: internet bağlantısı yok", true: "Aralık is waiting: no internet connection"}[en]
	case "hata":
		s = map[bool]string{false: "Aralık açılamadı", true: "Aralık couldn't turn on"}[en]
	case "servis-yok":
		s = map[bool]string{false: "Aralık servisi çalışmıyor", true: "The Aralık service isn't running"}[en]
	case "izin-yok":
		s = map[bool]string{false: "Bu Windows hesabının izni yok", true: "This Windows account isn't allowed"}[en]
	default:
		s = map[bool]string{false: "Aralık kapalı", true: "Aralık is off"}[en]
	}
	if utf8.RuneCountInString(s) > ipucuSiniri {
		r := []rune(s)
		s = string(r[:ipucuSiniri-1]) + "…"
	}
	return s
}

// MenuMetni simgenin sağ tık menüsünün yazılarıdır.
type MenuMetni struct{ AcKapat, TamPencere, Ayarlar, Cik string }

// Menu duruma ve dile göre menü yazılarıdır. Kapalıyken ve motora
// ulaşılamazken ilk satır açar, öbür hallerde kapatır.
func Menu(hal, dil string) MenuMetni {
	ac := hal == "kapali" || hal == "servis-yok" || hal == "izin-yok"
	if dil == "en" {
		m := MenuMetni{AcKapat: "Turn Aralık off", TamPencere: "Open full window", Ayarlar: "Settings", Cik: "Quit"}
		if ac {
			m.AcKapat = "Turn Aralık on"
		}
		return m
	}
	m := MenuMetni{AcKapat: "Aralık'ı kapat", TamPencere: "Tam pencerede aç", Ayarlar: "Ayarlar", Cik: "Çık"}
	if ac {
		m.AcKapat = "Aralık'ı aç"
	}
	return m
}
