// Package hafiza, hangi ağda hangi sitede hangi yöntemin çalıştığını tek bir
// JSON dosyasında kalıcı tutar. Üç kat: siteler (doğrulanmış yöntem), hat
// (yöntem başarı sayaçları) ve kusur (engelli IP önekleri); ayrıca her yöntemin
// hangi farklı sitelerde doğrulandığı (site adı değil, kısa özeti). Hariç
// tutulan adlar ve gizlilik ayarı ağdan bağımsızdır.
// Değişiklikler önce bellekte işlenir, diske gecikmeli ve toplu yazılır.
// Aynı dosyayı birkaç süreç (hep açık vekil ve komut satırı) kullanabilir: her
// biri dosyanın tamamını değil, yalnız kendi değişikliklerini güncel dosyanın
// üstüne işler.
package hafiza

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"aralik/internal/puan"
)

const surum = 1

// yazmaGecikmesi bir değişiklikten sonra diske yazmadan önce beklenen süredir;
// bu sürede gelen değişiklikler aynı yazıma katılır.
const yazmaGecikmesi = time.Second

// yeniDenemeGecikmesi diske yazılamazsa yeniden denemeden önce beklenen süredir.
const yeniDenemeGecikmesi = 10 * time.Second

// dogrulamaEnCok bir yöntem için saklanan en çok site özetidir.
const dogrulamaEnCok = 64

// Site bir sitenin bu ağda doğrulanmış çözümüdür.
type Site struct {
	Ad         string    `json:"ad"`
	Yontem     string    `json:"yontem"`
	Tur        string    `json:"tur"`
	Dogrulandi time.Time `json:"dogrulandi"`
	Kilitli    bool      `json:"kilitli"`
}

type agVeri struct {
	Siteler map[string]Site                   `json:"siteler,omitempty"`
	Hat     map[string]map[string]*puan.Sayac `json:"hat,omitempty"`   // tür → yöntem → sayaç
	Kusur   map[string][]string               `json:"kusur,omitempty"` // önek → yöntemler
	// Dogrulama yöntem → 2/2 doğrulandığı farklı sitelerin özetleri (SHA-256'nın ilk 8 baytı).
	Dogrulama map[string][]string `json:"dogrulama,omitempty"`
	// Yayin, yayın isteğine verdiği cevap bu ağda yutulan sunucular → son öğrenilme.
	// Siteler'den ayrıdır: oradaki yöntemler TLS içindir.
	Yayin map[string]time.Time `json:"yayin,omitempty"`
}

type dosya struct {
	Surum int                `json:"surum"`
	Aglar map[string]*agVeri `json:"aglar"`
	// Kurallar ağdan bağımsızdır; yazılmamışsa dosyada yer almazlar.
	Haric    []string `json:"haric,omitempty"`     // hiç dokunulmayacak adlar, sıralı
	GizliDNS *bool    `json:"gizli_dns,omitempty"` // nil = açık
	Tuz      string   `json:"sahte_tuz,omitempty"` // bkz. SahteTuz
	// BaslangicKapali: servis başlayınca motor duraklatılmış bekler ("Bilgisayarla birlikte başlat" kapalı).
	BaslangicKapali bool   `json:"baslangic_kapali,omitempty"`
	IPTVKapali      bool   `json:"iptv_kapali,omitempty"`
	Secim           *secim `json:"secim,omitempty"`
}

// secim Aralık'ın en son açık mı kapalı mı olduğudur; yalnız bilgisayarın
// Acilis numaralı açılışında geçerlidir.
type secim struct {
	Acilis uint32 `json:"acilis"`
	Kapali bool   `json:"kapali"`
}

// Depo kalıcı hafızadır; tüm yöntemleri eşzamanlı çağrılabilir. Yazan
// yöntemler yalnız belleği değiştirir ve en çok yazmaGecikmesi sonra diske
// toplu yazım planlar; diske yazma okumaları bekletmez. Kaydet ve Kapat hemen
// yazar; Kapat'tan sonraki her değişiklik beklemeden diske gider.
type Depo struct {
	mu       sync.Mutex
	yol      string
	v        dosya
	bekleyen []func(*dosya) // belleğe işlenmiş, diske henüz yazılmamış değişiklikler
	damga    damga          // v'nin dayandığı dosya
	zaman    *time.Timer    // planlı toplu yazım
	kapali   bool

	yenidenSure time.Duration // yazılamazsa bu kadar sonra yeniden denenir

	yazMu sync.Mutex // disk yazımlarını sıraya koyar
}

