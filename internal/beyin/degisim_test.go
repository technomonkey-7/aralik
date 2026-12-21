package beyin

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
)

func TestDegisti(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC)
	acik := func() bool { return true }
	kapali := func() bool { return false }

	t.Run("3 site 10 dk içinde", func(t *testing.T) {
		var iz Izleyici
		iz.Bildir("a.test", false, t0)
		iz.Bildir("b.test", false, t0.Add(4*time.Minute))
		iz.Bildir("c.test", false, t0.Add(9*time.Minute))
		if !iz.Degisti(t0.Add(9*time.Minute), acik) {
			t.Fatal("hat değişti denmeliydi")
		}
		if iz.Degisti(t0.Add(9*time.Minute), kapali) {
			t.Fatal("kontrol siteleri açılmıyorsa (internet yok) değişti denmemeli")
		}
	})
	t.Run("2 site", func(t *testing.T) {
		var iz Izleyici
		iz.Bildir("a.test", false, t0)
		iz.Bildir("b.test", false, t0.Add(time.Minute))
		cagri := 0
		if iz.Degisti(t0.Add(time.Minute), func() bool { cagri++; return true }) {
			t.Fatal("2 site yetmez")
		}
		if cagri != 0 {
			t.Fatal("eşik dolmadan kontrol siteleri denenmemeli")
		}
	})
	t.Run("aynı site 10 kez", func(t *testing.T) {
		var iz Izleyici
		for i := range 10 {
			iz.Bildir("a.test", false, t0.Add(time.Duration(i)*time.Second))
		}
		if iz.Degisti(t0.Add(10*time.Second), acik) {
			t.Fatal("tek site değişim sayılmaz")
		}
	})
	t.Run("3 site 11 dakikaya yayılmış", func(t *testing.T) {
		var iz Izleyici
		iz.Bildir("a.test", false, t0)
		iz.Bildir("b.test", false, t0.Add(5*time.Minute+30*time.Second))
		iz.Bildir("c.test", false, t0.Add(11*time.Minute))
		if iz.Degisti(t0.Add(11*time.Minute), acik) {
			t.Fatal("pencere dışına taşan başarısızlık sayılmamalı")
		}
	})
	t.Run("sonra açılan site sayılmaz", func(t *testing.T) {
		var iz Izleyici
		iz.Bildir("a.test", false, t0)
		iz.Bildir("b.test", false, t0)
		iz.Bildir("c.test", false, t0)
		iz.Bildir("c.test", true, t0.Add(time.Minute))
		if iz.Degisti(t0.Add(time.Minute), acik) {
			t.Fatal("yeniden açılan site başarısız sayılmamalı")
		}
	})
}

// kopukCevirici internetin tümden koptuğu durumu taklit eder.
func kopukCevirici(context.Context, string, string) (net.Conn, error) {
	return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("ağa ulaşılamıyor")}
}

type kopukCozucu struct{}

func (kopukCozucu) Ad() string { return "kopuk" }
func (kopukCozucu) Coz(context.Context, string) ([]netip.Addr, error) {
	return nil, errors.New("ağa ulaşılamıyor")
}

func TestInternetYok(t *testing.T) {
	t.Parallel()
	s := sansurcu.Yeni(t, engel)
	yol := filepath.Join(geciciKlasor(t), "hafiza.json")
	d, err := hafiza.Ac(yol)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Kapat() })
	saat := &sahteSaat{an: time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC)}
	adlar := []string{"a.yasak.test", "b.yasak.test", "c.yasak.test", "d.yasak.test", "e.yasak.test"}
	for _, ad := range adlar {
		if err := d.SiteYaz("ev", hafiza.Site{Ad: ad, Yontem: "bol:2", Tur: "sni-sessiz", Dogrulandi: saat.Simdi()}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.HatEkle("ev", "sni-sessiz", "bol:2", true, 10*time.Millisecond, saat.Simdi()); err != nil {
		t.Fatal(err)
	}
	if err := d.Kaydet(); err != nil {
		t.Fatal(err)
	}
	once, err := os.ReadFile(yol)
	if err != nil {
		t.Fatal(err)
	}

	b := &Beyin{
		T:     &teshis.Teshisci{Cevir: kopukCevirici, Sifreli: kopukCozucu{}, Kok: s.Kok(), ZararsizAd: "zararsiz.test", Sure: 300 * time.Millisecond},
		D:     d,
		Ag:    func() string { return "ev" },
		Saat:  saat.Simdi,
		Bekle: 20 * time.Millisecond,
	}
	kayit := clientHello(t, "a.yasak.test")
	for _, ad := range adlar {
		if _, _, err := b.Bagla(context.Background(), ad, 443, kayit); err == nil {
			t.Fatalf("%s: internet yokken açılmamalı", ad)
		}
	}
	if b.HatDegisti(context.Background()) {
		t.Fatal("internet yokken 'hat değişti' denmemeli")
	}
	b.Bitir()
	sonra, _ := os.ReadFile(yol)
	if !bytes.Equal(once, sonra) {
		t.Fatalf("internet yokken hafıza dosyası değişmemeli\nönce: %s\nsonra: %s", once, sonra)
	}
	if h := d.Hat("ev", "sni-sessiz")["bol:2"]; h.Deneme != 1 {
		t.Fatalf("başarısızlıklar hat bilgisine işlenmemeli: %+v", h)
	}

	// Aynı başarısızlıklar, kontrol siteleri açıkken hat değişimidir: Bagla
	// sonuçları gerçekten izleyiciye gidiyor.
	b.Kontrol = func(context.Context) bool { return true }
	if !b.HatDegisti(context.Background()) {
		t.Fatal("kontrol açıkken 5 kayıtlı site başarısızsa hat değişti denmeli")
	}
}

func TestKontrolVarsayilan(t *testing.T) {
	t.Parallel()
	o := kur(t, engel, 50*time.Millisecond)
	if !o.b.kontrolAcik(context.Background()) {
		t.Fatal("internet varken kontrol açık olmalı")
	}
	var adlar []string
	for _, c := range o.k.liste() {
		adlar = append(adlar, c.adres)
	}
	ex := netip.AddrPortFrom(o.s.Adresler("www.example.com")[0], 443).String()
	if !contains(adlar, ex) {
		t.Fatalf("www.example.com'a el sıkışma denenmeli: %v", adlar)
	}
	o.b.T.Cevir = kopukCevirici
	if o.b.kontrolAcik(context.Background()) {
		t.Fatal("bağlantı kurulamıyorken kontrol kapalı olmalı")
	}
	o.b.T.Cevir = o.k.Cevir
	o.b.T.Sifreli = kopukCozucu{}
	if o.b.kontrolAcik(context.Background()) {
		t.Fatal("şifreli DNS yokken kontrol kapalı olmalı")
	}
}
