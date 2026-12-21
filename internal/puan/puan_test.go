package puan

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"aralik/internal/yontem"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func TestSolma(t *testing.T) {
	s := Sayac{Basari: 10, Deneme: 10, Son: t0}
	f := s.Solmus(t0.Add(72 * time.Hour))
	if math.Abs(f.Deneme-5) > 1e-9 || math.Abs(f.Basari-5) > 1e-9 {
		t.Fatalf("Deneme=%v Basari=%v, 5 bekleniyordu", f.Deneme, f.Basari)
	}
	s.Ekle(true, 100*time.Millisecond, t0.Add(72*time.Hour))
	if math.Abs(s.Deneme-6) > 1e-9 || math.Abs(s.Basari-6) > 1e-9 {
		t.Fatalf("Ekle sonrası Deneme=%v Basari=%v, 6 bekleniyordu", s.Deneme, s.Basari)
	}
}

func TestEkleIlkVeBasarisiz(t *testing.T) {
	var s Sayac
	s.Ekle(false, time.Second, t0)
	if s.Deneme != 1 || s.Basari != 0 || s.GecikmeMs != 0 || !s.Son.Equal(t0) {
		t.Fatalf("beklenmeyen: %+v", s)
	}
	s.Ekle(true, 200*time.Millisecond, t0)
	if s.GecikmeMs != 200 {
		t.Fatalf("ilk başarıda gecikme 200 olmalı: %v", s.GecikmeMs)
	}
	s.Ekle(true, 400*time.Millisecond, t0)
	if math.Abs(s.GecikmeMs-260) > 1e-9 {
		t.Fatalf("üstel ortalama 260 olmalı: %v", s.GecikmeMs)
	}
}

func TestAltSira(t *testing.T) {
	a := Sayac{Basari: 1, Deneme: 1, Son: t0}
	b := Sayac{Basari: 20, Deneme: 20, Son: t0}
	c := Sayac{Basari: 18, Deneme: 20, Son: t0}
	if !(a.Alt(t0) < b.Alt(t0)) {
		t.Fatalf("1/1 < 20/20 olmalı: %v %v", a.Alt(t0), b.Alt(t0))
	}
	if !(c.Alt(t0) > a.Alt(t0)) {
		t.Fatalf("18/20 > 1/1 olmalı: %v %v", c.Alt(t0), a.Alt(t0))
	}
}

func TestCanliTunelSon(t *testing.T) {
	tunel := yontem.Dogrudan()
	tunel.Tasima = "tunel"
	bolme := yontem.Dogrudan()
	bolme.Bolme = []int{2}
	s1 := Sayac{Basari: 20, Deneme: 20, Son: t0}
	s2 := Sayac{Basari: 12, Deneme: 20, Son: t0}
	if !(Canli(s1, tunel, t0) < Canli(s2, bolme, t0)) {
		t.Fatalf("tünel sonda olmalı: %v %v", Canli(s1, tunel, t0), Canli(s2, bolme, t0))
	}
}

func TestOrnekAraligiVeOrtalama(t *testing.T) {
	s := Sayac{Basari: 18, Deneme: 20, Son: t0}
	r := rand.New(rand.NewPCG(1, 2))
	var top float64
	const n = 20000
	for i := 0; i < n; i++ {
		x := s.Ornek(t0, r)
		if x < 0 || x > 1 {
			t.Fatalf("örnek aralık dışı: %v", x)
		}
		top += x
	}
	ort := top / n
	if math.Abs(ort-19.0/22.0) > 0.01 {
		t.Fatalf("ortalama %v, 19/22 yakını bekleniyordu", ort)
	}
	// a<1 olmayan ama küçük parametrelerde de çalışmalı.
	var z Sayac
	for i := 0; i < 100; i++ {
		if x := z.Ornek(t0, r); x < 0 || x > 1 || math.IsNaN(x) {
			t.Fatalf("geçersiz örnek %v", x)
		}
	}
}

// Gecikme ortalaması zamanla solmaz: eski bir yöntem yalnız eski olduğu için hızlı görünmemeli.
func TestGecikmeSolmaz(t *testing.T) {
	t0 := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	var s Sayac
	s.Ekle(true, 800*time.Millisecond, t0)
	if g := s.Solmus(t0.Add(30 * 24 * time.Hour)).GecikmeMs; g != 800 {
		t.Fatalf("30 gün sonra gecikme %v ms, 800 olmalı", g)
	}
	s.Ekle(true, 200*time.Millisecond, t0.Add(30*24*time.Hour))
	if s.GecikmeMs != 0.7*800+0.3*200 {
		t.Fatalf("ortalama %v", s.GecikmeMs)
	}
}
