// Package iletisim motor servisi ile komut satırı (ve arayüz) arasındaki yerel
// kanaldır. Kanal yalnız bu bilgisayardan ve yalnız kurulumu yapan kullanıcıdan
// istek alır. İstekler sabit bir listedendir; dosya yolu, program ya da komut
// taşınmaz.
package iletisim

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"aralik/internal/motor"
	"aralik/internal/yollar"
)

// Istek istemcinin istediği işlemdir. Ad ve Ornek alan adıdır; unut için
// Ad "-hepsi", gizlilik için "sifreli" ya da "ag", baslangic için "acik" ya da
// "kapali", iptv için "acik" ya da "kapali", tani-dosyasi için "siteler" olabilir.
type Istek struct {
	Is    string `json:"is"`
	Ad    string `json:"ad,omitempty"`
	Ornek string `json:"ornek,omitempty"`
}

// Cevap işlemin sonucudur.
type Cevap struct {
	Tamam    bool         `json:"tamam"`
	Hata     string       `json:"hata,omitempty"`
	Satirlar []string     `json:"satirlar,omitempty"` // ekrana yazılacak
	Durum    *motor.Durum `json:"durum,omitempty"`

	// Arayüz için yapılı alanlar; komut satırı Satirlar'ı yazar.
	Siteler  []SiteBilgi `json:"siteler,omitempty"`  // liste
	Tani     *TaniSonuc  `json:"tani,omitempty"`     // tani
	Haricler []string    `json:"haricler,omitempty"` // haric (adsız)
	Metin    string      `json:"metin,omitempty"`    // baslangic, iptv, tani-dosyasi

	Yayinlar []YayinBilgi `json:"yayinlar,omitempty"` // iptv
	Hat      []HatSonucu  `json:"hat,omitempty"`      // hat-testi
}

// HatSonucu hat testindeki bir sitenin engel türüdür (bkz. teshis.Tur).
type HatSonucu struct {
	Ad  string `json:"ad"`
	Tur string `json:"tur"`
}

// YayinBilgi tanınmış bir IPTV yayın sunucusudur; Engelli ise yayın cevapları
// bu ağda yutuluyor ve Aralık açıyordur.
type YayinBilgi struct {
	Ad      string `json:"ad"`
	Engelli bool   `json:"engelli,omitempty"`
}

// SiteBilgi öğrenilmiş bir addır. Bir ad birden çok ağda öğrenildiyse bu ağın
// kaydı verilir; BuAgda yanlışsa kayıt başka ağdandır.
type SiteBilgi struct {
	Ad          string    `json:"ad"`
	Tur         string    `json:"tur,omitempty"`
	Yontem      string    `json:"yontem,omitempty"`
	Dogrulandi  time.Time `json:"dogrulandi,omitzero"`
	BuAgda      bool      `json:"bu_agda,omitempty"`
	SonKullanim time.Time `json:"son_kullanim,omitzero"` // yalnız bellekten
}

// TaniSonuc bir adın kontrol sonucudur. Sonuc: acildi, engelsiz, acilamadi,
// kapali, bilinmiyor.
type TaniSonuc struct {
	Ad     string `json:"ad"`
	Sonuc  string `json:"sonuc"`
	Tur    string `json:"tur,omitempty"`
	Yontem string `json:"yontem,omitempty"`
	SureMs int64  `json:"sure_ms,omitempty"`
}

// ErrServisYok motor servisinin çalışmadığını (kanalın olmadığını) bildirir.
var ErrServisYok = errors.New("Aralık servisi çalışmıyor")

const (
	istekEnFazla = 4 << 10
	cevapEnFazla = 1 << 20
)

// islemler her işlemin Ad'a ne istediğini söyler.
var islemler = map[string]func(i Istek) bool{
	"durum":    adsiz,
	"liste":    adsiz,
	"duraklat": adsiz,
	"surdur":   adsiz,
	// Arayüz Windows oturumu açılınca yollar: "Bilgisayarla birlikte başlat" ayarı uygulanır.
	"oturum-acildi": adsiz,
	"hat-testi":     adsiz,
	"tani":          tekAd,
	"haric-sil":     tekAd,
	"ekle":          func(i Istek) bool { return yollar.AlanAdi(i.Ad) && (i.Ornek == "" || yollar.AlanAdi(i.Ornek)) },
	"haric":         func(i Istek) bool { return adsiz(i) || tekAd(i) },
	"unut":          func(i Istek) bool { return tekAd(i) || i == Istek{Is: i.Is, Ad: "-hepsi"} },
	"baslangic":     acikKapali,
	"iptv":          acikKapali,
	"tani-dosyasi":  func(i Istek) bool { return adsiz(i) || i == Istek{Is: i.Is, Ad: "siteler"} },
	"gizlilik": func(i Istek) bool {
		return adsiz(i) || i.Ornek == "" && (i.Ad == "sifreli" || i.Ad == "ag")
	},
}

func acikKapali(i Istek) bool {
	return adsiz(i) || i.Ornek == "" && (i.Ad == "acik" || i.Ad == "kapali")
}
func adsiz(i Istek) bool { return i.Ad == "" && i.Ornek == "" }
func tekAd(i Istek) bool { return yollar.AlanAdi(i.Ad) && i.Ornek == "" }

func denetle(i Istek) error {
	f, ok := islemler[i.Is]
	if !ok {
		return errors.New("bilinmeyen işlem")
	}
	if !f(i) {
		return errors.New("geçersiz alan adı ya da seçenek")
	}
	return nil
}

// satirOku en çok sinir baytlık tek satırı okuyup v'ye çözer; fazla alan ve fazla veri hatadır.
func satirOku(r io.Reader, sinir int64, v any) error {
	b, err := bufio.NewReader(io.LimitReader(r, sinir)).ReadBytes('\n')
	if err != nil {
		if errors.Is(err, io.EOF) && int64(len(b)) == sinir {
			return errors.New("satır çok uzun")
		}
		return err
	}
	c := json.NewDecoder(bytes.NewReader(b))
	c.DisallowUnknownFields()
	if err := c.Decode(v); err != nil {
		return fmt.Errorf("anlaşılmayan veri: %w", err)
	}
	if _, err := c.Token(); !errors.Is(err, io.EOF) {
		return errors.New("satırda fazla veri var")
	}
	return nil
}

func satirYaz(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

// sidGecerli izin metnine başka bir şey sızmasını önler.
func sidGecerli(s string) bool {
	return strings.HasPrefix(s, "S-1-") && !strings.ContainsFunc(s[1:], func(r rune) bool { return r != '-' && (r < '0' || r > '9') })
}