// damga dosyanın değişip değişmediğini anlamaya yarar.
type damga struct {
	zaman time.Time
	boy   int64
}

func damgaAl(yol string) damga {
	b, err := os.Stat(yol)
	if err != nil {
		return damga{}
	}
	return damga{b.ModTime(), b.Size()}
}

var errBozuk = errors.New("hafıza dosyası bozuk ya da sürümü bilinmiyor")

// oku dosyayı çözer; yoksa os.ErrNotExist, bozuksa errBozuk döner.
func oku(yol string) (dosya, error) {
	b, err := os.ReadFile(yol)
	if err != nil {
		return dosya{}, fmt.Errorf("hafıza okunamadı: %w", err)
	}
	var v dosya
	if err := json.Unmarshal(b, &v); err != nil || v.Surum < 1 || v.Surum > surum {
		return dosya{}, errBozuk
	}
	if v.Aglar == nil {
		v.Aglar = map[string]*agVeri{}
	}
	return v, nil
}

func bos() dosya { return dosya{Surum: surum, Aglar: map[string]*agVeri{}} }

// Ac yoldaki hafızayı açar. Dosya yoksa boş depo döner; bozuksa yol+".bozuk"
// olarak kenara alınır ve boş depoyla devam edilir. Klasör yoksa oluşturulur.
func Ac(yol string) (*Depo, error) {
	if err := os.MkdirAll(filepath.Dir(yol), 0o755); err != nil {
		return nil, fmt.Errorf("hafıza klasörü oluşturulamadı: %w", err)
	}
	d := &Depo{yol: yol, v: bos(), damga: damgaAl(yol), yenidenSure: yeniDenemeGecikmesi}
	v, err := oku(yol)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case errors.Is(err, errBozuk):
		// Bozuk ya da bilinmeyen sürüm: veriyi kaybetmeden kenara al.
		if rerr := os.Rename(yol, yol+".bozuk"); rerr != nil {
			return nil, fmt.Errorf("bozuk hafıza kenara alınamadı: %w", rerr)
		}
	case err != nil:
		return nil, err
	default:
		d.v = v
	}
	return d, nil
}

// ag kaydı verir; yaz doğruysa yoksa oluşturur. Kilit tutulurken çağrılır.
func (v *dosya) ag(ad string, yaz bool) *agVeri {
	a := v.Aglar[ad]
	if a == nil && yaz {
		a = &agVeri{}
		v.Aglar[ad] = a
	}
	return a
}

// degistir f'yi belleğe işler ve diske yazılmak üzere sıraya koyar (d.mu
// tutulurken çağrılır). f kaydederken dosyanın güncel hâline yeniden uygulanır:
// yalnız parametresini değiştirmelidir. Depo kapalıysa true döner: çağıran
// kilidi bırakıp hemen Kaydet'i çağırır. Değilse toplu yazım planlanır.
func (d *Depo) degistir(f func(*dosya)) (hemen bool) {
	f(&d.v)
	d.bekleyen = append(d.bekleyen, f)
	if d.kapali {
		return true
	}
	if d.zaman == nil {
		d.zaman = time.AfterFunc(yazmaGecikmesi, d.planliYaz)
	}
	return false
}

// bitir değişiklikten sonra çağrılır: kapalı depoda hemen yazar.
func (d *Depo) bitir(hemen bool) error {
	if hemen {
		return d.Kaydet()
	}
	return nil
}

func (d *Depo) planliYaz() {
	d.mu.Lock()
	d.zaman = nil
	d.mu.Unlock()
	_ = d.Kaydet()
}

// Kaydet bekleyen değişiklikleri hemen diske yazar; değişiklik yoksa bir şey
// yapmaz. Başka bir sürecin bu arada yazdıkları korunur ve belleğe alınır.
// Yazamazsa hatayı döner ve bir süre sonra kendiliğinden yeniden dener.
func (d *Depo) Kaydet() error {
	err := d.kaydet()
	if err != nil {
		d.mu.Lock()
		if !d.kapali && d.zaman == nil && len(d.bekleyen) > 0 {
			d.zaman = time.AfterFunc(d.yenidenSure, d.planliYaz)
		}
		d.mu.Unlock()
	}
	return err
}

