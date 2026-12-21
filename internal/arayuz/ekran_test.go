package arayuz

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
	"testing"
	"time"

	"aralik/internal/iletisim"
	"aralik/internal/motor"
)

// sahte motor kanalıdır.
type sahte struct {
	mu       sync.Mutex
	durum    motor.Durum
	hata     error
	siteler  []iletisim.SiteBilgi
	surdur   chan iletisim.Cevap // nil: surdur hemen açar
	istekler []string
}

func (s *sahte) Sor(ctx context.Context, i iletisim.Istek) (iletisim.Cevap, error) {
	s.mu.Lock()
	s.istekler = append(s.istekler, i.Is)
	err, ch := s.hata, s.surdur
	s.mu.Unlock()
	if err != nil {
		return iletisim.Cevap{}, err
	}
	switch i.Is {
	case "surdur":
		if ch != nil {
			select {
			case c := <-ch:
				s.yaz(func() { s.durum = *c.Durum })
				return c, nil
			case <-ctx.Done():
				return iletisim.Cevap{}, ctx.Err()
			}
		}
		s.yaz(func() { s.durum.Hal = motor.Calisiyor })
	case "duraklat":
		s.yaz(func() { s.durum.Hal = motor.Duraklatildi })
	case "liste":
		s.mu.Lock()
		defer s.mu.Unlock()
		return iletisim.Cevap{Tamam: true, Siteler: slices.Clone(s.siteler)}, nil
	}
	s.mu.Lock()
	d := s.durum
	s.mu.Unlock()
	return iletisim.Cevap{Tamam: true, Durum: &d}, nil
}

func (s *sahte) yaz(f func()) { s.mu.Lock(); f(); s.mu.Unlock() }

func (s *sahte) sayac(is string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, x := range s.istekler {
		if x == is {
			n++
		}
	}
	return n
}

func kurY(t *testing.T, hal motor.Hal) (*sahte, *Yoklayici) {
	t.Helper()
	s := &sahte{durum: motor.Durum{Hal: hal}}
	return s, &Yoklayici{Kanal: s}
}

func bekleKosul(t *testing.T, f func() bool) {
	t.Helper()
	for son := time.Now().Add(3 * time.Second); !f(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(son) {
			t.Fatal("koşul gerçekleşmedi")
		}
	}
}

func TestHalEslemesi(t *testing.T) {
	for _, d := range []struct {
		d    motor.Durum
		want string
	}{
		{motor.Durum{Hal: motor.Calisiyor}, "acik"},
		{motor.Durum{Hal: motor.Duraklatildi}, "kapali"},
		{motor.Durum{}, "aciliyor"}, // motor yeni başladı, kart daha açılmadı
		{motor.Durum{Hal: motor.VPNBekliyor, VPN: "Proton VPN"}, "vpn"},
		{motor.Durum{Hal: motor.Hata, Kod: "kart"}, "hata"},
		{motor.Durum{Hal: motor.Hata, Kod: "ag-yok"}, "ag-yok"},
	} {
		s, y := kurY(t, d.d.Hal)
		s.durum = d.d
		y.Yokla(context.Background())
		if e := y.Ekran(); e.Hal != d.want || e.VPN != d.d.VPN {
			t.Errorf("%+v → %+v", d.d, e)
		}
	}
}

func TestAcilirkenBekler(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.surdur = make(chan iletisim.Cevap)
	bitti := make(chan error, 1)
	go func() { bitti <- y.Ac(context.Background(), nil) }()
	bekleKosul(t, func() bool { return s.sayac("surdur") == 1 })
	y.Yokla(context.Background()) // motor henüz "duraklatildi" diyor
	if h := y.Ekran().Hal; h != "aciliyor" {
		t.Fatalf("açılırken %q", h)
	}
	s.surdur <- iletisim.Cevap{Tamam: true, Durum: &motor.Durum{Hal: motor.Calisiyor}}
	if err := <-bitti; err != nil {
		t.Fatal(err)
	}
	if h := y.Ekran().Hal; h != "acik" {
		t.Fatalf("açıldıktan sonra %q", h)
	}
}

func TestAcilisSuresiDolarsaHata(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	y.AcilisSuresi = 50 * time.Millisecond
	s.surdur = make(chan iletisim.Cevap) // hiç cevap gelmez
	_ = y.Ac(context.Background(), nil)
	y.Yokla(context.Background())
	if e := y.Ekran(); e.Hal != "hata" || e.Kod != "zaman-asimi" {
		t.Fatalf("%+v", e)
	}
}

func TestAcilamazsaHemenHata(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.surdur = make(chan iletisim.Cevap, 1)
	s.surdur <- iletisim.Cevap{Hata: "sanal kart açılamadı", Durum: &motor.Durum{Hal: motor.Hata, Kod: "kart"}}
	if err := y.Ac(context.Background(), nil); err == nil {
		t.Fatal("hata dönmedi")
	}
	if e := y.Ekran(); e.Hal != "hata" || e.Kod != "kart" {
		t.Fatalf("%+v", e)
	}
}

