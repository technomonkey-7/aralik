package arayuz

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"aralik/internal/iletisim"
	"aralik/internal/motor"
)

// Servis "çalışıyor" dese de kanalı biraz sonra açılır: açma isteği kaybolmamalı.
func TestKanalGecAcilirsaBeklenir(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.hata = iletisim.ErrServisYok
	err := y.Ac(context.Background(), func(context.Context) error {
		time.AfterFunc(250*time.Millisecond, func() { s.yaz(func() { s.hata = nil }) })
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if h := y.Ekran().Hal; h != "acik" {
		t.Fatalf("%q", h)
	}
}

func TestKanalHicAcilmazsa(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	y.AcilisSuresi = 300 * time.Millisecond
	s.hata = iletisim.ErrServisYok
	err := y.Ac(context.Background(), func(context.Context) error { return nil })
	if !errors.Is(err, iletisim.ErrServisYok) {
		t.Fatalf("%v", err)
	}
	if h := y.Ekran().Hal; h != "servis-yok" {
		t.Fatalf("%q", h)
	}
}

// acilanServis başlatılınca kanalı gecikmeyle açar.
type acilanServis struct {
	s        *sahte
	calisir  bool
	baslat   atomic.Int32
	gecikme  time.Duration
	baslaHat error
}

func (a *acilanServis) Durdur(context.Context) error { return nil }
func (a *acilanServis) Calisiyor() (bool, error)     { return a.calisir, nil }
func (a *acilanServis) Baslat(context.Context) error {
	a.baslat.Add(1)
	if a.baslaHat != nil {
		return a.baslaHat
	}
	time.AfterFunc(a.gecikme, func() { a.s.yaz(func() { a.s.hata = nil }) })
	return nil
}

func (s *sahte) istenen(is string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.istekler, is)
}

// Oturum açılırken Aralık'ı motorun ayarı açar ya da kapalı bırakır; arayüz
// kendiliğinden "aç" demez.
func TestOturumAcilirkenAyarKararVerir(t *testing.T) {
	for _, calisir := range []bool{true, false} {
		s, y := kurY(t, motor.Duraklatildi)
		s.hata = iletisim.ErrServisYok
		a := &acilanServis{s: s, calisir: calisir, gecikme: 150 * time.Millisecond}
		if err := y.Basla(context.Background(), a, true); err != nil {
			t.Fatal(err)
		}
		if s.istenen("surdur") || !s.istenen("oturum-acildi") || a.baslat.Load() != 1 {
			t.Fatalf("çalışır=%v: %v, başlat %d", calisir, s.istekler, a.baslat.Load())
		}
		if h := y.Ekran().Hal; h != "kapali" {
			t.Fatalf("%q", h)
		}
	}
}

func TestOturumAcilirkenServisBaslamazsa(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.hata = iletisim.ErrServisYok
	a := &acilanServis{s: s, baslaHat: errors.New("devre dışı")}
	if err := y.Basla(context.Background(), a, true); err == nil {
		t.Fatal("hata dönmedi")
	}
	y.Yokla(context.Background())
	if h := y.Ekran().Hal; h != "servis-yok" {
		t.Fatalf("%q", h)
	}
}

// Kullanıcı bu sırada düğmeye basarsa onun dediği olur.
func TestOturumAcilirkenKullaniciKazanir(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.hata = iletisim.ErrServisYok
	a := &acilanServis{s: s, gecikme: time.Hour}
	bitti := make(chan error, 1)
	go func() { bitti <- y.Basla(context.Background(), a, true) }()
	bekleKosul(t, func() bool { return a.baslat.Load() == 1 && y.Ekran().Hal == "aciliyor" })
	s.yaz(func() { s.hata = nil; s.surdur = make(chan iletisim.Cevap) })
	ac := make(chan error, 1)
	go func() { ac <- y.Ac(context.Background(), nil) }()
	s.surdur <- iletisim.Cevap{Tamam: true, Durum: &motor.Durum{Hal: motor.Calisiyor}}
	if err := <-ac; err != nil {
		t.Fatal(err)
	}
	<-bitti
	if h := y.Ekran().Hal; h != "acik" {
		t.Fatalf("%q", h)
	}
}

// Çık'tan sonra Başlat menüsünden açmak Aralık'ı da açar; çalışan servise dokunulmaz.
func TestElleAcilis(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.hata = iletisim.ErrServisYok
	a := &acilanServis{s: s}
	if err := y.Basla(context.Background(), a, false); err != nil {
		t.Fatal(err)
	}
	if h := y.Ekran().Hal; h != "acik" || s.istenen("oturum-acildi") {
		t.Fatalf("%q %v", h, s.istekler)
	}

	s, y = kurY(t, motor.Duraklatildi)
	a = &acilanServis{s: s, calisir: true}
	if err := y.Basla(context.Background(), a, false); err != nil {
		t.Fatal(err)
	}
	if len(s.istekler) != 0 || a.baslat.Load() != 0 {
		t.Fatalf("çalışan servise dokunuldu: %v", s.istekler)
	}
}

// Servis başlarken "kapat" denirse kanal açılınca motora iletilir; yoksa motor
// kalkınca Aralık kullanıcıya rağmen açılır.
func TestKapatServisBaslarkenKaybolmaz(t *testing.T) {
	for ad, ac := range map[string]func(*Yoklayici, *acilanServis) error{
		"oturum açılırken": func(y *Yoklayici, a *acilanServis) error { return y.Basla(context.Background(), a, true) },
		"elle açarken":     func(y *Yoklayici, a *acilanServis) error { return y.Ac(context.Background(), a.Baslat) },
	} {
		s, y := kurY(t, motor.Calisiyor)
		s.hata = iletisim.ErrServisYok
		a := &acilanServis{s: s, gecikme: 400 * time.Millisecond}
		bitti := make(chan error, 1)
		go func() { bitti <- ac(y, a) }()
		bekleKosul(t, func() bool { return a.baslat.Load() == 1 && y.Ekran().Hal == "aciliyor" })
		kapandi := make(chan error, 1)
		go func() { kapandi <- y.Kapat(context.Background()) }()
		bekleKosul(t, func() bool { return y.Ekran().Hal == "kapali" })
		y.Yokla(context.Background())
		if h := y.Ekran().Hal; h != "kapali" {
			t.Errorf("%s: beklerken %q", ad, h)
		}
		if err := <-kapandi; err != nil {
			t.Errorf("%s: %v", ad, err)
		}
		<-bitti
		s.mu.Lock()
		ilk := slices.Index(s.istekler, "duraklat") // öncekiler daha açılmamış kanala sorulmuştu
		sonra := ilk >= 0 && !slices.Contains(s.istekler[ilk:], "surdur") && !slices.Contains(s.istekler[ilk:], "oturum-acildi")
		hal := s.durum.Hal
		s.mu.Unlock()
		if !sonra || hal != motor.Duraklatildi || y.Ekran().Hal != "kapali" {
			t.Errorf("%s: %v, ekran %q", ad, s.istekler, y.Ekran().Hal)
		}
	}
}

// Kapatma beklerken yeniden "aç" denirse son söz odur.
func TestKapatBeklerkenAc(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.hata = iletisim.ErrServisYok
	a := &acilanServis{s: s, gecikme: 400 * time.Millisecond}
	go func() { _ = y.Ac(context.Background(), a.Baslat) }()
	bekleKosul(t, func() bool { return a.baslat.Load() == 1 })
	kapandi := make(chan error, 1)
	go func() { kapandi <- y.Kapat(context.Background()) }()
	bekleKosul(t, func() bool { return y.Ekran().Hal == "kapali" })
	if err := y.Ac(context.Background(), a.Baslat); err != nil {
		t.Fatal(err)
	}
	if err := <-kapandi; err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	son := s.istekler[len(s.istekler)-1]
	s.mu.Unlock()
	if h := y.Ekran().Hal; h != "acik" || son != "surdur" {
		t.Fatalf("%q, son istek %s", h, son)
	}
}

// Kullanıcı Aralık'ı Windows'un açılış kaydından önce açtıysa kayıt ikinci kez
// başlatır: ayar yine uygulanır, ama kullanıcının bu arada dediği ezilmez.
func TestGecGelenOturum(t *testing.T) {
	kur := func() (*sahte, *Yoklayici, *acilanServis) {
		s, y := kurY(t, motor.Duraklatildi)
		return s, y, &acilanServis{s: s, calisir: true}
	}
	oturum := func(y *Yoklayici, a *acilanServis) {
		t.Helper()
		if err := y.Basla(context.Background(), a, true); err != nil {
			t.Fatal(err)
		}
	}
	s, y, a := kur()
	_ = y.Basla(context.Background(), a, false)
	oturum(y, a)
	oturum(y, a)
	if n := s.sayac("oturum-acildi"); n != 1 {
		t.Errorf("elle açıştan sonra %d kez", n)
	}
	s, y, a = kur()
	_ = y.Ac(context.Background(), nil)
	oturum(y, a)
	if s.istenen("oturum-acildi") {
		t.Error("kullanıcının açması ezildi")
	}
	s, y, a = kur()
	_ = y.Kapat(context.Background())
	oturum(y, a)
	if s.istenen("oturum-acildi") {
		t.Error("kullanıcının kapatması ezildi")
	}
}
