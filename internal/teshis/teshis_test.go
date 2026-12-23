package teshis

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"aralik/internal/cozucu"
	"aralik/internal/sansurcu"
	"aralik/internal/yontem"
)

// Süreler: sessizlik bekleyen testler kısa süre kullanır (cevap gelmeyeceği
// kesin); cevap bekleyen testler, yük altında (-race, paralel paketler) bile
// cevabı kaçırmasın diye uzun süre kullanır. Hızlı cevap uzun süreyi beklemez.
const (
	kisaSure = 300 * time.Millisecond
	uzunSure = time.Second
)

func yeniTeshisci(s *sansurcu.Sansurcu, sure time.Duration) *Teshisci {
	return &Teshisci{
		Cevir:      s.Cevir,
		Sifreli:    s,
		Duz:        s.DuzCozucu(),
		Kok:        s.Kok(),
		ZararsizAd: "zararsiz.test",
		Sure:       sure,
	}
}

// tekIP şifreli DNS'in yalnız ilk adresi verdiği durumu taklit eder
// (oauth2.googleapis.com gibi tek IP'li adlar).
type tekIP struct{ s *sansurcu.Sansurcu }

func (t tekIP) Ad() string { return "tek-ip" }
func (t tekIP) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	a, err := t.s.Coz(ctx, ad)
	if len(a) > 1 {
		a = a[:1]
	}
	return a, err
}

type bozukCozucu struct{}

func (bozukCozucu) Ad() string { return "bozuk" }
func (bozukCozucu) Coz(context.Context, string) ([]netip.Addr, error) {
	return nil, errors.New("zaman aşımı")
}

func kanitVar(t *testing.T, s Sonuc) {
	t.Helper()
	if len(s.Kanit) == 0 {
		t.Fatalf("%s: Kanıt boş", s.Ad)
	}
	for _, k := range s.Kanit {
		if strings.TrimSpace(k) == "" {
			t.Fatalf("%s: boş kanıt satırı: %q", s.Ad, s.Kanit)
		}
	}
}

func TestBak(t *testing.T) {
	t.Parallel()
	durumlar := []struct {
		ad    string
		kural sansurcu.Kural
		hazir func(s *sansurcu.Sansurcu, ad string)
		bek   Tur
		sure  time.Duration // 0 = uzunSure
	}{
		{"serbest.test", sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: sansurcu.Superonline()}, nil, Acik, 0},
		{"yasak.test", sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: sansurcu.Superonline()}, nil, SNISessiz, 0},
		{"yasak.test", sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "rst"}, nil, SNIRST, 0},
		{"yasak.test", sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "ip"}, nil, IPEngeli, 0},
		{"yasak.test", sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sahte-sertifika"}, nil, SahteSertifika, 0},
		{"zehir.test", sansurcu.Kural{}, func(s *sansurcu.Sansurcu, ad string) {
			s.Zehirle(ad, netip.MustParseAddr("127.0.0.1"))
		}, DNSEngeli, 0},
		{"olu.test", sansurcu.Kural{}, func(s *sansurcu.Sansurcu, ad string) { s.Kapat(ad) }, SiteKapali, kisaSure},
	}
	for _, d := range durumlar {
		t.Run(string(d.bek), func(t *testing.T) {
			t.Parallel()
			s := sansurcu.Yeni(t, d.kural)
			if d.hazir != nil {
				d.hazir(s, d.ad)
			}
			sure := d.sure
			if sure == 0 {
				sure = uzunSure
			}
			son := yeniTeshisci(s, sure).Bak(context.Background(), d.ad)
			t.Logf("%s → %s\n  %s", d.ad, son.Tur, strings.Join(son.Kanit, "\n  "))
			if son.Tur != d.bek {
				t.Fatalf("%s: tür = %q, beklenen %q; kanıt: %q", d.ad, son.Tur, d.bek, son.Kanit)
			}
			if son.Ad != d.ad {
				t.Errorf("Ad = %q", son.Ad)
			}
			if fmt.Sprint(son.IPler) != fmt.Sprint(s.Adresler(d.ad)) {
				t.Errorf("IPler = %v, beklenen %v", son.IPler, s.Adresler(d.ad))
			}
			kanitVar(t, son)
		})
	}
}