func TestKapatAcilisiIptalEder(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.surdur = make(chan iletisim.Cevap)
	bitti := make(chan error, 1)
	go func() { bitti <- y.Ac(context.Background(), nil) }()
	bekleKosul(t, func() bool { return s.sayac("surdur") == 1 })
	if err := y.Kapat(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-bitti:
	case <-time.After(3 * time.Second):
		t.Fatal("açılış iptal edilmedi")
	}
	if h := y.Ekran().Hal; h != "kapali" || s.sayac("duraklat") != 1 {
		t.Fatalf("%q, duraklat %d", h, s.sayac("duraklat"))
	}
}

func TestServisYok(t *testing.T) {
	s, y := kurY(t, motor.Calisiyor)
	s.hata = iletisim.ErrServisYok
	y.Yokla(context.Background())
	if h := y.Ekran().Hal; h != "servis-yok" {
		t.Fatalf("%q", h)
	}
	s.yaz(func() { s.hata = nil })
	y.Yokla(context.Background())
	if h := y.Ekran().Hal; h != "acik" {
		t.Fatalf("servis gelince %q", h)
	}
}

func TestIzinYok(t *testing.T) {
	s, y := kurY(t, motor.Calisiyor)
	s.hata = fmt.Errorf("servise bağlanılamadı: %w", fs.ErrPermission)
	y.Yokla(context.Background())
	if h := y.Ekran().Hal; h != "izin-yok" {
		t.Fatalf("%q", h)
	}
}

func TestKanalCevapsiz(t *testing.T) {
	s, y := kurY(t, motor.Calisiyor)
	y.Yokla(context.Background())
	s.hata = fmt.Errorf("servis cevap vermedi: %w", context.DeadlineExceeded)
	for i := range 3 {
		y.Yokla(context.Background())
		want := "acik"
		if i == 2 {
			want = "servis-yok"
		}
		if h := y.Ekran().Hal; h != want {
			t.Fatalf("%d. cevapsızlıkta %q", i+1, h)
		}
	}
}

func TestSayiKume(t *testing.T) {
	s, y := kurY(t, motor.Calisiyor)
	s.durum.Site = 3
	s.siteler = []iletisim.SiteBilgi{{Ad: "discord.com"}, {Ad: "cdn.discordapp.com"}, {Ad: "t24.com.tr"}}
	y.Yokla(context.Background())
	if n := y.Ekran().Sayi; n != 2 {
		t.Fatalf("sayı %d", n)
	}
	y.Yokla(context.Background())
	if n := s.sayac("liste"); n != 1 {
		t.Fatalf("sayı değişmeden liste %d kez istendi", n)
	}
	s.yaz(func() { s.durum.Hal = motor.Duraklatildi })
	y.Yokla(context.Background())
	if n := y.Ekran().Sayi; n != 0 {
		t.Fatalf("kapalıyken sayı %d", n)
	}
}

func TestSiralama(t *testing.T) {
	s, y := kurY(t, motor.Calisiyor)
	an := time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)
	s.siteler = []iletisim.SiteBilgi{
		{Ad: "a.test", Dogrulandi: an.Add(-time.Hour)},
		{Ad: "b.test", Dogrulandi: an, BuAgda: true},
		{Ad: "c.test", Dogrulandi: an.Add(-2 * time.Hour), SonKullanim: an.Add(-time.Minute)},
		{Ad: "cdn.discordapp.com", Dogrulandi: an.Add(-3 * time.Hour), SonKullanim: an.Add(-time.Second), Tur: "sni-sessiz"},
		{Ad: "discord.com", Dogrulandi: an.Add(-4 * time.Hour), BuAgda: true, Tur: "sni-rst", Yontem: "bol:2"},
	}
	l, err := y.Siteler(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var adlar []string
	for _, x := range l {
		adlar = append(adlar, x.Ad)
	}
	if !slices.Equal(adlar, []string{"Discord", "c.test", "b.test", "a.test"}) {
		t.Fatalf("%v", adlar)
	}
	d := l[0]
	if d.Alan != "discord.com" || len(d.Adlar) != 2 || !d.BuAgda || d.Tur != "sni-rst" || d.Yontem != "bol:2" || d.Renk == "" || !d.SonKullanim.Equal(an.Add(-time.Second)) {
		t.Fatalf("küme: %+v", d)
	}
}

func TestYayinSayilariEkranaCikar(t *testing.T) {
	s, y := kurY(t, motor.Calisiyor)
	s.yaz(func() { s.durum.IPTV, s.durum.Yayin, s.durum.YayinEngelli = true, 2, 1 })
	y.Yokla(t.Context())
	if e := y.Ekran(); !e.IPTV || e.Yayin != 2 || e.YayinEngelli != 1 {
		t.Fatalf("%+v", e)
	}
}

