package iletisim

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func benimSID(t *testing.T) string {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	return u.User.Sid.String()
}

var kanalNo atomic.Int32

// kur servisi bu kullanıcı adına, kendine özel bir kanalda çalıştırır.
func kur(t *testing.T, isle func(context.Context, Istek) Cevap) string {
	t.Helper()
	yol := fmt.Sprintf(`\\.\pipe\AralikTest-%d-%d`, windows.GetCurrentProcessId(), kanalNo.Add(1))
	ctx, iptal := context.WithCancel(context.Background())
	bitti := make(chan error, 1)
	hazir := make(chan struct{})
	go func() { bitti <- sun(ctx, yol, "D:P(A;;GA;;;"+benimSID(t)+")", isle, func() { close(hazir) }) }()
	select {
	case <-hazir:
	case err := <-bitti:
		t.Fatal(err)
	}
	t.Cleanup(func() {
		iptal()
		select {
		case <-bitti:
		case <-time.After(5 * time.Second):
			t.Error("kanal kapanmadı")
		}
	})
	return yol
}

func herkes(*windows.SID) bool { return true }

func yankila(_ context.Context, i Istek) Cevap {
	return Cevap{Tamam: true, Satirlar: []string{i.Is, i.Ad, i.Ornek}}
}

func TestGidisDonus(t *testing.T) {
	yol := kur(t, yankila)
	for range 3 {
		c, err := sor(context.Background(), yol, herkes, Istek{Is: "ekle", Ad: "roblox.com", Ornek: "www.roblox.com"})
		if err != nil || !c.Tamam || strings.Join(c.Satirlar, " ") != "ekle roblox.com www.roblox.com" {
			t.Fatalf("%+v, %v", c, err)
		}
	}
}

func TestIslemListesi(t *testing.T) {
	var cagri atomic.Int32
	yol := kur(t, func(context.Context, Istek) Cevap { cagri.Add(1); return Cevap{Tamam: true} })
	for _, i := range []Istek{
		{Is: "calistir"}, {Is: ""}, {Is: "Durum"}, {Is: `..\..\x`},
		{Is: "ekle"}, {Is: "ekle", Ad: `..\x.y`}, {Is: "ekle", Ad: "a b.c"}, {Is: "ekle", Ad: strings.Repeat("a", 298) + ".c"},
		{Is: "ekle", Ad: "a.b", Ornek: "x;y"}, {Is: "tani", Ad: "http://a.b/"}, {Is: "unut", Ad: "*.b"},
		{Is: "gizlilik", Ad: "baska"}, {Is: "durum", Ad: "fazla.arg"},
	} {
		c, err := sor(context.Background(), yol, herkes, i)
		if err != nil || c.Tamam || c.Hata == "" {
			t.Errorf("%+v kabul edildi: %+v, %v", i, c, err)
		}
	}
	if cagri.Load() != 0 {
		t.Fatalf("geçersiz istekler işleyiciye ulaştı: %d", cagri.Load())
	}
	for _, i := range []Istek{{Is: "durum"}, {Is: "unut", Ad: "-hepsi"}, {Is: "gizlilik"}, {Is: "gizlilik", Ad: "ag"}, {Is: "haric", Ad: "okul.example"}, {Is: "haric"}} {
		if c, err := sor(context.Background(), yol, herkes, i); err != nil || !c.Tamam {
			t.Errorf("%+v: %+v, %v", i, c, err)
		}
	}
}

func hamSor(t *testing.T, yol, veri string) string {
	t.Helper()
	c, err := winio.DialPipeAccess(context.Background(), yol, erisim)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = c.Write([]byte(veri))
	b := make([]byte, 4096)
	n, _ := c.Read(b)
	return string(b[:n])
}