func TestSiteKapaliEngelDegil(t *testing.T) {
	t.Parallel()
	t.Run("her şey sessiz", func(t *testing.T) {
		t.Parallel()
		s := sansurcu.Yeni(t, sansurcu.Kural{})
		s.Kapat("olu.test")
		son := yeniTeshisci(s, kisaSure).Bak(context.Background(), "olu.test")
		if son.Tur != SiteKapali && son.Tur != Bilinmiyor {
			t.Fatalf("tür = %q; kanıt %q", son.Tur, son.Kanit)
		}
		kanitVar(t, son)
	})
	t.Run("tek IP TCP'de ölü, başka yol yok", func(t *testing.T) {
		t.Parallel()
		s := sansurcu.Yeni(t, sansurcu.Kural{Yasak: []string{"tek.test"}, Tepki: "ip"})
		te := yeniTeshisci(s, kisaSure)
		te.Sifreli = tekIP{s}
		son := te.Bak(context.Background(), "tek.test")
		if son.Tur == IPEngeli {
			t.Fatalf("kanıt yokken ip denmemeli; kanıt %q", son.Kanit)
		}
		if son.Tur != SiteKapali && son.Tur != Bilinmiyor {
			t.Fatalf("tür = %q; kanıt %q", son.Tur, son.Kanit)
		}
		kanitVar(t, son)
	})
	t.Run("tek IP ölü, kardeş adres açık", func(t *testing.T) {
		t.Parallel()
		const ad = "oauth2.googleapis.com"
		s := sansurcu.Yeni(t, sansurcu.Kural{Yasak: []string{ad}, Tepki: "ip"})
		te := yeniTeshisci(s, uzunSure)
		te.Sifreli = tekIP{s}
		son := te.Bak(context.Background(), ad)
		if son.Tur != IPEngeli {
			t.Fatalf("tür = %q; kanıt %q", son.Tur, son.Kanit)
		}
		if !strings.Contains(strings.Join(son.Kanit, "\n"), "www.googleapis.com") {
			t.Errorf("kanıt kardeş adı anmalı: %q", son.Kanit)
		}
	})
}

