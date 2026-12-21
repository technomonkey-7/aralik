package arayuz

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Tam pencerenin en küçük ölçüsü (belge bölüm 5).
const (
	pencereEnAzG = 860
	pencereEnAzY = 560
)

// PencereYeri tam pencerenin son yeri ve boyudur.
type PencereYeri struct {
	X         int `json:"x"`
	Y         int `json:"y"`
	Genislik  int `json:"genislik"`
	Yukseklik int `json:"yukseklik"`
}

// Ayar arayüzün kendi ayarlarıdır (%APPDATA%\Aralik\arayuz.json). Motorun
// ayarları (şifreli DNS, başlangıç) motorda durur.
type Ayar struct {
	Tema      string       `json:"tema"` // sistem, koyu, acik
	Dil       string       `json:"dil"`  // tr, en
	Pencere   *PencereYeri `json:"pencere,omitempty"`
	IlkAcilis bool         `json:"ilkAcilis,omitempty"` // ilk açılışta panel bir kez gösterildi
}

// windowsDilinden ilk açılışın dilidir: Türkçe değilse İngilizce.
func windowsDilinden(d string) string {
	if strings.HasPrefix(strings.ToLower(d), "tr") {
		return "tr"
	}
	return "en"
}

// AyarOku ayarları okur; dosya yoksa ya da bozuksa varsayılanı verir.
// windowsDili ilk açılış içindir ("tr-TR" gibi).
func AyarOku(yol, windowsDili string) Ayar {
	a := Ayar{Tema: "sistem", Dil: windowsDilinden(windowsDili)}
	b, err := os.ReadFile(yol)
	if err != nil {
		return a
	}
	var v Ayar
	if json.Unmarshal(b, &v) != nil {
		return a
	}
	if v.Tema == "koyu" || v.Tema == "acik" || v.Tema == "sistem" {
		a.Tema = v.Tema
	}
	if v.Dil == "tr" || v.Dil == "en" {
		a.Dil = v.Dil
	}
	if p := v.Pencere; p != nil {
		p.Genislik, p.Yukseklik = max(p.Genislik, pencereEnAzG), max(p.Yukseklik, pencereEnAzY)
		a.Pencere = p
	}
	a.IlkAcilis = v.IlkAcilis
	return a
}

// AyarYaz ayarları yazar (önce geçici dosyaya, sonra yerine).
func AyarYaz(yol string, a Ayar) error {
	if err := os.MkdirAll(filepath.Dir(yol), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	gecici := yol + ".yeni"
	if err := os.WriteFile(gecici, b, 0o600); err != nil {
		return err
	}
	return os.Rename(gecici, yol)
}

// IlkDil ilk açılışın dilidir: Windows'un görüntü dillerinden biri ya da bölge
// ayarı Türkçeyse Türkçe (İngilizce Windows kullanan Türkiye'deki kullanıcı da
// Türkçe görsün), değilse İngilizce. AyarOku'ya verilir.
func IlkDil(uiDilleri []string, bolge string) string {
	for _, d := range append(uiDilleri, bolge) {
		if windowsDilinden(d) == "tr" {
			return "tr"
		}
	}
	return "en"
}
