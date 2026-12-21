package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"aralik/internal/iletisim"
	"aralik/internal/motor"
)

func TestSaglam(t *testing.T) {
	for _, d := range []struct {
		hal   motor.Hal
		kod   string
		ister bool
	}{
		{motor.Calisiyor, "", true},
		{motor.Duraklatildi, "", true}, // kullanıcı güncellemeden önce kapatmış
		{motor.VPNBekliyor, "", true},
		{motor.Hata, "ag-yok", true}, // internet yok: motorun suçu değil
		{motor.Hata, "kart", false},
		{motor.Hata, "", false},
		{"", "", false}, // daha başlamadı
	} {
		if s := saglam(motor.Durum{Hal: d.hal, Kod: d.kod}); s != d.ister {
			t.Errorf("%s/%s: %v", d.hal, d.kod, s)
		}
	}
}

func izinYok(int) (iletisim.Cevap, error) {
	return iletisim.Cevap{}, fmt.Errorf("servise bağlanılamadı: %w", windows.ERROR_ACCESS_DENIED)
}

func TestKayittanBozuk(t *testing.T) {
	for _, d := range []struct {
		kayit string
		ister bool
	}{
		{"", false},
		{"01.01.2026 10:00:00 servis başlıyor, sürüm 0.3.0\r\n01.01.2026 10:00:01 kart açılamadı: x\r\n", true},
		{"01.01.2026 09:00:01 kart açılamadı: eski\n01.01.2026 10:00:00 servis başlıyor, sürüm 0.3.0\n", false},
	} {
		if b := kayittanBozuk([]byte(d.kayit)); b != d.ister {
			t.Errorf("%q: %v", d.kayit, b)
		}
	}
}

func TestDenetle(t *testing.T) {
	cevap := func(hal motor.Hal, kod string) func(int) (iletisim.Cevap, error) {
		return func(int) (iletisim.Cevap, error) {
			return iletisim.Cevap{Tamam: true, Durum: &motor.Durum{Hal: hal, Kod: kod}}, nil
		}
	}
	for _, d := range []struct {
		ad   string
		sor  func(int) (iletisim.Cevap, error)
		kod  int
		kart kartHali
	}{
		{"baştaki hata geçicidir", func(n int) (iletisim.Cevap, error) {
			switch n {
			case 0:
				return iletisim.Cevap{}, iletisim.ErrServisYok
			case 1:
				return cevap(motor.Hata, "kart")(n)
			}
			return cevap(motor.Calisiyor, "")(n)
		}, 0, bilinmiyor},
		{"kart hiç açılmadı", cevap(motor.Hata, "kart"), 1, kartAcik},
		{"servis hiç gelmedi", func(int) (iletisim.Cevap, error) { return iletisim.Cevap{}, iletisim.ErrServisYok }, 1, bilinmiyor},
		{"başka hesap soramaz ama kart açık", izinYok, 0, kartAcik},
		{"başka hesap soramaz, motor kartı açamıyor", izinYok, 1, kartBozuk},
		{"başka hesap soramaz, iz de yok", izinYok, 3, bilinmiyor},
		{"motorun reddi", func(int) (iletisim.Cevap, error) { return iletisim.Cevap{Hata: "olmaz"}, nil }, 1, bilinmiyor},
		{"bozuk cevap", func(int) (iletisim.Cevap, error) { return iletisim.Cevap{}, errors.New("bozuk") }, 1, bilinmiyor},
	} {
		n := -1
		kod := denetle(t.Context(), func(_ context.Context, i iletisim.Istek) (iletisim.Cevap, error) {
			if i.Is != "durum" {
				t.Fatalf("istek: %+v", i)
			}
			n++
			return d.sor(n)
		}, func() kartHali { return d.kart }, 60*time.Millisecond, 5*time.Millisecond)
		if kod != d.kod {
			t.Errorf("%s: kod %d, istenen %d", d.ad, kod, d.kod)
		}
	}
}

func TestOturumSID(t *testing.T) {
	s, err := oturumSID()
	if err != nil {
		t.Skipf("etkileşimli oturum yok: %v", err)
	}
	if !regexp.MustCompile(`^S-1-(5-21|12-1)(-\d+){4}$`).MatchString(s) {
		t.Fatalf("SID %q", s)
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || u.User.Sid.String() != s {
		t.Fatalf("oturum %s, bu süreç %v %v", s, u, err)
	}
	if k := oturumBen(u.User.Sid.String(), s, yukseltilmis()); k == 1 {
		t.Fatal("bu süreç oturumun sahibi olarak çalışıyor")
	}
}

// Yönetici olarak çalıştırılmış sihirbaz paneli kendi yetkisiyle açmamalı: öyle
// açılan panele sıradan yetkili kısayol seslenemiyor, tıklamak bir şey yapmıyor.
func TestOturumBen(t *testing.T) {
	for _, d := range []struct {
		ben, sahip string
		yuksek     bool
		want       int
	}{
		{"S-1-5-21-1", "S-1-5-21-1", false, 0},
		{"S-1-5-21-2", "S-1-5-21-1", true, 1},
		{"S-1-5-21-2", "S-1-5-21-1", false, 1},
		{"S-1-5-21-1", "S-1-5-21-1", true, 2},
		{"S-1-5-21-1", "", false, 1},
	} {
		if k := oturumBen(d.ben, d.sahip, d.yuksek); k != d.want {
			t.Errorf("%+v → %d", d, k)
		}
	}
}