func TestDene(t *testing.T) {
	t.Parallel()
	sessiz := sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: sansurcu.Superonline()}
	bol2 := yontem.Dogrudan()
	bol2.Bolme = []int{2}
	durumlar := []struct {
		ad    string
		kural sansurcu.Kural
		ip    int
		y     yontem.Yontem
		bek   string
	}{
		{"serbest.test", sessiz, 0, yontem.Dogrudan(), DurumAcik},
		{"yasak.test", sessiz, 0, yontem.Dogrudan(), DurumSessiz},
		{"yasak.test", sessiz, 0, bol2, DurumAcik},
		{"yasak.test", sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "rst"}, 0, yontem.Dogrudan(), DurumRST},
		{"yasak.test", sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "ip"}, 0, yontem.Dogrudan(), DurumIP},
		{"yasak.test", sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "ip"}, 1, yontem.Dogrudan(), DurumAcik},
		{"yasak.test", sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sahte-sertifika"}, 0, yontem.Dogrudan(), DurumSahte},
	}
	for _, d := range durumlar {
		t.Run(d.ad+"/"+d.kural.Tepki+"/"+d.y.Kimlik()+"/"+d.bek, func(t *testing.T) {
			t.Parallel()
			s := sansurcu.Yeni(t, d.kural)
			sure := 2 * uzunSure
			if d.bek == DurumSessiz || d.bek == DurumIP {
				sure = kisaSure
			}
			dn := yeniTeshisci(s, sure).Dene(context.Background(), d.ad, s.Adresler(d.ad)[d.ip], d.y)
			if dn.Durum != d.bek {
				t.Fatalf("durum = %q, beklenen %q", dn.Durum, d.bek)
			}
			var sifir [32]byte
			sertBekle := d.bek == DurumAcik || d.bek == DurumSahte
			if sertBekle && dn.Sertifika == sifir {
				t.Error("sertifika özeti boş")
			}
			if !sertBekle && dn.Sertifika != sifir {
				t.Error("sertifika görülmediği hâlde özet dolu")
			}
			// Windows'ta saat milisaniyenin altını ayırt etmez: bellek içi bağlantıda
			// anında gelen cevap 0 ölçülebilir. Bekleyen durumlar en az süre kadar sürer.
			if dn.Sure < 0 || ((d.bek == DurumSessiz || d.bek == DurumIP) && dn.Sure < sure) {
				t.Errorf("süre yanlış ölçülmüş: %v (zaman aşımı %v)", dn.Sure, sure)
			}
		})
	}

	t.Run("aynı sunucu aynı özet", func(t *testing.T) {
		t.Parallel()
		s := sansurcu.Yeni(t, sessiz)
		te := yeniTeshisci(s, 2*uzunSure)
		ip := s.Adresler("yasak.test")[0]
		a := te.Dene(context.Background(), "yasak.test", ip, bol2)
		b := te.Dene(context.Background(), "yasak.test", ip, bol2)
		if a.Durum != DurumAcik || a.Sertifika != b.Sertifika {
			t.Fatalf("a=%+v b=%+v", a, b)
		}
	})
	t.Run("bozuk sertifika", func(t *testing.T) {
		t.Parallel()
		s := sansurcu.Yeni(t, sansurcu.Kural{})
		te := yeniTeshisci(s, 2*uzunSure)
		te.Kok = x509.NewCertPool() // test kökü tanınmıyor
		dn := te.Dene(context.Background(), "serbest.test", s.Adresler("serbest.test")[0], yontem.Dogrudan())
		if dn.Durum != DurumBozuk {
			t.Fatalf("durum = %q", dn.Durum)
		}
		var sifir [32]byte
		if dn.Sertifika == sifir {
			t.Error("doğrulanmamış sertifikanın özeti de tutulmalı")
		}
	})
	t.Run("tünel yok", func(t *testing.T) {
		t.Parallel()
		s := sansurcu.Yeni(t, sansurcu.Kural{})
		te := yeniTeshisci(s, 2*uzunSure)
		y := yontem.Dogrudan()
		y.Tasima = "tunel"
		if dn := te.Dene(context.Background(), "a.test", s.Adresler("a.test")[0], y); dn.Durum != DurumYok {
			t.Fatalf("durum = %q", dn.Durum)
		}
	})
	t.Run("tünel kullanılır", func(t *testing.T) {
		t.Parallel()
		s := sansurcu.Yeni(t, sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "ip"})
		tunelUcu := sansurcu.Yeni(t, sansurcu.Kural{}) // engelsiz bir çıkış
		te := yeniTeshisci(s, 2*uzunSure)
		te.Kok = tunelUcu.Kok()
		var sayi int
		var mu sync.Mutex
		te.Tunel = func(ctx context.Context, ag, adres string) (net.Conn, error) {
			mu.Lock()
			sayi++
			mu.Unlock()
			return tunelUcu.Cevir(ctx, ag, adres)
		}
		y := yontem.Dogrudan()
		y.Tasima = "tunel"
		dn := te.Dene(context.Background(), "yasak.test", s.Adresler("yasak.test")[0], y)
		if dn.Durum != DurumAcik || sayi != 1 {
			t.Fatalf("durum = %q, tünel çağrısı = %d", dn.Durum, sayi)
		}
	})
	t.Run("iptal", func(t *testing.T) {
		t.Parallel()
		s := sansurcu.Yeni(t, sansurcu.Kural{})
		ctx, iptal := context.WithCancel(context.Background())
		iptal()
		dn := yeniTeshisci(s, kisaSure).Dene(ctx, "a.test", s.Adresler("a.test")[0], yontem.Dogrudan())
		if dn.Durum != DurumIptal {
			t.Fatalf("durum = %q", dn.Durum)
		}
	})
}