func TestYoklamaAraligi(t *testing.T) {
	if aralik(true) != time.Second || aralik(false) != 5*time.Second {
		t.Fatal(aralik(true), aralik(false))
	}
}

func TestHaricKumele(t *testing.T) {
	h := HaricKumele([]string{"discord.gg", "okul.example", "discord.com", "discordapp.net"})
	if len(h) != 2 || h[0].Ad != "Discord" || len(h[0].Adlar) != 3 || h[1].Ad != "okul.example" || h[1].Alan != "okul.example" {
		t.Fatalf("%+v", h)
	}
}

func TestServisYokkenAcilir(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.hata = iletisim.ErrServisYok
	y.Yokla(context.Background())
	var baslarken string
	err := y.Ac(context.Background(), func(ctx context.Context) error {
		y.Yokla(ctx) // servis daha kalkmadı
		baslarken = y.Ekran().Hal
		s.yaz(func() { s.hata = nil })
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if baslarken != "aciliyor" || y.Ekran().Hal != "acik" {
		t.Fatalf("başlarken %q, sonra %q", baslarken, y.Ekran().Hal)
	}
}

func TestServisBaslatilamazsa(t *testing.T) {
	s, y := kurY(t, motor.Duraklatildi)
	s.hata = iletisim.ErrServisYok
	y.Yokla(context.Background())
	if err := y.Ac(context.Background(), func(context.Context) error { return errors.New("erişim engellendi") }); err == nil {
		t.Fatal("hata dönmedi")
	}
	if h := y.Ekran().Hal; h != "servis-yok" {
		t.Fatalf("%q", h)
	}
}

// Son kullanım sırası ad sayısı değişmeden değişir; ekran açılırken istenir.
func TestListeTazelenir(t *testing.T) {
	s, y := kurY(t, motor.Calisiyor)
	an := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	s.durum.Site = 2
	s.siteler = []iletisim.SiteBilgi{{Ad: "a.test", Dogrulandi: an}, {Ad: "b.test", Dogrulandi: an}}
	if !y.Yokla(t.Context()) || y.Yokla(t.Context()) {
		t.Fatal("ilk liste bir kez bildirilmeliydi")
	}
	s.yaz(func() { s.siteler[1].SonKullanim = an.Add(time.Hour) })
	if y.Yokla(t.Context()) {
		t.Fatal("istenmeden tazelendi")
	}
	y.ListeyiTazele()
	if !y.Yokla(t.Context()) || y.Liste()[0].Ad != "b.test" {
		t.Fatalf("%+v", y.Liste())
	}
	y.ListeyiTazele()
	if y.Yokla(t.Context()) {
		t.Fatal("aynı liste yeniden bildirildi")
	}
	s.yaz(func() { s.siteler[0].Dogrulandi = an.Add(2 * time.Hour) })
	y.ListeyiTazele()
	if !y.Yokla(t.Context()) {
		t.Fatal("yeni doğrulama zamanı bildirilmedi")
	}
}

// Listeyi bir pencere kendisi almışsa öbürünün haberi olmaz: yoklama bildirir.
func TestPencereninAldigiListeBildirilir(t *testing.T) {
	s, y := kurY(t, motor.Calisiyor)
	s.durum.Site = 1
	s.siteler = []iletisim.SiteBilgi{{Ad: "a.test"}}
	y.Yokla(t.Context())
	s.yaz(func() { s.siteler = nil; s.durum.Site = 0 })
	if _, err := y.Siteler(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !y.Yokla(t.Context()) {
		t.Fatal("bildirilmedi")
	}
}

// Bildirim üzerine iki pencere listeyi yeniden alır. Bu arada son kullanım
// zamanı ilerlemiş olur; bu yeni bir bildirim doğurursa döngü hiç bitmez.
func TestListeKendiniYenilemez(t *testing.T) {
	s, y := kurY(t, motor.Calisiyor)
	an := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	s.durum.Site = 1
	kullan := func() {
		an = an.Add(time.Second)
		s.yaz(func() { s.siteler = []iletisim.SiteBilgi{{Ad: "a.test", SonKullanim: an}} })
	}
	kullan()
	if !y.Yokla(t.Context()) {
		t.Fatal("ilk liste bildirilmedi")
	}
	for i := range 5 {
		kullan()
		for range 2 { // panel ve tam pencere
			if _, err := y.Siteler(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		if y.Yokla(t.Context()) {
			t.Fatalf("%d. turda yeniden bildirildi", i+1)
		}
	}
	y.ListeyiTazele() // ekran açılırken istenen tazeleme zamanı da bildirir
	kullan()
	if !y.Yokla(t.Context()) {
		t.Fatal("tazeleme bildirilmedi")
	}
}
