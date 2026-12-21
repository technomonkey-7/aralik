package hafiza

import (
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var an = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// ac depoyu açar ve test bitmeden (geçici klasör silinmeden önce) kapatır.
func ac(t *testing.T, yol string) *Depo {
	t.Helper()
	d, err := Ac(yol)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Kapat(); err != nil {
			t.Errorf("Kapat: %v", err)
		}
	})
	return d
}

func TestBozukDosya(t *testing.T) {
	yol := filepath.Join(gecici(t), "alt", "hafiza.json")
	if err := os.MkdirAll(filepath.Dir(yol), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(yol, []byte(`{"surum":1,"aglar":{"a":{"sit`), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Ac(yol)
	if err != nil {
		t.Fatalf("hata dönmemeliydi: %v", err)
	}
	if len(d.Siteler("a")) != 0 {
		t.Fatal("depo boş olmalı")
	}
	if _, err := os.Stat(yol + ".bozuk"); err != nil {
		t.Fatalf(".bozuk dosyası yok: %v", err)
	}
	// ikinci bozulma eskisinin üzerine yazar
	if err := os.WriteFile(yol, []byte(`xx`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Ac(yol); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(yol + ".bozuk")
	if string(b) != "xx" {
		t.Fatalf(".bozuk üzerine yazılmadı: %q", b)
	}
}

func TestYoksaOlusturur(t *testing.T) {
	yol := filepath.Join(gecici(t), "a", "b", "h.json")
	d := ac(t, yol)
	if err := d.SiteYaz("ag", Site{Ad: "x.com", Yontem: "bol:2"}); err != nil {
		t.Fatal(err)
	}
	if err := d.Kaydet(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(yol); err != nil {
		t.Fatal(err)
	}
}

func TestAgAyri(t *testing.T) {
	d := ac(t, filepath.Join(gecici(t), "h.json"))
	if err := d.SiteYaz("A", Site{Ad: "x.com", Yontem: "bol:2"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Site("A", "x.com"); !ok {
		t.Fatal("A'da görünmeli")
	}
	if _, ok := d.Site("B", "x.com"); ok {
		t.Fatal("B'de görünmemeli")
	}
	if len(d.Siteler("B")) != 0 {
		t.Fatal("B boş olmalı")
	}
}

func TestAtomikYazma(t *testing.T) {
	dir := gecici(t)
	yol := filepath.Join(dir, "h.json")
	d := ac(t, yol)
	s := Site{Ad: "x.com", Yontem: "bol:2", Tur: "tls", Dogrulandi: an, Kilitli: true}
	for i := 0; i < 3; i++ { // hedef varken de Rename çalışmalı
		if err := d.SiteYaz("ag", s); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.HatEkle("ag", "https", "bol:2", true, 120*time.Millisecond, an); err != nil {
		t.Fatal(err)
	}
	if err := d.KusurYaz("ag", netip.MustParseAddr("160.25.74.230"), "bol:2"); err != nil {
		t.Fatal(err)
	}
	if err := d.Kaydet(); err != nil {
		t.Fatal(err)
	}
	ent, _ := os.ReadDir(dir)
	ent = kilitsiz(ent)
	if len(ent) != 1 {
		t.Fatalf("geçici dosya kalmamalı: %v", ent)
	}
	d2 := ac(t, yol)
	got, ok := d2.Site("ag", "x.com")
	if !ok || got.Yontem != "bol:2" || got.Tur != "tls" || !got.Kilitli || !got.Dogrulandi.Equal(an) {
		t.Fatalf("yeniden açılan veri farklı: %+v", got)
	}
	h := d2.Hat("ag", "https")
	if h["bol:2"] == nil || h["bol:2"].Deneme != 1 || h["bol:2"].Basari != 1 {
		t.Fatalf("hat kaybolmuş: %+v", h)
	}
	if !d2.Kusur("ag", netip.MustParseAddr("160.25.74.1"), "bol:2") {
		t.Fatal("kusur kaybolmuş")
	}
	b, _ := os.ReadFile(yol)
	if !contains(string(b), `"surum": 1`) && !contains(string(b), `"surum":1`) {
		t.Fatalf("sürüm alanı yok: %s", b)
	}
}

func contains(s, a string) bool {
	for i := 0; i+len(a) <= len(s); i++ {
		if s[i:i+len(a)] == a {
			return true
		}
	}
	return false
}

func TestKusurOnek(t *testing.T) {
	d := ac(t, filepath.Join(gecici(t), "h.json"))
	if err := d.KusurYaz("ag", netip.MustParseAddr("160.25.74.230"), "bol:2"); err != nil {
		t.Fatal(err)
	}
	if !d.Kusur("ag", netip.MustParseAddr("160.25.74.9"), "bol:2") {
		t.Fatal("aynı /24'te görünmeli")
	}
	if d.Kusur("ag", netip.MustParseAddr("160.25.75.1"), "bol:2") {
		t.Fatal("başka /24'te görünmemeli")
	}
	if d.Kusur("ag", netip.MustParseAddr("160.25.74.9"), "bol:3") {
		t.Fatal("başka yöntemde görünmemeli")
	}
	// IPv6 /48
	if err := d.KusurYaz("ag", netip.MustParseAddr("2001:db8:1:2::5"), "x"); err != nil {
		t.Fatal(err)
	}
	if !d.Kusur("ag", netip.MustParseAddr("2001:db8:1:ffff::1"), "x") {
		t.Fatal("aynı /48'de görünmeli")
	}
	if d.Kusur("ag", netip.MustParseAddr("2001:db8:2::1"), "x") {
		t.Fatal("başka /48'de görünmemeli")
	}
	// tekrar yazmak yineleme üretmez
	_ = d.KusurYaz("ag", netip.MustParseAddr("160.25.74.1"), "bol:2")
	if n := len(d.v.Aglar["ag"].Kusur["160.25.74.0/24"]); n != 1 {
		t.Fatalf("yineleme: %d", n)
	}
}

func TestUstAlan(t *testing.T) {
	d := ac(t, filepath.Join(gecici(t), "h.json"))
	_ = d.SiteYaz("ag", Site{Ad: "b.c", Yontem: "m"})
	s, ok := d.Site("ag", "a.b.c")
	if !ok || s.Ad != "b.c" {
		t.Fatalf("üst alan bulunamadı: %+v %v", s, ok)
	}
	if _, ok := d.Site("ag", "x.d"); ok {
		t.Fatal("bulunmamalı")
	}
	_ = d.SiteYaz("ag", Site{Ad: "a.b.c", Yontem: "tam"})
	if s, _ := d.Site("ag", "a.b.c"); s.Yontem != "tam" {
		t.Fatal("tam ad önce gelmeli")
	}
	if err := d.SiteSil("ag", "a.b.c"); err != nil {
		t.Fatal(err)
	}
	if s, _ := d.Site("ag", "a.b.c"); s.Ad != "b.c" {
		t.Fatal("silinince üst alana düşmeli")
	}
}

func TestHatKopya(t *testing.T) {
	d := ac(t, filepath.Join(gecici(t), "h.json"))
	_ = d.HatEkle("ag", "https", "m", true, time.Millisecond, an)
	h := d.Hat("ag", "https")
	h["m"].Deneme = 99
	delete(h, "m")
	if g := d.Hat("ag", "https"); g["m"] == nil || g["m"].Deneme != 1 {
		t.Fatalf("depo bozuldu: %+v", g)
	}
	if d.Hat("yok", "yok") == nil {
		t.Fatal("boş harita dönmeli, nil değil")
	}
}

func TestEszamanli(t *testing.T) {
	d := ac(t, filepath.Join(gecici(t), "h.json"))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_ = d.SiteYaz("ag", Site{Ad: "x.com", Yontem: "m"})
				_ = d.HatEkle("ag", "t", "m", true, time.Millisecond, an)
				_ = d.Hat("ag", "t")
				_, _ = d.Site("ag", "x.com")
				_ = d.Siteler("ag")
				_ = d.KusurYaz("ag", netip.MustParseAddr("1.2.3.4"), "m")
				_ = d.Dogrula("ag", "m", "x.com")
				_ = d.Kaydet()
			}
		}()
	}
	wg.Wait()
}

// sitesiVar yoldaki dosyanın (varsa) x.com kaydını içerip içermediğini söyler.
func dosyadaVar(yol, aranan string) bool {
	b, err := os.ReadFile(yol)
	return err == nil && contains(string(b), aranan)
}

func TestGecikmeliYazma(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	d := ac(t, yol)
	basla := time.Now()
	if err := d.SiteYaz("ag", Site{Ad: "gecikmeli.com", Yontem: "bol:2"}); err != nil {
		t.Fatal(err)
	}
	if dosyadaVar(yol, "gecikmeli.com") {
		t.Fatal("yazım canlı yolu bekletmemeli: hemen diske gitmemeli")
	}
	if _, ok := d.Site("ag", "gecikmeli.com"); !ok {
		t.Fatal("bellekte hemen görünmeli")
	}
	for !dosyadaVar(yol, "gecikmeli.com") {
		if time.Since(basla) > 2*time.Second {
			t.Fatal("kapatılmadan 2 sn içinde diske düşmedi")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// diske düşen dosya tam ve okunabilir
	d2 := ac(t, yol)
	if _, ok := d2.Site("ag", "gecikmeli.com"); !ok {
		t.Fatal("yeniden açınca kayıt yok")
	}
}

func TestKaydetVeKapatHemenYazar(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	d, err := Ac(yol)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Kaydet(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(yol); !os.IsNotExist(err) {
		t.Fatal("değişiklik yokken dosya yazılmamalı")
	}
	_ = d.SiteYaz("ag", Site{Ad: "kaydet.com", Yontem: "bol:2"})
	if err := d.Kaydet(); err != nil || !dosyadaVar(yol, "kaydet.com") {
		t.Fatalf("Kaydet hemen yazmalı: %v", err)
	}
	_ = d.SiteYaz("ag", Site{Ad: "kapat.com", Yontem: "bol:2"})
	if err := d.Kapat(); err != nil || !dosyadaVar(yol, "kapat.com") {
		t.Fatalf("Kapat hemen yazmalı: %v", err)
	}
	// kapandıktan sonraki yazım beklemeden diske gider
	_ = d.HatEkle("ag", "sni-sessiz", "sonra:1", true, time.Millisecond, an)
	if !dosyadaVar(yol, "sonra:1") {
		t.Fatal("kapalı depoda yazım hemen diske gitmeli")
	}
	ent, _ := os.ReadDir(filepath.Dir(yol))
	ent = kilitsiz(ent)
	if len(ent) != 1 {
		t.Fatalf("geçici dosya kalmamalı: %v", ent)
	}
}

func TestDogrulama(t *testing.T) {
	yol := filepath.Join(gecici(t), "h.json")
	d := ac(t, yol)
	if n := d.Dogrulanan("ag", "bol:1,40"); n != 0 {
		t.Fatalf("başta 0: %d", n)
	}
	for _, ad := range []string{"a.com", "A.com.", "b.com"} {
		d.Dogrula("ag", "bol:1,40", ad)
	}
	if n := d.Dogrulanan("ag", "bol:1,40"); n != 2 {
		t.Fatalf("aynı site iki kez sayılmamalı: %d", n)
	}
	if n := d.Dogrula("ag", "bol:1,40", "c.com"); n != 3 {
		t.Fatalf("üçüncü farklı site: %d", n)
	}
	if n := d.Dogrulanan("baska-ag", "bol:1,40"); n != 0 {
		t.Fatalf("ağ başına olmalı: %d", n)
	}
	if err := d.Kaydet(); err != nil {
		t.Fatal(err)
	}
	if dosyadaVar(yol, "a.com") || dosyadaVar(yol, "c.com") {
		t.Fatal("doğrulama kaydı site adını açık tutmamalı")
	}
	if n := ac(t, yol).Dogrulanan("ag", "bol:1,40"); n != 3 {
		t.Fatalf("kalıcı olmalı: %d", n)
	}
}

// Vekilin listesi bütün ağların adlarıdır: laptop başka ağa geçince liste
// boşalmasın. Yöntemler yine ağa özeldir.
func TestTumAdlarVeUnut(t *testing.T) {
	d, err := Ac(filepath.Join(gecici(t), "h.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Kapat()
	if a := d.TumAdlar(); len(a) != 0 {
		t.Fatalf("boş hafıza: %v", a)
	}
	for _, x := range [][2]string{{"ev", "b.test"}, {"ev", "a.test"}, {"okul", "b.test"}, {"okul", "c.test"}} {
		if err := d.SiteYaz(x[0], Site{Ad: x[1], Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
			t.Fatal(err)
		}
	}
	if a := strings.Join(d.TumAdlar(), " "); a != "a.test b.test c.test" {
		t.Fatalf("adlar = %q", a)
	}
	if n, err := d.Unut("B.test."); err != nil || n != 2 {
		t.Fatalf("iki ağdan da silinmeliydi: %d, %v", n, err)
	}
	if a := strings.Join(d.TumAdlar(), " "); a != "a.test c.test" {
		t.Fatalf("unutulduktan sonra = %q", a)
	}
	if n, err := d.Unut("yok.test"); err != nil || n != 0 {
		t.Fatalf("olmayan ad: %d, %v", n, err)
	}
}

// kilitsiz kalıcı kilit dosyasını ayıklar; geriye yalnız hafıza dosyası kalmalıdır.
func kilitsiz(l []os.DirEntry) []os.DirEntry {
	return slices.DeleteFunc(l, func(e os.DirEntry) bool { return strings.HasSuffix(e.Name(), ".json.kilit") })
}

func TestSitelerHepsi(t *testing.T) {
	d, err := Ac(filepath.Join(t.TempDir(), "h.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Kapat()
	_ = d.SiteYaz("ev", Site{Ad: "iki.test", Yontem: "bol:2"})
	_ = d.SiteYaz("is", Site{Ad: "iki.test", Yontem: "ip:1"})
	_ = d.SiteYaz("is", Site{Ad: "baska.test", Yontem: "bol:1"})
	s := d.SitelerHepsi("ev")
	if len(s) != 2 || s[0].Ad != "baska.test" || s[0].BuAgda || s[1].Ad != "iki.test" || !s[1].BuAgda || s[1].Yontem != "bol:2" {
		t.Fatalf("%+v", s)
	}
}

// Hemen yazılması istenen değişiklik o an yazılamazsa (dosyayı virüs taraması
// tutuyor) sonra yeniden denenir; başka bir değişiklik beklenmez.
func TestKaydedilemezseYenidenDener(t *testing.T) {
	yol := filepath.Join(t.TempDir(), "hafiza.json")
	d, err := Ac(yol)
	if err != nil {
		t.Fatal(err)
	}
	d.yenidenSure = 50 * time.Millisecond
	if err := os.Mkdir(yol, 0o700); err != nil { // dosyanın yerinde okunamayan bir şey
		t.Fatal(err)
	}
	if err := d.SecimYaz(7, true); err != nil {
		t.Fatal(err)
	}
	if err := d.Kaydet(); err == nil {
		t.Fatal("yazılamaması gerekiyordu")
	}
	time.Sleep(120 * time.Millisecond) // en az bir deneme daha başarısız olsun
	if err := os.Remove(yol); err != nil {
		t.Fatal(err)
	}
	for son := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if v, err := oku(yol); err == nil && v.Secim != nil && v.Secim.Kapali {
			break
		}
		if time.Now().After(son) {
			t.Fatal("yeniden denenmedi")
		}
	}
	if err := d.Kapat(); err != nil {
		t.Fatal(err)
	}
}