func TestBozukSertifikaEngelDegil(t *testing.T) {
	t.Parallel()
	s := sansurcu.Yeni(t, sansurcu.Kural{})
	te := yeniTeshisci(s, 2*uzunSure)
	te.Kok = x509.NewCertPool()
	son := te.Bak(context.Background(), "kendi-sorunu.test")
	if son.Tur != Acik {
		t.Fatalf("tür = %q; kanıt %q", son.Tur, son.Kanit)
	}
	if !strings.Contains(strings.Join(son.Kanit, "\n"), "sertifika") {
		t.Errorf("kanıt sertifikayı anmalı: %q", son.Kanit)
	}
}

func TestSifreliDNSYok(t *testing.T) {
	t.Parallel()
	s := sansurcu.Yeni(t, sansurcu.Kural{})
	te := yeniTeshisci(s, 2*uzunSure)
	te.Sifreli = bozukCozucu{}
	son := te.Bak(context.Background(), "a.test")
	if son.Tur != Bilinmiyor {
		t.Fatalf("tür = %q", son.Tur)
	}
	if !strings.Contains(strings.Join(son.Kanit, "\n"), "Şifreli DNS cevap vermedi") {
		t.Errorf("kanıt = %q", son.Kanit)
	}
}

func TestIptalEdilenBak(t *testing.T) {
	t.Parallel()
	s := sansurcu.Yeni(t, sansurcu.Kural{})
	s.Kapat("olu.test")
	ctx, iptal := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer iptal()
	basla := time.Now()
	son := yeniTeshisci(s, kisaSure).Bak(ctx, "olu.test")
	if son.Tur != Bilinmiyor {
		t.Fatalf("yarıda kesilen teşhis bilinmiyor olmalı: %q; kanıt %q", son.Tur, son.Kanit)
	}
	if gecen := time.Since(basla); gecen > 4*kisaSure {
		t.Fatalf("iptal geç fark edildi: %v", gecen)
	}
	kanitVar(t, son)
}

// sayanCevirici aynı IP'ye aynı anda açık bağlantıların en yüksek sayısını tutar.
type sayanCevirici struct {
	ic    func(ctx context.Context, ag, adres string) (net.Conn, error)
	mu    sync.Mutex
	acik  map[string]int
	enCok map[string]int
}

type sayilanBaglanti struct {
	net.Conn
	once  sync.Once
	birak func()
}

func (c *sayilanBaglanti) Close() error {
	c.once.Do(c.birak)
	return c.Conn.Close()
}

func (s *sayanCevirici) Cevir(ctx context.Context, ag, adres string) (net.Conn, error) {
	s.mu.Lock()
	s.acik[adres]++
	if s.acik[adres] > s.enCok[adres] {
		s.enCok[adres] = s.acik[adres]
	}
	s.mu.Unlock()
	birak := func() {
		s.mu.Lock()
		s.acik[adres]--
		s.mu.Unlock()
	}
	c, err := s.ic(ctx, ag, adres)
	if err != nil {
		birak()
		return nil, err
	}
	return &sayilanBaglanti{Conn: c, birak: birak}, nil
}

func TestAyniIPEnCokUc(t *testing.T) {
	t.Parallel()
	s := sansurcu.Yeni(t, sansurcu.Kural{})
	s.Kapat("olu.test") // en çok denemeyi bu durum yaptırır
	say := &sayanCevirici{ic: s.Cevir, acik: map[string]int{}, enCok: map[string]int{}}
	te := yeniTeshisci(s, kisaSure)
	te.Cevir = say.Cevir
	te.Bak(context.Background(), "olu.test")
	say.mu.Lock()
	defer say.mu.Unlock()
	if len(say.enCok) == 0 {
		t.Fatal("hiç bağlantı sayılmadı")
	}
	for adres, n := range say.enCok {
		t.Logf("%s: aynı anda en çok %d", adres, n)
		if n > 3 {
			t.Errorf("%s adresine aynı anda %d deneme", adres, n)
		}
	}
}

