// Package yontem, ilk TLS paketini engeli aşmak için nasıl yollayacağımızı
// tanımlar ve bu tanımı kısa, kararlı bir kimliğe çevirir.
package yontem

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Yontem tek bir aşma yolunu anlatır.
type Yontem struct {
	Bolme    []int         // ilk TLS kaydının kesim noktaları, artan; boş = bölme yok
	Taban    string        // "bas" (kayıt başı) | "sni" (kesimler alan adının ortasına göre)
	Gecikme  time.Duration // parçalar arası
	KayitBol int           // TLS kaydını bu bayttan iki kayda ayır; 0 = yok
	Hedef    string        // "dns" | "diger-ip" | "kardes"
	Tasima   string        // "dogrudan" | "tunel"
}

// Dogrudan hiçbir şey yapmadan, olduğu gibi bağlanan yöntemi verir.
func Dogrudan() Yontem {
	return Yontem{Taban: "bas", Hedef: "dns", Tasima: "dogrudan"}
}

// Gecerli yöntemin alanlarının tutarlı olup olmadığına bakar.
func (y Yontem) Gecerli() error {
	switch y.Taban {
	case "bas", "sni", "":
	default:
		return fmt.Errorf("bilinmeyen taban %q", y.Taban)
	}
	for i, k := range y.Bolme {
		if i > 0 && k <= y.Bolme[i-1] {
			return fmt.Errorf("kesimler artan olmalı: %v", y.Bolme)
		}
		if y.Taban != "sni" && k < 1 {
			return fmt.Errorf("kayıt başına göre kesim en az 1 olmalı: %d", k)
		}
	}
	if y.KayitBol < 0 {
		return fmt.Errorf("kayıt bölme eksi olamaz: %d", y.KayitBol)
	}
	if y.Gecikme < 0 {
		return fmt.Errorf("gecikme eksi olamaz: %v", y.Gecikme)
	}
	switch y.Hedef {
	case "dns", "diger-ip", "kardes", "":
	default:
		return fmt.Errorf("bilinmeyen hedef %q", y.Hedef)
	}
	switch y.Tasima {
	case "dogrudan", "tunel", "":
	default:
		return fmt.Errorf("bilinmeyen taşıma %q", y.Tasima)
	}
	return nil
}

// Kimlik yöntemin kararlı yazılışıdır: "dogrudan", "bol:2", "bol:1,40;g=20ms",
// "sni:0", "kayit:1", "kardes", "tunel".
func (y Yontem) Kimlik() string {
	var p []string
	if len(y.Bolme) > 0 {
		on := "bol"
		if y.Taban == "sni" {
			on = "sni"
		}
		s := make([]string, len(y.Bolme))
		for i, k := range y.Bolme {
			s[i] = strconv.Itoa(k)
		}
		p = append(p, on+":"+strings.Join(s, ","))
	}
	if y.KayitBol > 0 {
		p = append(p, "kayit:"+strconv.Itoa(y.KayitBol))
	}
	if y.Gecikme > 0 {
		p = append(p, "g="+y.Gecikme.String())
	}
	if y.Hedef != "" && y.Hedef != "dns" {
		p = append(p, "h="+y.Hedef)
	}
	if y.Tasima == "tunel" {
		p = append(p, "t=tunel")
	}
	switch {
	case len(p) == 0:
		return "dogrudan"
	case len(p) == 1 && p[0] == "h=kardes":
		return "kardes"
	case len(p) == 1 && p[0] == "t=tunel":
		return "tunel"
	}
	return strings.Join(p, ";")
}

// Coz Kimlik'in tersidir; bilinmeyen ya da tutarsız kimlikte hata verir.
func Coz(kimlik string) (Yontem, error) {
	y := Dogrudan()
	if kimlik == "" {
		return y, fmt.Errorf("boş yöntem kimliği")
	}
	goruldu := map[string]bool{}
	for _, parca := range strings.Split(kimlik, ";") {
		anahtar := parca
		if i := strings.IndexAny(parca, ":="); i >= 0 {
			anahtar = parca[:i]
		}
		// bol ve sni aynı şeyi (kesimleri) anlatır; birlikte yazılamaz.
		grup := anahtar
		if grup == "bol" || grup == "sni" {
			grup = "kesim"
		}
		if goruldu[grup] {
			return Yontem{}, fmt.Errorf("yöntem kimliğinde %q iki kez geçiyor: %q", anahtar, kimlik)
		}
		goruldu[grup] = true

		deger := ""
		if i := strings.IndexAny(parca, ":="); i >= 0 {
			deger = parca[i+1:]
		}
		switch anahtar {
		case "dogrudan":
		case "kardes":
			y.Hedef = "kardes"
		case "tunel":
			y.Tasima = "tunel"
		case "bol", "sni":
			if anahtar == "sni" {
				y.Taban = "sni"
			}
			for _, s := range strings.Split(deger, ",") {
				k, err := strconv.Atoi(s)
				if err != nil {
					return Yontem{}, fmt.Errorf("kesim sayı değil %q: %q", s, kimlik)
				}
				y.Bolme = append(y.Bolme, k)
			}
		case "kayit":
			k, err := strconv.Atoi(deger)
			if err != nil || k < 1 {
				return Yontem{}, fmt.Errorf("kayıt bölme geçersiz %q: %q", deger, kimlik)
			}
			y.KayitBol = k
		case "g":
			d, err := time.ParseDuration(deger)
			if err != nil {
				return Yontem{}, fmt.Errorf("gecikme geçersiz %q: %q", deger, kimlik)
			}
			y.Gecikme = d
		case "h":
			y.Hedef = deger
		case "t":
			y.Tasima = deger
		default:
			return Yontem{}, fmt.Errorf("bilinmeyen yöntem parçası %q: %q", parca, kimlik)
		}
	}
	if err := y.Gecerli(); err != nil {
		return Yontem{}, fmt.Errorf("%w: %q", err, kimlik)
	}
	return y, nil
}

// Temel denenecek başlangıç listesidir, ucuzdan pahalıya.
func Temel() []Yontem {
	yap := func(f func(*Yontem)) Yontem {
		y := Dogrudan()
		f(&y)
		return y
	}
	liste := []Yontem{
		Dogrudan(),
		yap(func(y *Yontem) { y.Bolme = []int{2} }),
		yap(func(y *Yontem) { y.Bolme = []int{1} }),
		yap(func(y *Yontem) { y.Bolme = []int{3} }),
		yap(func(y *Yontem) { y.Bolme = []int{1, 40} }),
		yap(func(y *Yontem) { y.Taban = "sni"; y.Bolme = []int{0} }),
		yap(func(y *Yontem) { y.KayitBol = 1 }),
		yap(func(y *Yontem) { y.Hedef = "kardes" }),
		// Kardeş adreste de ad engeli olabilir (googletagmanager: IP + SNI).
		yap(func(y *Yontem) { y.Hedef = "kardes"; y.Bolme = []int{2} }),
		yap(func(y *Yontem) { y.Tasima = "tunel" }),
	}
	return liste
}
