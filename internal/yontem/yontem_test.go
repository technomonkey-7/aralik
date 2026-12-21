package yontem

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestKimlikGidisDonus(t *testing.T) {
	goruldu := map[string]bool{}
	for _, y := range Temel() {
		k := y.Kimlik()
		if goruldu[k] {
			t.Errorf("kimlik tekrarlandı: %q", k)
		}
		goruldu[k] = true
		g, err := Coz(k)
		if err != nil {
			t.Fatalf("Coz(%q): %v", k, err)
		}
		if !reflect.DeepEqual(g, y) {
			t.Errorf("Coz(%q) = %+v, istenen %+v", k, g, y)
		}
	}
}

func TestTemelSirasi(t *testing.T) {
	var kimlikler []string
	for _, y := range Temel() {
		kimlikler = append(kimlikler, y.Kimlik())
	}
	if son := kimlikler[len(kimlikler)-1]; son != "tunel" {
		t.Errorf("tünel en son olmalı: %q", son)
	}
	ilk := strings.Join(kimlikler[:4], " ")
	if ilk != "dogrudan bol:2 bol:1 bol:3" {
		t.Fatalf("ilk dört = %q", ilk)
	}
	for _, k := range []string{"bol:1,40", "sni:0", "kayit:1", "kardes", "bol:2;h=kardes", "tunel"} {
		var bulundu bool
		for _, g := range kimlikler {
			bulundu = bulundu || g == k
		}
		if !bulundu {
			t.Errorf("Temel() içinde %q yok", k)
		}
	}
}

func TestKimlikBicimi(t *testing.T) {
	y := Dogrudan()
	y.Bolme = []int{1, 40}
	y.Gecikme = 20 * time.Millisecond
	if k := y.Kimlik(); k != "bol:1,40;g=20ms" {
		t.Errorf("kimlik = %q", k)
	}
	y.Hedef = "diger-ip"
	y.Tasima = "tunel"
	y.KayitBol = 1
	k := y.Kimlik()
	if k != "bol:1,40;kayit:1;g=20ms;h=diger-ip;t=tunel" {
		t.Errorf("kimlik = %q", k)
	}
	g, err := Coz(k)
	if err != nil || !reflect.DeepEqual(g, y) {
		t.Errorf("gidiş-dönüş: %+v, %v", g, err)
	}
}

func TestCozHata(t *testing.T) {
	for _, k := range []string{"", "bilinmeyen", "bol:", "bol:0", "bol:5,3", "bol:x", "kayit:0", "g=abc", "h=yok", "t=yok", "bol:1;sni:0", "bol:1;bol:2"} {
		if _, err := Coz(k); err == nil {
			t.Errorf("Coz(%q) hata vermeliydi", k)
		}
	}
}
