// Package arayuz ekranın Go tarafıdır: motoru yoklar, cevabı ekrana uygun
// veriye çevirir, simgeyi ve arayüz ayarlarını tutar. Pencere olmadan sınanır.
package arayuz

import (
	"embed"
	"fmt"
)

// SimgeHal görev çubuğu simgesinin dört halidir (belge bölüm 4, simge sütunu).
type SimgeHal int

const (
	SimgeAcik     SimgeHal = iota // açık kapı, içi ışık dolu
	SimgeKapali                   // kapalı kapı, içi boş
	SimgeBekliyor                 // kapalı kapı, turuncu duraklat rozeti
	SimgeHata                     // kapalı kapı, kırmızı ünlem
)

var simgeAdi = [...]string{"acik", "kapali", "vpn", "hata"}

func (h SimgeHal) String() string { return simgeAdi[h] }

// Simgeler araclar/simge/uret.mjs ile taslağın çiziminden üretilir.
//
//go:embed simge/*.ico
var simgeler embed.FS

// Simge halin .ico dosyasıdır (16, 20, 24, 32 px). acikCubuk açık renkli
// görev çubuğu içindir: çizim koyu olur.
func Simge(h SimgeHal, acikCubuk bool) []byte {
	tema := "koyu"
	if acikCubuk {
		tema = "acik"
	}
	b, err := simgeler.ReadFile(fmt.Sprintf("simge/%s-%s.ico", h, tema))
	if err != nil {
		panic(err) // derlemede gömülü; yoksa program yanlış derlenmiştir
	}
	return b
}
