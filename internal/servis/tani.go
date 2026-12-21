package servis

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"aralik/internal/anlat"
	"aralik/internal/hafiza"
	"aralik/internal/motor"
	"aralik/internal/teshis"
)

// Servisin klasöründeki kayıtların adları.
const (
	gunlukDosyasi  = "motor.log"
	ayrintiDosyasi = "ayrinti.log" // site adı içerir (bkz. motor/olay.go)
	cokmeDosyasi   = "cokme.log"
	takilmaDosyasi = "takilma.log" // motor yazar
)

// Tanı dosyası kanaldan tek cevapta geçer (en çok 1 MB): her bölüm sınırlıdır.
const (
	gunlukPayi  = 64 << 10
	ayrintiPayi = 384 << 10
	cokmePayi   = 24 << 10
	takilmaPayi = 48 << 10
	sitePayi    = 1500 // satır
)

// tani "Sorun bildir"in dosyasını oluşturan bilgilerdir. Dosyayı arayüz
// yazar; servis hiçbir yere yollamaz.
type tani struct {
	durum              motor.Durum
	sistem, hat, sayac []string
	testAn             time.Time
	test               []teshis.Sonuc
	siteler            []hafiza.SiteAg
	yayinlar           []string
	klasor             string
	adlar              bool // site adları (kayıtlı siteler ve ayrıntılı kayıt) girsin
}

func (g tani) metin() string {
	var b strings.Builder
	bolum := func(ad string, satirlar []string) {
		fmt.Fprintf(&b, "\n--- %s ---\n", ad)
		for _, s := range satirlar {
			b.WriteString(s + "\n")
		}
	}
	fmt.Fprintf(&b, "Aralık tanı dosyası, %s\n", time.Now().Format("02.01.2006 15:04"))
	fmt.Fprintf(&b, "Sürüm: %s\nDurum: %s", g.durum.Surum, g.durum.Hal)
	if g.durum.Kod != "" {
		fmt.Fprintf(&b, " (%s)", g.durum.Kod)
	}
	b.WriteString("\n")
	for _, s := range g.durum.Ozet() {
		b.WriteString(s + "\n")
	}
	bolum("Bilgisayar", g.sistem)
	bolum("Hat", g.hat)
	bolum("Sayaçlar (motor başladığından beri)", g.sayac)
	if len(g.test) == 0 {
		bolum("Hat testi", []string{"yapılmadı"})
	} else {
		var l []string
		for _, s := range g.test {
			l = append(l, s.Ad+": "+anlat.Tur(s.Tur))
			for _, k := range s.Kanit {
				l = append(l, "  - "+k)
			}
		}
		bolum("Hat testi, "+g.testAn.Local().Format("02.01.2006 15:04"), l)
	}
	if g.adlar {
		var l []string
		for _, s := range g.siteler[:min(len(g.siteler), sitePayi)] {
			satir := fmt.Sprintf("%s  %s  %s  %s", s.Ad, s.Tur, s.Yontem, s.Dogrulandi.Local().Format("02.01.2006 15:04"))
			if !s.BuAgda {
				satir += "  (başka ağda)"
			}
			l = append(l, satir)
		}
		for _, ad := range g.yayinlar {
			l = append(l, ad+"  IPTV sunucusu")
		}
		bolum(fmt.Sprintf("Kayıtlı siteler (%d)", len(g.siteler)), l)
	} else {
		bolum("Kayıtlı siteler", []string{fmt.Sprintf("%d kayıtlı site, adları eklenmedi", len(g.siteler))})
	}
	yol := func(ad string) string { return filepath.Join(g.klasor, ad) }
	bolum("Motor günlüğü", nil)
	b.WriteString(okunan(dosyaSonu(yol(gunlukDosyasi), gunlukPayi)))
	if g.adlar {
		bolum("Ayrıntılı kayıt", nil)
		yeni, err := dosyaSonu(yol(ayrintiDosyasi), ayrintiPayi)
		if len(yeni) < ayrintiPayi {
			eski, _ := dosyaSonu(yol(ayrintiDosyasi+".eski"), ayrintiPayi-len(yeni))
			b.WriteString(eski)
		}
		b.WriteString(okunan(yeni, err))
	}
	for _, d := range []struct {
		ad, dosya string
		pay       int
	}{{"Çökme kaydı", cokmeDosyasi, cokmePayi}, {"Önceki çökme kaydı", cokmeDosyasi + ".eski", cokmePayi}, {"Takılma kaydı", takilmaDosyasi, takilmaPayi}} {
		if s, _ := dosyaBasi(yol(d.dosya), d.pay); s != "" {
			zaman := ""
			if bilgi, err := os.Stat(yol(d.dosya)); err == nil {
				zaman = ", " + bilgi.ModTime().Format("02.01.2006 15:04")
			}
			bolum(d.ad+zaman, nil)
			b.WriteString(s + "\n")
		}
	}
	return b.String()
}

func okunan(s string, err error) string {
	if err != nil {
		return "(okunamadı: " + err.Error() + ")\n"
	}
	return s
}

// dosyaBasi dosyanın en çok n baytlık başıdır: çökmenin nedeni ilk satırlardadır.
func dosyaBasi(yol string, n int) (string, error) { return dosyaOku(yol, n, false) }

// dosyaSonu dosyanın en çok n baytlık sonudur.
func dosyaSonu(yol string, n int) (string, error) { return dosyaOku(yol, n, true) }

func dosyaOku(yol string, n int, sondan bool) (string, error) {
	f, err := os.Open(yol)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if bilgi, err := f.Stat(); err == nil && sondan && bilgi.Size() > int64(n) {
		_, _ = f.Seek(bilgi.Size()-int64(n), io.SeekStart)
	}
	v, err := io.ReadAll(io.LimitReader(f, int64(n)))
	return string(v), err
}