func (d *Depo) kaydet() error {
	d.yazMu.Lock()
	defer d.yazMu.Unlock()
	d.mu.Lock()
	if len(d.bekleyen) == 0 {
		d.mu.Unlock()
		return nil
	}
	if d.zaman != nil {
		d.zaman.Stop()
		d.zaman = nil
	}
	d.mu.Unlock()

	birak, err := kilitle(d.yol + ".kilit")
	if err != nil {
		return fmt.Errorf("hafıza kilitlenemedi: %w", err)
	}
	defer birak()
	v, err := oku(d.yol)
	yok := errors.Is(err, os.ErrNotExist) || errors.Is(err, errBozuk)
	if err != nil && !yok {
		return err
	}
	if errors.Is(err, errBozuk) {
		_ = os.Rename(d.yol, d.yol+".bozuk")
	}

	d.mu.Lock()
	n := len(d.bekleyen)
	if yok {
		v = d.v // dosya yok ya da bozuk: elimizdeki tam hâl yazılır (bekleyenler içinde)
	} else {
		for _, f := range d.bekleyen {
			f(&v)
		}
	}
	b, err := json.MarshalIndent(v, "", " ")
	d.mu.Unlock()
	if err != nil {
		return fmt.Errorf("hafıza kodlanamadı: %w", err)
	}
	if err := d.dosyayaYaz(b); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	d.bekleyen = slices.Clone(d.bekleyen[n:])
	if !yok {
		for _, f := range d.bekleyen { // yazarken gelenler
			f(&v)
		}
		d.v = v
	}
	d.damga = damgaAl(d.yol)
	return nil
}

// Tazele dosyayı başka bir süreç değiştirdiyse yeniden okur; bekleyen
// değişiklikler korunur. Okunamıyorsa bellekteki hâl kalır.
func (d *Depo) Tazele() {
	d.yazMu.Lock()
	defer d.yazMu.Unlock()
	yeni := damgaAl(d.yol)
	d.mu.Lock()
	ayni := yeni == d.damga
	d.mu.Unlock()
	if ayni {
		return
	}
	v, err := oku(d.yol)
	if err != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, f := range d.bekleyen {
		f(&v)
	}
	d.v, d.damga = v, yeni
}

// Kapat bekleyen değişiklikleri yazar ve planlı yazımı durdurur. Depo
// kullanılmaya devam edebilir; bundan sonraki değişiklikler hemen yazılır.
func (d *Depo) Kapat() error {
	d.mu.Lock()
	d.kapali = true
	if d.zaman != nil {
		d.zaman.Stop()
		d.zaman = nil
	}
	d.mu.Unlock()
	return d.Kaydet()
}

// dosyayaYaz b'yi geçici dosya + Rename ile atomik yazar. d.yazMu tutulurken çağrılır.
func (d *Depo) dosyayaYaz(b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(d.yol), filepath.Base(d.yol)+".*.tmp")
	if err != nil {
		return fmt.Errorf("geçici dosya açılamadı: %w", err)
	}
	gecici := f.Name()
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(gecici)
		return fmt.Errorf("hafıza yazılamadı: %w", err)
	}
	if err := os.Rename(gecici, d.yol); err != nil {
		os.Remove(gecici)
		return fmt.Errorf("hafıza yerine konamadı: %w", err)
	}
	return nil
}

// Site önce tam adı, yoksa üst alan adlarını (a.b.c → b.c → c) arar.
func (d *Depo) Site(ag, ad string) (Site, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.v.ag(ag, false)
	if a == nil {
		return Site{}, false
	}
	ad = strings.ToLower(strings.TrimSuffix(ad, "."))
	for ad != "" {
		if s, ok := a.Siteler[ad]; ok {
			return s, true
		}
		i := strings.IndexByte(ad, '.')
		if i < 0 {
			break
		}
		ad = ad[i+1:]
	}
	return Site{}, false
}

// SiteYaz siteyi kaydeder.
func (d *Depo) SiteYaz(ag string, s Site) error {
	s.Ad = strings.ToLower(strings.TrimSuffix(s.Ad, "."))
	d.mu.Lock()
	hemen := d.degistir(func(v *dosya) {
		a := v.ag(ag, true)
		if a.Siteler == nil {
			a.Siteler = map[string]Site{}
		}
		a.Siteler[s.Ad] = s
	})
	d.mu.Unlock()
	return d.bitir(hemen)
}

