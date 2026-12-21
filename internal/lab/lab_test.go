package lab

import (
	"context"
	"crypto/tls"
	"math/rand/v2"
	"net"
	"sync"
	"testing"
	"time"

	"aralik/internal/yollar"
	"aralik/internal/yontem"
)

var (
	kayitOnce sync.Once
	kayit     []byte
)

// clientHello gerçek bir ClientHello kaydı üretir (bir kez).
func clientHello(t *testing.T) []byte {
	t.Helper()
	kayitOnce.Do(func() {
		a, b := net.Pipe()
		go func() { tls.Client(a, &tls.Config{ServerName: "yasak.test"}).Handshake() }()
		k, err := yollar.KayitOku(b)
		a.Close()
		b.Close()
		if err == nil {
			kayit = k
		}
	})
	if kayit == nil {
		t.Fatal("ClientHello üretilemedi")
	}
	return kayit
}

func parcalar(t *testing.T, y yontem.Yontem) [][]byte {
	t.Helper()
	return yollar.Parcala(clientHello(t), y)
}

// yeniKural yalnız "ilk kesim 7-12 arası ve en az 3 parça" olan açılışı kaçıran sansürcüdür.
func yeniKural(t *testing.T) func(yontem.Yontem) bool {
	return func(y yontem.Yontem) bool {
		p := parcalar(t, y)
		return len(p) >= 3 && len(p[0]) >= 7 && len(p[0]) <= 12
	}
}

func tohum() []yontem.Yontem {
	var out []yontem.Yontem
	for _, y := range yontem.Temel() {
		if y.Tasima == "dogrudan" && y.Hedef == "dns" {
			out = append(out, y)
		}
	}
	return out
}

func TestAraYeniKurali(t *testing.T) {
	gecer := yeniKural(t)
	for _, y := range tohum() {
		if gecer(y) {
			t.Fatalf("hazırlık: Temel()'deki %s geçmemeli", y.Kimlik())
		}
	}
	cagri := 0
	d := func(_ context.Context, y yontem.Yontem) (int, int, time.Duration) {
		cagri++
		if gecer(y) {
			return 1, 1, 30 * time.Millisecond
		}
		return 0, 1, 30 * time.Millisecond
	}
	sonuc := Ara(context.Background(), tohum(), d, Ayar{Butce: 400, Nufus: 12, Rastgele: rand.New(rand.NewPCG(1, 2))})
	t.Logf("%d deneme, %d aday; en iyi: %+v", cagri, len(sonuc), ilk(sonuc))
	if len(sonuc) == 0 {
		t.Fatal("yeni kurala uyan yöntem bulunamadı")
	}
	for i, a := range sonuc {
		if !gecer(a.Yontem) || a.Puan <= 0 {
			t.Fatalf("geçmeyen ya da puanı sıfır aday döndü: %+v", a)
		}
		if i > 0 && a.Puan > sonuc[i-1].Puan {
			t.Fatalf("iyiden kötüye sıralı değil: %+v", sonuc)
		}
	}
}

func ilk(a []Aday) any {
	if len(a) == 0 {
		return nil
	}
	return a[0].Yontem.Kimlik()
}

// TestAraTohumlarlaGuvenilir aynı aramanın tek bir şanslı tohuma bağlı olmadığını gösterir.
func TestAraTohumlarlaGuvenilir(t *testing.T) {
	gecer := yeniKural(t)
	d := func(_ context.Context, y yontem.Yontem) (int, int, time.Duration) {
		if gecer(y) {
			return 1, 1, 0
		}
		return 0, 1, 0
	}
	bulunan := 0
	const n = 30
	for i := range n {
		if len(Ara(context.Background(), tohum(), d, Ayar{Butce: 400, Rastgele: rand.New(rand.NewPCG(uint64(i), 99))})) > 0 {
			bulunan++
		}
	}
	t.Logf("%d/%d tohumda bulundu", bulunan, n)
	if bulunan < n*9/10 {
		t.Fatalf("arama güvenilir değil: %d/%d", bulunan, n)
	}
}

func TestButce(t *testing.T) {
	for _, butce := range []int{1, 25, 400} {
		cagri := 0
		d := func(context.Context, yontem.Yontem) (int, int, time.Duration) {
			cagri++
			return 0, 1, 0 // hiçbir şey geçmiyor: arama bütçe bitene dek sürer
		}
		Ara(context.Background(), tohum(), d, Ayar{Butce: butce, Rastgele: rand.New(rand.NewPCG(3, 4))})
		if cagri > butce {
			t.Fatalf("bütçe %d aşıldı: %d çağrı", butce, cagri)
		}
	}
	// Varsayılan bütçe 60.
	cagri := 0
	Ara(context.Background(), tohum(), func(context.Context, yontem.Yontem) (int, int, time.Duration) {
		cagri++
		return 0, 1, 0
	}, Ayar{Rastgele: rand.New(rand.NewPCG(3, 4))})
	if cagri > 60 {
		t.Fatalf("varsayılan bütçe 60 olmalı: %d", cagri)
	}
	// İzin yoksa (toplam 0) arama hemen durur.
	cagri = 0
	Ara(context.Background(), tohum(), func(context.Context, yontem.Yontem) (int, int, time.Duration) {
		cagri++
		return 0, 0, 0
	}, Ayar{Butce: 400, Rastgele: rand.New(rand.NewPCG(3, 4))})
	if cagri != 1 {
		t.Fatalf("izin yokken durmalı: %d çağrı", cagri)
	}
}

