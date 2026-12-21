package main

import (
	"testing"
	"time"

	"aralik/internal/arayuz"
)

type sahtePencere struct {
	x, y, g, yk       int
	buyutulmus, kucuk bool
}

func (p sahtePencere) Position() (int, int) { return p.x, p.y }
func (p sahtePencere) Size() (int, int)     { return p.g, p.yk }
func (p sahtePencere) IsMaximised() bool    { return p.buyutulmus }
func (p sahtePencere) IsMinimised() bool    { return p.kucuk }

func TestPencereninNormalYeriSaklanir(t *testing.T) {
	y := pencereYeri(sahtePencere{x: 40, y: 50, g: 1000, yk: 700})
	if y == nil || *y != (arayuz.PencereYeri{X: 40, Y: 50, Genislik: 1000, Yukseklik: 700}) {
		t.Fatalf("yer = %+v", y)
	}
}

func TestBuyutulmusPencereninYeriSaklanmaz(t *testing.T) {
	if y := pencereYeri(sahtePencere{x: -8, y: -8, g: 2576, yk: 1408, buyutulmus: true}); y != nil {
		t.Fatalf("büyütülmüş ölçü saklandı: %+v", y)
	}
}

func TestKucultulmusPencereninYeriSaklanmaz(t *testing.T) {
	if y := pencereYeri(sahtePencere{x: -32000, y: -32000, g: 160, yk: 28, kucuk: true}); y != nil {
		t.Fatalf("ekran dışı yer saklandı: %+v", y)
	}
}

// Simgeye basınca panel odağı kaybedip gizlenir, tık ondan sonra gelir: panel
// açıkken basmak onu kapatmalı, yeniden açmamalı.
func TestSimgeyeBasmakPaneliAcarYaDaKapatir(t *testing.T) {
	for _, d := range []struct {
		ad            string
		gorunur       bool
		odakGideliden time.Duration
		ister         bool
	}{
		{"kapalıyken açar", false, time.Hour, true},
		{"açıkken kapatır", true, time.Hour, false},
		{"odağı az önce bu tıkla kaybettiyse kapalı kalır", false, 90 * time.Millisecond, false},
		{"odak çoktan gittiyse açar", false, 400 * time.Millisecond, true},
	} {
		if a := tikAcar(d.gorunur, d.odakGideliden); a != d.ister {
			t.Errorf("%s: %v", d.ad, a)
		}
	}
}

// İlk açılışta WebView2 geç hazır olur; o gelmeden pencereyi göstermek
// programı düşürüyordu.
func TestPencereHazirOlmadanAcilmaz(t *testing.T) {
	h := yeniHazir()
	if h.bekle(10 * time.Millisecond) {
		t.Fatal("hazır olmadan geçti")
	}
	go func() {
		time.Sleep(20 * time.Millisecond)
		h.tamam()
		h.tamam() // sayfa yeniden yüklenirse olay bir daha gelir
	}()
	if !h.bekle(5*time.Second) || !h.bekle(0) {
		t.Fatal("hazır olunca geçmedi")
	}
}

func TestAcilisTuru(t *testing.T) {
	for _, d := range []struct {
		args          []string
		oturum, gizli bool
	}{
		{[]string{"aralik-arayuz.exe"}, false, false},
		{[]string{"aralik-arayuz.exe", "--oturum"}, true, true},
		{[]string{"aralik-arayuz.exe", "--oturum", "--gizli"}, false, true}, // güncellemeden sonra
	} {
		if o, g := acilisTuru(d.args); o != d.oturum || g != d.gizli {
			t.Errorf("%v: oturum %v, gizli %v", d.args, o, g)
		}
	}
}