func TestSinifla(t *testing.T) {
	t.Parallel()
	durumlar := []struct {
		hata error
		bek  string
	}{
		{&net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("wsarecv", syscall.Errno(10054))}, DurumRST},
		{&net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", syscall.ECONNRESET)}, DurumRST},
		{io.EOF, DurumKapandi},
		{io.ErrUnexpectedEOF, DurumKapandi},
		{context.DeadlineExceeded, DurumSessiz},
		{&net.OpError{Op: "read", Net: "tcp", Err: os.ErrDeadlineExceeded}, DurumSessiz},
		{&net.OpError{Op: "remote error", Err: errors.New("tls: handshake failure")}, DurumAlarm},
		{errors.New("tls: server selected unsupported protocol version 301"), DurumAlarm},
	}
	for _, d := range durumlar {
		if got, _ := sinifla(d.hata, "a.test"); got != d.bek {
			t.Errorf("%v → %q, beklenen %q", d.hata, got, d.bek)
		}
	}
}

func TestKardesAdi(t *testing.T) {
	t.Parallel()
	eski := cozucu.Kardes
	if eski["googleapis.com"] != "www.googleapis.com" {
		t.Skip("kardeş tablosu değişmiş")
	}
	durumlar := map[string]string{
		"oauth2.googleapis.com":    "www.googleapis.com",
		"OAuth2.GoogleAPIs.com.":   "www.googleapis.com",
		"googleapis.com":           "www.googleapis.com",
		"www.googleapis.com":       "www.google.com", // kendisi kardeşse ailenin öbür ön yüzü
		"googleapis.com.tr":        "",
		"xgoogleapis.com":          "",
		"messages.google.com":      "www.google.com",
		"www.google.com":           "www.googleapis.com",
		"www.google.com.tr":        "www.google.com",
		"lh4.ggpht.com":            "www.google.com",
		"cdn.ampproject.org":       "www.google.com",
		"www.googletagmanager.com": "www.google.com",
		"rr1.googlevideo.com":      "",
		"google.com.evil.test":     "",
	}
	for ad, bek := range durumlar {
		k, ok := KardesAdi(ad)
		if k != bek || ok != (bek != "") {
			t.Errorf("KardesAdi(%q) = %q, %v; beklenen %q", ad, k, ok, bek)
		}
	}
}

func TestTurler(t *testing.T) {
	t.Parallel()
	bek := []Tur{Acik, SNISessiz, SNIRST, IPEngeli, DNSEngeli, SahteSertifika, Yavaslatma, SiteKapali, Bilinmiyor}
	if fmt.Sprint(Turler()) != fmt.Sprint(bek) {
		t.Fatalf("Turler = %v", Turler())
	}
	for _, tr := range bek {
		if strings.ContainsAny(string(tr), " ĞÜŞİÖÇğüşıöç") {
			t.Errorf("tür ASCII olmalı: %q", tr)
		}
	}
}

// TestYavasSiteEngelDegil: Sure'dan uzun ama iki katından kısa sürede cevap
// veren site engelli sanılmamalı (zararsız ad hızlı cevap alsa bile).
func TestYavasSiteEngelDegil(t *testing.T) {
	t.Parallel()
	s := sansurcu.Yeni(t, sansurcu.Kural{})
	s.Yavaslat("yavas.test", uzunSure+uzunSure/5) // Sure'dan uzun, 2×Sure'dan 0,8 sn kısa
	son := yeniTeshisci(s, uzunSure).Bak(context.Background(), "yavas.test")
	t.Logf("%s → %s\n  %s", son.Ad, son.Tur, strings.Join(son.Kanit, "\n  "))
	if son.Tur != Acik {
		t.Fatalf("yavaş site engelli sanıldı: %q; kanıt %q", son.Tur, son.Kanit)
	}
	if !strings.Contains(strings.Join(son.Kanit, "\n"), "Site yavaş cevap verdi") {
		t.Errorf("kanıt yavaşlığı söylemeli: %q", son.Kanit)
	}
}