func TestBozukVeUzunSatir(t *testing.T) {
	var cagri atomic.Int32
	yol := kur(t, func(context.Context, Istek) Cevap { cagri.Add(1); return Cevap{Tamam: true} })
	for ad, v := range map[string]string{
		"uzun":       `{"is":"durum","x":"` + strings.Repeat("a", 5000) + "\"}\n",
		"bozuk":      "{\n",
		"bilinmeyen": `{"is":"durum","komut":"x"}` + "\n",
		"iki nesne":  `{"is":"durum"}{"is":"durum"}` + "\n",
		"ikili":      "\x00\xff\n",
	} {
		if r := hamSor(t, yol, v); strings.Contains(r, `"tamam":true`) {
			t.Errorf("%s kabul edildi: %q", ad, r)
		}
	}
	if cagri.Load() != 0 {
		t.Fatal("bozuk istek işleyiciye ulaştı")
	}
	if c, err := sor(context.Background(), yol, herkes, Istek{Is: "durum"}); err != nil || !c.Tamam {
		t.Fatalf("kanal bozuk isteklerden sonra çalışmıyor: %+v, %v", c, err)
	}
}

func TestSusanlarKanaliTikamaz(t *testing.T) {
	eski := sessizlik
	sessizlik = 300 * time.Millisecond
	t.Cleanup(func() { sessizlik = eski })
	yol := kur(t, yankila)
	for range enCok + 4 {
		ctx, iptal := context.WithTimeout(context.Background(), 2*time.Second)
		if c, err := winio.DialPipeAccess(ctx, yol, erisim); err == nil {
			t.Cleanup(func() { c.Close() })
		}
		iptal()
	}
	son := time.Now().Add(10 * time.Second)
	for {
		c, err := sor(context.Background(), yol, herkes, Istek{Is: "durum"})
		if err == nil && c.Tamam {
			return
		}
		if time.Now().After(son) {
			t.Fatalf("susan istemciler kanalı tıkadı: %v", err)
		}
	}
}

func TestYabanciSahip(t *testing.T) {
	// Kanalı SYSTEM değil bu kullanıcı açtı: istemci hiçbir şey yollamadan vazgeçmeli.
	var cagri atomic.Int32
	yol := kur(t, func(context.Context, Istek) Cevap { cagri.Add(1); return Cevap{Tamam: true} })
	if _, err := sor(context.Background(), yol, sistemMi, Istek{Is: "durum"}); err == nil || errors.Is(err, ErrServisYok) {
		t.Fatalf("yabancı kanalla konuşuldu: %v", err)
	}
	if cagri.Load() != 0 {
		t.Fatal("istek yabancı kanala yollandı")
	}
}

func TestServisYok(t *testing.T) {
	_, err := sor(context.Background(), `\\.\pipe\AralikTest-yok`, sistemMi, Istek{Is: "durum"})
	if !errors.Is(err, ErrServisYok) {
		t.Fatalf("beklenen ErrServisYok, gelen %v", err)
	}
}

func TestIzinler(t *testing.T) {
	// Bu kullanıcı hem sunucu hem istemci olamadığı için izin tanımı okunarak
	// denetlenir; gerçek servisle Görev 16'da sınanır.
	sd, err := windows.SecurityDescriptorFromString(izinler("S-1-5-21-1-2-3-1001"))
	if err != nil {
		t.Fatal(err)
	}
	if sahip, _, err := sd.Owner(); err != nil || !sistemMi(sahip) {
		t.Fatalf("sahip SYSTEM olmalı: %v, %v", sahip, err)
	}
	const ikinciKanal, izinDegistir, sahipOl, sil = 0x4, 0x40000, 0x80000, 0x10000
	if erisim&(ikinciKanal|izinDegistir|sahipOl|sil) != 0 {
		t.Fatalf("kullanıcıya fazla hak veriliyor: %#x", erisim)
	}
	if s := sd.String(); !strings.Contains(s, "D:P(D;;") || strings.Count(s, "(A;") != 2 {
		t.Fatalf("beklenmeyen izin listesi: %s", s)
	}
	if _, err := windows.SecurityDescriptorFromString(izinler("S-1-5-21-1)(A;;GA;;;WD")); err == nil {
		t.Fatal("bozuk SID izin listesine sızdı")
	}
}