// SiteSil siteyi siler; kayıt yoksa bir şey yapmaz.
func (d *Depo) SiteSil(ag, ad string) error {
	d.mu.Lock()
	a := d.v.ag(ag, false)
	ad = strings.ToLower(strings.TrimSuffix(ad, "."))
	if a == nil {
		d.mu.Unlock()
		return nil
	}
	if _, ok := a.Siteler[ad]; !ok {
		d.mu.Unlock()
		return nil
	}
	hemen := d.degistir(func(v *dosya) {
		if a := v.ag(ag, false); a != nil {
			delete(a.Siteler, ad)
		}
	})
	d.mu.Unlock()
	return d.bitir(hemen)
}

// Siteler ağdaki kayıtlı siteleri ada göre sıralı verir.
func (d *Depo) Siteler(ag string) []Site {
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.v.ag(ag, false)
	if a == nil {
		return nil
	}
	out := make([]Site, 0, len(a.Siteler))
	for _, s := range a.Siteler {
		out = append(out, s)
	}
	slices.SortFunc(out, func(x, y Site) int { return strings.Compare(x.Ad, y.Ad) })
	return out
}

// TumAdlar bütün ağlarda kayıtlı site adlarını sıralı ve tekrarsız verir.
// Vekilin listesi budur: laptop başka ağa geçince liste boşalmaz. Yöntemler
// ağa özel kalır (bkz. Site).
func (d *Depo) TumAdlar() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, a := range d.v.Aglar {
		for ad := range a.Siteler {
			out = append(out, ad)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Unut adı bütün ağlardan siler ve silinen kayıt sayısını verir.
func (d *Depo) Unut(ad string) (int, error) {
	ad = strings.ToLower(strings.TrimSuffix(ad, "."))
	d.mu.Lock()
	n := 0
	for _, a := range d.v.Aglar {
		if _, ok := a.Siteler[ad]; ok {
			n++
		}
	}
	if n == 0 {
		d.mu.Unlock()
		return 0, nil
	}
	hemen := d.degistir(func(v *dosya) {
		for _, a := range v.Aglar {
			delete(a.Siteler, ad)
		}
	})
	d.mu.Unlock()
	return n, d.bitir(hemen)
}

// Hat bir türün yöntem sayaçlarının kopyasını verir; değiştirmek depoyu etkilemez.
func (d *Depo) Hat(ag, tur string) map[string]*puan.Sayac {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := map[string]*puan.Sayac{}
	if a := d.v.ag(ag, false); a != nil {
		for k, s := range a.Hat[tur] {
			c := *s
			out[k] = &c
		}
	}
	return out
}

// HatEkle bir yöntemin sonucunu sayaca işler.
func (d *Depo) HatEkle(ag, tur, yontem string, ok bool, sure time.Duration, an time.Time) error {
	d.mu.Lock()
	hemen := d.degistir(func(v *dosya) {
		a := v.ag(ag, true)
		if a.Hat == nil {
			a.Hat = map[string]map[string]*puan.Sayac{}
		}
		if a.Hat[tur] == nil {
			a.Hat[tur] = map[string]*puan.Sayac{}
		}
		s := a.Hat[tur][yontem]
		if s == nil {
			s = &puan.Sayac{}
			a.Hat[tur][yontem] = s
		}
		s.Ekle(ok, sure, an)
	})
	d.mu.Unlock()
	return d.bitir(hemen)
}

// onek IPv4 için /24, IPv6 için /48 öneki verir.
func onek(ip netip.Addr) (string, error) {
	ip = ip.Unmap()
	bit := 48
	if ip.Is4() {
		bit = 24
	}
	p, err := ip.Prefix(bit)
	if err != nil {
		return "", fmt.Errorf("geçersiz adres %v: %w", ip, err)
	}
	return p.String(), nil
}

// Kusur yöntemin bu IP'nin önekinde (/24, IPv6'da /48) kusurlu bilinip bilinmediğini söyler.
func (d *Depo) Kusur(ag string, ip netip.Addr, yontem string) bool {
	p, err := onek(ip)
	if err != nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.v.ag(ag, false)
	return a != nil && slices.Contains(a.Kusur[p], yontem)
}

// KusurYaz yöntemi IP'nin önekinde kusurlu olarak işaretler.
func (d *Depo) KusurYaz(ag string, ip netip.Addr, yontem string) error {
	p, err := onek(ip)
	if err != nil {
		return err
	}
	d.mu.Lock()
	if a := d.v.ag(ag, false); a != nil && slices.Contains(a.Kusur[p], yontem) {
		d.mu.Unlock()
		return nil
	}
	hemen := d.degistir(func(v *dosya) {
		a := v.ag(ag, true)
		if a.Kusur == nil {
			a.Kusur = map[string][]string{}
		}
		if !slices.Contains(a.Kusur[p], yontem) {
			a.Kusur[p] = append(a.Kusur[p], yontem)
		}
	})
	d.mu.Unlock()
	return d.bitir(hemen)
}

// siteOzeti adın kısa özetidir: farklı siteleri saymaya yeter, adı açık tutmaz.
func siteOzeti(ad string) string {
	h := sha256.Sum256([]byte(strings.ToLower(strings.TrimSuffix(ad, "."))))
	return hex.EncodeToString(h[:8])
}

// Dogrula yöntemin ad sitesinde 2/2 doğrulandığını işler ve yöntemin bu ağda
// doğrulandığı farklı site sayısını döner. Aynı site iki kez sayılmaz.
func (d *Depo) Dogrula(ag, yontem, ad string) int {
	oz := siteOzeti(ad)
	gerek := func(liste []string) bool { return !slices.Contains(liste, oz) && len(liste) < dogrulamaEnCok }
	d.mu.Lock()
	if a := d.v.ag(ag, false); a != nil && !gerek(a.Dogrulama[yontem]) {
		n := len(a.Dogrulama[yontem])
		d.mu.Unlock()
		return n
	}
	hemen := d.degistir(func(v *dosya) {
		a := v.ag(ag, true)
		if a.Dogrulama == nil {
			a.Dogrulama = map[string][]string{}
		}
		if gerek(a.Dogrulama[yontem]) {
			a.Dogrulama[yontem] = append(a.Dogrulama[yontem], oz)
		}
	})
	n := len(d.v.ag(ag, true).Dogrulama[yontem])
	d.mu.Unlock()
	_ = d.bitir(hemen) // yazılamazsa bellekte kalır, sonraki yazım yeniden dener
	return n
}

// Dogrulanan yöntemin bu ağda 2/2 doğrulandığı farklı site sayısıdır.
func (d *Depo) Dogrulanan(ag, yontem string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if a := d.v.ag(ag, false); a != nil {
		return len(a.Dogrulama[yontem])
	}
	return 0
}

// HaricEkle adı (ve alt adlarını) hiç dokunulmayacaklar listesine ekler.
func (d *Depo) HaricEkle(ad string) error {
	ad = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ad), "."))
	if ad == "" {
		return errors.New("hariç tutulacak ad boş")
	}
	d.mu.Lock()
	hemen := d.degistir(func(v *dosya) {
		if !slices.Contains(v.Haric, ad) {
			v.Haric = append(v.Haric, ad)
			slices.Sort(v.Haric)
		}
	})
	d.mu.Unlock()
	return d.bitir(hemen)
}