// cevrilen hedefi haritadaysa oraya çevirir: genel adresli sunucu taklidi.
func cevrilen(s *sansurcu.Sansurcu, harita map[string]netip.Addr) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, ag, adres string) (net.Conn, error) {
		if a, err := netip.ParseAddrPort(adres); err == nil {
			if ic, ok := harita[a.Addr().String()]; ok {
				adres = netip.AddrPortFrom(ic, a.Port()).String()
			}
		}
		return s.Cevir(ctx, ag, adres)
	}
}

func TestBakGenelEngelSayfasi(t *testing.T) {
	// Operatör bilinen engel adresi yerine kendi genel adresini verebilir;
	// CDN de herkese başka adres verir. Ayıran, o adresteki sertifikadır.
	t.Parallel()
	for _, h := range []struct {
		ad, sunucu string
		tur        Tur
	}{
		{"engel sayfası", "engelsayfasi.test", DNSEngeli},
		{"CDN'in başka sunucusu", "cdn.test", Acik},
	} {
		t.Run(h.ad, func(t *testing.T) {
			t.Parallel()
			s := sansurcu.Yeni(t, sansurcu.Kural{})
			s.KendiSertifikasi("engelsayfasi.test")
			s.Zehirle("cdn.test", netip.MustParseAddr("203.0.113.80"))
			tt := yeniTeshisci(s, uzunSure)
			tt.Cevir = cevrilen(s, map[string]netip.Addr{"203.0.113.80": s.Adresler(h.sunucu)[0]})
			if r := tt.Bak(context.Background(), "cdn.test"); r.Tur != h.tur || !strings.Contains(strings.Join(r.Kanit, "\n"), "203.0.113.80") {
				t.Fatalf("%s, beklenen %s; kanıt %q", r.Tur, h.tur, r.Kanit)
			}
		})
	}
}

func TestBakBaskaAdresKapali(t *testing.T) {
	// Ağın verdiği başka genel adrese ulaşılamaması engel kanıtı değildir.
	t.Parallel()
	s := sansurcu.Yeni(t, sansurcu.Kural{})
	s.Zehirle("cdn.test", netip.MustParseAddr("203.0.113.80"))
	olu := s.Adresler("olu.test")[0]
	s.Engelle(olu)
	tt := yeniTeshisci(s, kisaSure)
	tt.Cevir = cevrilen(s, map[string]netip.Addr{"203.0.113.80": olu})
	r := tt.Bak(context.Background(), "cdn.test")
	if r.Tur != Acik {
		t.Fatalf("%s; kanıt %q", r.Tur, r.Kanit)
	}
	// Bilinmeyen bir engel adresi tanı dosyasından tanınabilsin.
	if !strings.Contains(strings.Join(r.Kanit, "\n"), "(203.0.113.80), orada TCP bağlantısı") {
		t.Errorf("kanıt o adresin cevap vermediğini söylemeli: %q", r.Kanit)
	}
}

// TurkNet engelli adı kendi 193.192.98.41 adresine çözer; orada kimse cevap
// vermez, yani sertifikasından tanınamaz (23.12.2026'da ölçüldü).
func TestBakTurkNetEngelAdresi(t *testing.T) {
	t.Parallel()
	s := sansurcu.Yeni(t, sansurcu.Kural{})
	s.Zehirle("engelli.test", netip.MustParseAddr("193.192.98.41"))
	olu := s.Adresler("olu.test")[0]
	s.Engelle(olu)
	tt := yeniTeshisci(s, kisaSure)
	tt.Cevir = cevrilen(s, map[string]netip.Addr{"193.192.98.41": olu})
	if r := tt.Bak(context.Background(), "engelli.test"); r.Tur != DNSEngeli {
		t.Fatalf("%s; kanıt %q", r.Tur, r.Kanit)
	}
}