func TestAyniKimlikIkiKezDenenmez(t *testing.T) {
	gorulen := map[string]bool{}
	Ara(context.Background(), append(tohum(), tohum()...), func(_ context.Context, y yontem.Yontem) (int, int, time.Duration) {
		k := y.Kimlik()
		if gorulen[k] {
			t.Fatalf("%s iki kez denendi", k)
		}
		gorulen[k] = true
		return 0, 1, 0
	}, Ayar{Butce: 400, Rastgele: rand.New(rand.NewPCG(5, 6))})
}

func TestDurgunlukDurur(t *testing.T) {
	// bol:2 geçiyor; daha iyisi (daha az parça) yok: 3 nesil iyileşme olmayınca durmalı.
	cagri := 0
	sonuc := Ara(context.Background(), tohum(), func(_ context.Context, y yontem.Yontem) (int, int, time.Duration) {
		cagri++
		if len(y.Bolme) > 0 {
			return 1, 1, 0
		}
		return 0, 1, 0
	}, Ayar{Butce: 400, Rastgele: rand.New(rand.NewPCG(7, 8))})
	if cagri >= 100 {
		t.Fatalf("iyileşme yokken durmalıydı: %d çağrı", cagri)
	}
	if len(sonuc) == 0 || len(sonuc[0].Yontem.Bolme) != 1 {
		t.Fatalf("en iyi aday tek kesimli olmalı: %+v", ilk(sonuc))
	}
}

func TestPuan(t *testing.T) {
	y := yontem.Dogrudan()
	y.Bolme = []int{1, 40}
	got := puanla(y, 2, 3, 500*time.Millisecond)
	bek := 2.0/3 - 0.02*3 - 0.25
	if d := got - bek; d > 1e-9 || d < -1e-9 {
		t.Fatalf("puan = %v, beklenen %v", got, bek)
	}
}

func gecerliMi(t *testing.T, y yontem.Yontem) {
	t.Helper()
	if err := y.Gecerli(); err != nil {
		t.Fatalf("%+v: %v", y, err)
	}
	if len(y.Bolme) > 5 {
		t.Fatalf("en çok 6 parça: %v", y.Bolme)
	}
	for i, k := range y.Bolme {
		if k < 1 || k > 16000 || (i > 0 && k <= y.Bolme[i-1]) {
			t.Fatalf("kesimler artan ve 1-16000 arası olmalı: %v", y.Bolme)
		}
	}
	switch y.Gecikme {
	case 0, 10 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond:
	default:
		t.Fatalf("gecikme: %v", y.Gecikme)
	}
	if y.Taban != "bas" && y.Taban != "sni" {
		t.Fatalf("taban: %q", y.Taban)
	}
	if y.Hedef != "dns" || y.Tasima != "dogrudan" {
		t.Fatalf("laboratuvar hedefe ve taşımaya dokunmaz: %+v", y)
	}
}

func TestGecersizUretmez(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12))
	havuz := tohum()
	degisti := 0
	for i := range 10000 {
		a := havuz[r.IntN(len(havuz))]
		y := Degistir(a, r)
		gecerliMi(t, y)
		if y.Kimlik() != a.Kimlik() {
			degisti++
		}
		c := Caprazla(y, havuz[r.IntN(len(havuz))], r)
		gecerliMi(t, c)
		havuz = append(havuz, y)
		if len(havuz) > 200 {
			havuz = havuz[100:]
		}
		_ = i
	}
	if degisti < 9000 {
		t.Fatalf("Degistir çoğunlukla yeni yöntem üretmeli: %d/10000", degisti)
	}
}

func TestSinirlayici(t *testing.T) {
	var s Sinirlayici
	t0 := time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC)
	for i := range 60 {
		if !s.Izin(t0.Add(time.Duration(i) * time.Second)) {
			t.Fatalf("%d. deneme reddedildi", i+1)
		}
	}
	if s.Izin(t0.Add(59 * time.Minute)) {
		t.Fatal("61. deneme aynı saatte reddedilmeli")
	}
	if !s.Izin(t0.Add(time.Hour + time.Second)) {
		t.Fatal("bir saat sonra yeniden izin verilmeli")
	}
}