// HaricSil adı listeden çıkarır. Ad bellekte görünmese de işlenir: başka bir
// süreç eklemiş olabilir.
func (d *Depo) HaricSil(ad string) error {
	ad = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ad), "."))
	d.mu.Lock()
	hemen := d.degistir(func(v *dosya) {
		v.Haric = slices.DeleteFunc(v.Haric, func(x string) bool { return x == ad })
	})
	d.mu.Unlock()
	return d.bitir(hemen)
}

// Haric adın ya da bir üst alan adının hariç tutulup tutulmadığını söyler.
// Eşleşme tam etikettir: okul.example, www.okul.example'i kapsar, xokul.example'i kapsamaz.
func (d *Depo) Haric(ad string) bool {
	ad = strings.ToLower(strings.TrimSuffix(ad, "."))
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, h := range d.v.Haric {
		if on, ok := strings.CutSuffix(ad, h); ok && (on == "" || strings.HasSuffix(on, ".")) {
			return true
		}
	}
	return false
}

// Haricler hariç tutulan adları sıralı verir.
func (d *Depo) Haricler() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.v.Haric)
}

// GizliDNS bütün adların şifreli DNS'e sorulup sorulmayacağını söyler; yazılmamışsa açıktır.
func (d *Depo) GizliDNS() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.v.GizliDNS == nil || *d.v.GizliDNS
}

// BaslangicKapali motorun duraklatılmış başlayıp başlamayacağını söyler.
func (d *Depo) BaslangicKapali() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.v.BaslangicKapali
}

// BaslangicYaz "Bilgisayarla birlikte başlat" ayarını saklar.
func (d *Depo) BaslangicYaz(kapali bool) error {
	d.mu.Lock()
	hemen := d.degistir(func(v *dosya) { v.BaslangicKapali = kapali })
	d.mu.Unlock()
	return d.bitir(hemen)
}

// Secim Aralık'ın bu açılıştaki son halini verir; bilinmiyorsa ok yanlıştır.
func (d *Depo) Secim(acilis uint32) (kapali, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if s := d.v.Secim; s != nil && acilis != 0 && s.Acilis == acilis {
		return s.Kapali, true
	}
	return false, false
}

// SecimYaz Aralık'ın bu açılıştaki halini saklar; acilis 0 (bilinmiyor) ya da
// hal aynıysa bir şey yapmaz.
func (d *Depo) SecimYaz(acilis uint32, kapali bool) error {
	s := secim{acilis, kapali}
	d.mu.Lock()
	if acilis == 0 || d.v.Secim != nil && *d.v.Secim == s {
		d.mu.Unlock()
		return nil
	}
	hemen := d.degistir(func(v *dosya) { v.Secim = &s })
	d.mu.Unlock()
	return d.bitir(hemen)
}

// GizliDNSYaz gizlilik ayarını kaydeder.
func (d *Depo) GizliDNSYaz(acik bool) error {
	d.mu.Lock()
	hemen := d.degistir(func(v *dosya) { v.GizliDNS = &acik })
	d.mu.Unlock()
	return d.bitir(hemen)
}

// SahteTuz sahte IP'lerin hesabına katılan, bu kuruluma özel 16 baytlık gizli
// değeri verir; yoksa üretip saklar.
func (d *Depo) SahteTuz() ([]byte, error) {
	d.mu.Lock()
	if b, err := hex.DecodeString(d.v.Tuz); err == nil && len(b) == 16 {
		d.mu.Unlock()
		return b, nil
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		d.mu.Unlock()
		return nil, err
	}
	hemen := d.degistir(func(v *dosya) { v.Tuz = hex.EncodeToString(b) })
	d.mu.Unlock()
	return b, d.bitir(hemen)
}

// Kayitli adın herhangi bir ağda öğrenilmiş bir siteye düşüp düşmediğini ve
// düştüğü kaydın adını söyler (cdn.discord.com → discord.com).
func (d *Depo) Kayitli(ad string) (string, bool) {
	ad = strings.ToLower(strings.TrimSuffix(ad, "."))
	d.mu.Lock()
	defer d.mu.Unlock()
	for a := ad; a != ""; {
		for _, ag := range d.v.Aglar {
			if _, ok := ag.Siteler[a]; ok {
				return a, true
			}
		}
		i := strings.IndexByte(a, '.')
		if i < 0 {
			break
		}
		a = a[i+1:]
	}
	return "", false
}

// SiteAg bütün ağlardaki listede bir kayıttır; BuAgda yanlışsa başka ağdandır.
type SiteAg struct {
	Site
	BuAgda bool
}

// SitelerHepsi bütün ağlarda öğrenilmiş adları ada göre sıralı ve tekrarsız
// verir. Ad bu ağda da öğrenildiyse bu ağın kaydı verilir. Arayüzün listesi
// budur: laptop başka ağa geçince liste boşalmaz.
func (d *Depo) SitelerHepsi(ag string) []SiteAg {
	d.mu.Lock()
	defer d.mu.Unlock()
	yer := map[string]SiteAg{}
	if a := d.v.ag(ag, false); a != nil {
		for ad, s := range a.Siteler {
			yer[ad] = SiteAg{Site: s, BuAgda: true}
		}
	}
	for _, a := range d.v.Aglar {
		for ad, s := range a.Siteler {
			if _, ok := yer[ad]; !ok {
				yer[ad] = SiteAg{Site: s}
			}
		}
	}
	out := make([]SiteAg, 0, len(yer))
	for _, s := range yer {
		out = append(out, s)
	}
	slices.SortFunc(out, func(x, y SiteAg) int { return strings.Compare(x.Ad, y.Ad) })
	return out
}
