package motor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"aralik/internal/ag"
	"aralik/internal/beyin"
	"aralik/internal/cozucu"
	"aralik/internal/dns"
	"aralik/internal/hafiza"
	"aralik/internal/rota"
	"aralik/internal/yakala"
)

const (
	adimAraligi    = time.Second      // durumun en geç bu aralıkla gözden geçirilmesi
	kucukPencere   = 1024             // bayt; yutulan yayın cevabını geçiren alış penceresi (bkz. yakala/yayin.go)
	vpnSonrasi     = 3 * time.Second  // VPN gittikten sonra kartı açmadan beklenen süre
	kartSogumasi   = 15 * time.Second // kart açılamazsa yeniden deneme aralığı
	rotaAraligi    = 5 * time.Minute
	sabir          = 20 * time.Second // bilinmeyen yavaş sitenin ilk cevabı için
	kartAcilis     = 30 * time.Second // kart bu sürede açılmazsa süreç yeniden başlar
	kartKapanis    = 10 * time.Second // kart bu sürede kapanmazsa süreç çıkar; kart onunla gider
	windowsAraligi = 30 * time.Second // Windows'un DNS'inin kartı kullandığının denetlenme aralığı
	windowsTekrar  = 10 * time.Second // ilk cevaba dek ve cevapsız kalınca
	windowsSuresi  = 5 * time.Second
)

var sahteAralik = netip.MustParsePrefix("198.18.0.0/15")

// Ayar motorun dış dünyaya bağlandığı yerlerdir; testler hepsini taklit eder.
type Ayar struct {
	VeriYolu string // hafıza dosyası
	Surum    string
	KartAc   func(context.Context, yakala.KartAyari) (yakala.KartUcu, error)
	VPN      func(bizim uint64) (ag.VPN, error)
	Fiziksel func(bizim uint64) (ag.Arayuz, error)
	// KartBagli motorun kartının Windows'ta bağlı olup olmadığını söyler; nil = hep bağlı.
	KartBagli func(luid uint64) (bool, error)
	// WindowsSor bir adı Windows'un DNS servisine sordurur: sıradan programların
	// yolu budur. Yalnız motorun uydurma bekçi adı sorulur; nil = yoklanmaz.
	WindowsSor func(ad string) error
	// KartOzeti kartın Windows'taki hâlini kayıt için kısaca yazar; nil olabilir.
	KartOzeti func(luid uint64) string
	Rota      func(luid uint64, durak netip.Addr) rota.Tablo
	AgIzle    func(ctx context.Context, degisti func()) error // nil = yalnız düzenli bakış
	Saat      func() time.Time                                // nil = time.Now
	Gunluk    func(string)                                    // olaylar; site adı ve IP içermez
	Ayrinti   func(string)                                    // ayrıntılı kayıt; alan adı içerir, beklememelidir (bkz. olay.go)
	Cik       func()                                          // bekçi motoru takılmış bulursa; nil = süreci bitir
	// AcilisNo bilgisayarın kaçıncı açılışı olduğudur; nil ya da 0 = bilinmiyor.
	AcilisNo func() uint32
}

// Motor kartın ne zaman açık olacağına karar verir ve parçaları çalıştırır.
type Motor struct {
	a      Ayar
	d      *hafiza.Depo
	b      *beyin.Beyin
	kimlik *agKimligi
	tablo  *dns.Tablo
	cevap  *dns.Cevaplayici
	yak    *yakala.Yakalayici
	basla  time.Time
	hat    hat

	kapanisSuresi time.Duration
	windows       windowsSureleri
	udpAdlari     func() []string // cevap alan UDP oturumlarının adları
	sina          func(ad string) // engelli mi diye arka planda bakar

	yenilenecek    *acikKart // mu altında; adim kapatıp yeniden açar
	yenilemeNedeni string
	yenileme       int // art arda kaçıncı yenileme
	sonYenileme    time.Time
	kartSonra      time.Time // kart bundan önce açılmaz

	uyan   chan struct{}
	adimMu sync.Mutex // adim'lar birbirini bekler; kart açmak sürer

	mu       sync.Mutex // aşağıdakileri korur; ağ ya da kart işi sırasında tutulmaz
	fiz      ag.Arayuz
	fizVar   bool
	acik     *acikKart
	elle     bool
	vpn      ag.VPN
	vpnGitti time.Time
	hata     string
	kod      string    // Durum.Kod
	denendi  time.Time // son başarısız kart denemesi
	hal      Hal
	vpnUcu   map[string]bool // VPN açılırken konuşulan UDP adları: sunucusu olabilir; yalnız bellekte

	olay olaylar // bkz. olay.go

	sonMu    sync.Mutex
	son      son // yalnız bellekte; bkz. son.go
	sonEnCok int
}

// acikKart açık kartla birlikte yaşayıp ölenlerdir.
type acikKart struct {
	uc     yakala.KartUcu
	rota   *rota.Yonetici
	iptal  context.CancelFunc
	isler  sync.WaitGroup
	tazele chan struct{}
}

// Yeni motoru kurar; kart Calistir ya da Surdur ile açılır.
func Yeni(a Ayar) (*Motor, error) {
	d, err := hafiza.Ac(a.VeriYolu)
	if err != nil {
		return nil, err
	}
	if a.Saat == nil {
		a.Saat = time.Now
	}
	if a.Gunluk == nil {
		a.Gunluk = func(string) {}
	}
	if a.Ayrinti == nil {
		a.Ayrinti = func(string) {}
	}
	if a.Cik == nil {
		a.Cik = func() { os.Exit(1) }
	}
	if a.AcilisNo == nil {
		a.AcilisNo = func() uint32 { return 0 }
	}
	tuz, err := d.SahteTuz()
	if err != nil {
		return nil, err
	}
	m := &Motor{a: a, d: d, kimlik: &agKimligi{}, tablo: dns.YeniTablo(sahteAralik, tuz), basla: a.Saat(), uyan: make(chan struct{}, 1), kapanisSuresi: kartKapanis, windows: windowsSureleri{windowsAraligi, windowsTekrar, windowsSuresi}, sonEnCok: sonEnCokVarsayilan}
	// "Bilgisayarla birlikte başlat" kapalıysa servis açılır ama kart açılmaz.
	// Bilgisayar yeni açılmadıysa (çökme, güncelleme) servis durmadan önceki hal sürer.
	m.elle = d.BaslangicKapali()
	if kapali, ok := d.Secim(a.AcilisNo()); ok {
		m.elle = kapali
	}
	m.secimYaz(m.elle)
	m.hat.ac()
	s := &net.Dialer{Timeout: 10 * time.Second, Control: ag.Bagli(m.fiziksel)}
	m.b = beyinKur(d, s, m.kimlik.Al, m.agDNS)
	m.b.Sabir = sabir
	m.b.HTTPBekle = d.IPTV
	m.b.Sinandi = m.sinandi
	m.b.T.Cevir = m.hat.cevir(s.DialContext)
	m.b.T.Sifreli = hatCozucu{m.b.T.Sifreli, &m.hat}
	m.b.T.Duz = hatCozucu{m.b.T.Duz, &m.hat}
	yoklama := make([]byte, 6)
	_, _ = rand.Read(yoklama) // hata dönmez (Go 1.24)
	m.cevap = &dns.Cevaplayici{
		Yoklama: hex.EncodeToString(yoklama) + ".internal",
		Tablo:   m.tablo,
		Ag:      cozucu.DuzIletici(m.agDNS, s),
		Gizli: cozucu.DoHIletici(
			cozucu.DoHSunucu{URL: cloudflareURL, IP: cloudflare, D: s},
			cozucu.DoHSunucu{URL: quad9URL, IP: quad9, D: s}),
		GizliDNS:    d.GizliDNS,
		Sifreli:     m.b.Adresler,
		Engelli:     m.engelli,
		Temiz:       m.b.Temiz,
		Haric:       m.haric,
		TemizSil:    m.b.TemizSil,
		GercekIster: m.gercekIster,
		DNSEngelli:  m.dnsEngelli,
		Say:         m.say,
		SonEk:       func() string { m.mu.Lock(); defer m.mu.Unlock(); return m.fiz.SonEk },
	}
	kucuk := &net.Dialer{Timeout: s.Timeout, Control: ag.KucukPencere(s.Control, kucukPencere)}
	m.yak = &yakala.Yakalayici{B: m.b, UDP: m.hat.cevir(s.DialContext), Haric: m.haric, Goruldu: m.goruldu,
		Acildi: m.acildi, Aktarildi: m.aktarildi,
		IPTV: d.IPTV, Kucuk: m.hat.cevir(kucuk.DialContext)}
	m.udpAdlari = m.yak.UDPAdlari
	m.sina = m.b.SinaArkada
	return m, nil
}

// Beyin ve hafıza üzerinde işlem yapacaklar içindir (bkz. islem paketi).
func (m *Motor) Beyin() *beyin.Beyin { return m.b }

// haric ada hiç dokunulmayacağını söyler: kullanıcının kuralı ya da VPN sunucusu.
func (m *Motor) haric(ad string) bool {
	m.mu.Lock()
	uc := m.vpnUcu[ad]
	m.mu.Unlock()
	return uc || m.d.Haric(ad)
}

// gercekIsteyenler sahte IP'yi "genel adres değil" diye reddeden programların
// bağlandığı adlardır. Proton VPN 5.1.10'da görüldü (20.12.2026).
var gercekIsteyenler = map[string]bool{"vpn-api.proton.me": true}

// gercekIster ada gerçek adresinin verileceğini söyler. Böyle bir program engel
// öğrenilmeden karta hiç gelmez; bu yüzden ad sorulunca hemen sınanır. Sorulmadan
// sınanmaz: programı kullanmayanın bilgisayarı oraya bağlanmamalı.
func (m *Motor) gercekIster(ad string) bool {
	if !gercekIsteyenler[ad] {
		return false
	}
	m.sina(ad)
	return true
}

// engelli adın trafiğinin karttan geçmesi gerektiğini söyler: öğrenilmiş
// engelli site ya da yayın sunucusu.
func (m *Motor) engelli(ad string) bool {
	_, ok := m.d.Site(m.b.Ag(), ad)
	return ok || m.yak.YayinMi(ad)
}

// dnsEngelli adın yalnız DNS'inin engelli olduğunu söyler (bkz. beyin.DNSEngelli).
// Trafiği karttan geçmediği için son kullanımı adı sorulunca yazılır.
func (m *Motor) dnsEngelli(ad string) bool {
	if m.yak.YayinMi(ad) || !m.b.DNSEngelli(ad) {
		return false
	}
	m.sonYaz(ad)
	return true
}

// rotaTemiz adın gerçek adresinin karta yönlenmesine gerek olmadığını söyler:
// gerçek adresi bilen program yalnız DNS'i engelli siteyi de kendi açar.
func (m *Motor) rotaTemiz(ad string) bool {
	if m.yak.YayinMi(ad) {
		return false
	}
	s, ok := m.d.Site(m.b.Ag(), ad)
	return m.b.Temiz(ad) || ok && s.Yontem == "dogrudan"
}

// Yayinlar tanınan IPTV sunucularıdır.
func (m *Motor) Yayinlar() []yakala.Yayin { return m.yak.Yayinlar() }

// fiziksel yeni soketlerin bağlanacağı karttır.
func (m *Motor) fiziksel() (ag.Arayuz, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.fizVar {
		return ag.Arayuz{}, errors.New("ağ bağlantısı yok")
	}
	return m.fiz, nil
}

func (m *Motor) agDNS() []netip.AddrPort {
	m.mu.Lock()
	defer m.mu.Unlock()
	return dnsKapilari(m.fiz)
}

// Calistir ctx bitene kadar çalışır; sonra kartı kapatır ve hafızayı yazar.
func (m *Motor) Calistir(ctx context.Context) error {
	if m.a.AgIzle != nil {
		if err := m.a.AgIzle(ctx, m.AgDegisti); err != nil {
			m.a.Gunluk("ağ değişiklikleri izlenemiyor, düzenli bakılacak: " + err.Error())
		}
	}
	tik := time.NewTicker(adimAraligi)
	defer tik.Stop()
	saatlik := time.NewTicker(time.Hour)
	defer saatlik.Stop()
	var arka sync.WaitGroup
	for {
		m.adim()
		select {
		case <-ctx.Done():
			m.kapat()
			arka.Wait()
			return m.d.Kapat()
		case <-m.uyan:
		case <-tik.C:
		case <-saatlik.C: // öğrenilenleri günde bir yeniden sına; engel kalkmışsa doğrudan yola dön
			if m.Durum().Hal == Calisiyor {
				arka.Go(func() { m.b.YenidenSina(ctx) })
			}
		}
	}
}

// AgDegisti ağın (kart, rota, uyanma) değişmiş olabileceğini bildirir.
func (m *Motor) AgDegisti() {
	m.kimlik.Unut()
	select {
	case m.uyan <- struct{}{}:
	default:
	}
}

// Degisti hafızanın ya da kuralların elle değiştirildiğini bildirir.
func (m *Motor) Degisti() {
	m.mu.Lock()
	k := m.acik
	m.mu.Unlock()
	if k != nil {
		k.uyandir()
	}
}

func (k *acikKart) uyandir() {
	select {
	case k.tazele <- struct{}{}:
	default:
	}
}

func (m *Motor) goruldu(ad string) {
	m.sonYaz(ad)
	m.mu.Lock()
	k := m.acik
	m.mu.Unlock()
	if k != nil {
		k.rota.Goruldu(ad)
	}
}

// Duraklat kartı kapatır; Surdur'e kadar kapalı kalır.
func (m *Motor) Duraklat() error {
	m.mu.Lock()
	m.elle = true
	m.mu.Unlock()
	m.secimYaz(true)
	m.adim()
	return nil
}

// secimYaz açık mı kapalı mı olunduğunu hemen diske yazar: motor çökerse
// gerekir. Bilgisayarın açılış sayısıyla yazılır, sonraki açılışta geçmez.
func (m *Motor) secimYaz(kapali bool) {
	if err := errors.Join(m.d.SecimYaz(m.a.AcilisNo(), kapali), m.d.Kaydet()); err != nil {
		m.a.Gunluk("seçim yazılamadı: " + err.Error())
	}
}

// OturumAcildi kullanıcı Windows oturumunu açınca "Bilgisayarla birlikte
// başlat" ayarını uygular. Servisin başlaması buna yetmez: Windows'un hızlı
// başlatmasında servis kapanmadan önceki haliyle sürer.
func (m *Motor) OturumAcildi() error {
	kapali := m.d.BaslangicKapali()
	m.mu.Lock()
	m.elle = kapali
	m.mu.Unlock()
	m.secimYaz(kapali)
	m.adim()
	return nil
}

// Surdur kartı yeniden açar. Başka VPN açıksa hata değildir: motor bekler.
func (m *Motor) Surdur() error {
	m.mu.Lock()
	m.elle = false
	m.denendi = time.Time{}
	m.mu.Unlock()
	m.secimYaz(false)
	m.adim()
	if d := m.Durum(); d.Hal == Hata {
		return errors.New(d.Neden)
	}
	return nil
}

// Durum şu anki özeti verir.
func (m *Motor) Durum() Durum {
	m.mu.Lock()
	k := m.acik
	d := Durum{Hal: m.hal, Surum: m.a.Surum, Basladi: m.basla}
	switch m.hal {
	case Duraklatildi:
		d.Neden = "elle duraklatıldı; engelli siteler açılmaz, internet normal çalışır"
	case VPNBekliyor:
		d.VPN = m.vpn.Ad
		d.Neden = "başka bir VPN açık (" + m.vpn.Ad + "); kapanınca kendiliğinden devam eder"
		if len(m.vpnUcu) > 0 {
			d.Neden += ". VPN bağlanamıyorsa kapatıp yeniden bağlan"
		}
	case Hata:
		d.Neden, d.Kod = m.hata, m.kod
	}
	m.mu.Unlock()
	d.Site = len(m.d.TumAdlar())
	d.GizliDNS = m.d.GizliDNS()
	d.IPTV = m.d.IPTV()
	for _, y := range m.yak.Yayinlar() {
		d.Yayin++
		if y.Engelli {
			d.YayinEngelli++
		}
	}
	d.Acik = m.yak.Acik()
	if k != nil {
		d.Rota = k.rota.Sayi()
	}
	return d
}

// adim ağa ve VPN'e bakar, kartı açar ya da kapatır.
func (m *Motor) adim() {
	m.adimMu.Lock()
	defer m.adimMu.Unlock()

	m.mu.Lock()
	acik := m.acik
	elle := m.elle
	yenile, neden := acik != nil && m.yenilenecek == acik, m.yenilemeNedeni
	m.yenilenecek = nil
	m.mu.Unlock()
	var bizim uint64
	if acik != nil {
		bizim = acik.uc.Luid()
	}
	fiz, fizHata := m.a.Fiziksel(bizim)
	vpn, vpnHata := m.a.VPN(bizim)
	an := m.a.Saat()

	m.mu.Lock()
	agDegisti := fizHata == nil && (!m.fizVar || !reflect.DeepEqual(fiz, m.fiz))
	if fizHata == nil {
		m.fiz, m.fizVar = fiz, true
	} else if acik == nil {
		m.fizVar = false
	}
	if vpnHata == nil {
		if m.vpn.Var && !vpn.Var && m.vpnGitti.IsZero() {
			m.vpnGitti = an
		}
		if vpn.Var {
			if !m.vpn.Var && acik != nil {
				// Kart kapanınca sahte IP'ler ölür. VPN sunucusuna adla bağlandıysa
				// yeniden bağlanırken gerçek IP almalı.
				for _, ad := range m.udpAdlari() {
					if m.vpnUcu == nil {
						m.vpnUcu = map[string]bool{}
					}
					m.vpnUcu[ad] = true
				}
			}
			m.vpn, m.vpnGitti = vpn, time.Time{}
		} else if !m.vpnGitti.IsZero() && an.Sub(m.vpnGitti) >= vpnSonrasi {
			m.vpn, m.vpnGitti = ag.VPN{}, time.Time{}
		}
	}
	bekler := m.vpn.Var
	if agDegisti {
		m.kartSonra = time.Time{}
	}
	sogu := !m.denendi.IsZero() && an.Sub(m.denendi) < kartSogumasi || an.Before(m.kartSonra)
	m.mu.Unlock()
	if bekler {
		m.hat.kapat()
	} else {
		m.hat.ac()
	}

	if agDegisti {
		m.kimlik.Unut()
		m.cevap.AgDegisti()
		if acik != nil {
			m.a.Gunluk("ağ değişti")
			acik.uyandir()
		}
	}
	switch {
	case elle:
		m.kartKapat(acik, "duraklatıldı")
		m.halYaz(Duraklatildi, "", "")
	case bekler:
		m.kartKapat(acik, "başka VPN açıldı, bekleniyor")
		m.halYaz(VPNBekliyor, "", "")
	case yenile:
		m.kartKapat(acik, neden+"; yeniden açılacak")
		m.mu.Lock()
		sure := m.yenilendi(an)
		m.mu.Unlock()
		ne := "Windows sanal kartı kullanmıyordu; kart yeniden açılıyor"
		if sure > 0 {
			ne = fmt.Sprintf("Windows sanal kartı kullanmıyor; %d dk sonra yeniden denenecek, o zamana dek internet motorsuz çalışır", int(sure.Minutes()))
		}
		m.halYaz(Hata, "kart-yenileniyor", ne)
	case acik != nil:
		m.halYaz(Calisiyor, "", "")
	case fizHata != nil:
		m.halYaz(Hata, "ag-yok", "ağ bağlantısı yok; gelince kendiliğinden başlar")
	case vpnHata != nil:
		m.halYaz(Hata, "vpn-yoklama", "başka VPN açık mı anlaşılamadı: "+vpnHata.Error())
	case sogu:
	default:
		if err := m.kartAc(); err != nil {
			m.a.Gunluk("kart açılamadı: " + err.Error())
			m.mu.Lock()
			m.denendi = an
			m.mu.Unlock()
			m.halYaz(Hata, "kart", "sanal kart açılamadı: "+err.Error())
			return
		}
		m.a.Gunluk("kart açıldı")
		m.halYaz(Calisiyor, "", "")
	}
}

// halYaz durumu yazar; kod arayüzün okuduğu türdür (bkz. Durum.Kod), hata kişiye gösterilen cümle.
func (m *Motor) halYaz(h Hal, kod, hata string) {
	m.mu.Lock()
	m.hal, m.kod, m.hata = h, kod, hata
	m.mu.Unlock()
}

func (m *Motor) kartAc() error {
	ctx, iptal := context.WithCancel(context.Background())
	takildi := m.takilirsa(kartAcilis, "kart açılırken takıldı")
	defer takildi.Stop()
	uc, err := m.a.KartAc(ctx, yakala.KartAyari{Cevapla: m.cevap.Cevapla, Tablo: m.tablo, Yakala: m.yak, Gunluk: m.a.Gunluk})
	if err != nil {
		iptal()
		return err
	}
	k := &acikKart{uc: uc, iptal: iptal, tazele: make(chan struct{}, 1)}
	k.rota = &rota.Yonetici{
		T:     m.a.Rota(uc.Luid(), uc.Durak()),
		Adlar: m.rotaAdlari,
		Coz:   m.b.Adresler,
		Temiz: m.rotaTemiz,
		Korunan: func(ip netip.Addr) bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			return rota.Korunan(m.fiz, ip)
		},
		Saat: m.a.Saat,
	}
	k.isler.Go(func() { m.rotaDongusu(ctx, k) })
	k.isler.Go(func() { m.windowsuYokla(ctx, k) })
	k.isler.Go(func() {
		dnsAdresi := netip.AddrPortFrom(uc.Durak(), 53).String()
		yolAdresi := netip.AddrPortFrom(m.tablo.BekciAdresi(), yakala.BekciPortu).String()
		sor := bekciSorusu(func(ctx context.Context) error { return kartiSor(ctx, dnsAdresi) },
			func(ctx context.Context) error { return yoluSor(ctx, yolAdresi) }, m.a.Gunluk, yolKapatir)
		var son error
		bekci(ctx, bekciAraligi, func(ctx context.Context) error { son = sor(ctx); return son }, m.kararVer(uc.Luid()),
			func() { m.takildi(fmt.Sprintf("motor cevap vermiyor (%v)", son)) },
			func() { m.yenileIste(k, "Windows sanal kartı kesti") })
	})
	m.mu.Lock()
	m.acik = k
	m.mu.Unlock()
	return nil
}

// takilirsa iş sure içinde bitmezse süreci bitirir: yarım kalan kart Windows'un
// DNS'ini susturur, süreçle birlikte kalkar.
func (m *Motor) takilirsa(sure time.Duration, ne string) *time.Timer {
	return time.AfterFunc(sure, func() {
		m.takildi(ne)
	})
}

func (m *Motor) kartKapat(k *acikKart, neden string) {
	if k == nil {
		return
	}
	m.mu.Lock()
	m.acik = nil
	m.mu.Unlock()
	takildi := m.takilirsa(m.kapanisSuresi, "kart kapanırken takıldı")
	defer takildi.Stop()
	k.iptal() // karttan geçen bağlantılar da kapanır
	k.isler.Wait()
	k.rota.Kapat()
	if err := k.uc.Kapat(); err != nil {
		m.a.Gunluk("kart kapatılırken: " + err.Error())
	}
	m.a.Gunluk("kart kapandı: " + neden)
}

func (m *Motor) kapat() {
	m.adimMu.Lock()
	defer m.adimMu.Unlock()
	m.mu.Lock()
	k := m.acik
	m.elle = true
	m.mu.Unlock()
	m.kartKapat(k, "motor durduruldu")
	m.b.Durdur()
}

// rotaAdlari gerçek IP'leri karta yönlenecek sitelerdir.
func (m *Motor) rotaAdlari() []string {
	adlar := m.d.TumAdlar()
	if m.d.IPTV() {
		adlar = append(adlar, m.d.Yayinlar()...)
	}
	slices.Sort(adlar)
	return slices.DeleteFunc(slices.Compact(adlar), m.d.Haric)
}

// rotaDongusu site listesi değişince ve düzenli aralıkla rotaları yeniler.
func (m *Motor) rotaDongusu(ctx context.Context, k *acikKart) {
	tik := time.NewTicker(2 * time.Second)
	defer tik.Stop()
	liste := "\x00"
	var son time.Time
	for {
		l := strings.Join(m.rotaAdlari(), ",")
		if l != liste || time.Since(son) >= rotaAraligi {
			k.rota.Yenile(ctx)
			liste, son = l, time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-k.tazele:
			son = time.Time{}
		case <-tik.C:
		}
	}
}

// Ozet durumu ekrana yazılacak satırlar hâlinde verir.
func (d Durum) Ozet() []string {
	ad := map[Hal]string{Calisiyor: "çalışıyor", Duraklatildi: "duraklatıldı", VPNBekliyor: "VPN bekleniyor", Hata: "çalışmıyor"}[d.Hal]
	if ad == "" {
		ad = "başlıyor"
	}
	l := []string{"Aralık " + ad}
	if d.Neden != "" {
		l = append(l, "  "+d.Neden)
	}
	dnsi := "ağın kendi DNS'i"
	if d.GizliDNS {
		dnsi = "şifreli"
	}
	return append(l,
		fmt.Sprintf("  %d engelli site öğrenildi, %d adres karttan geçiyor, %d açık bağlantı", d.Site, d.Rota, d.Acik),
		"  DNS: "+dnsi,
		"  sürüm "+d.Surum+", başlangıç "+d.Basladi.Local().Format("02.01.2006 15:04"))
}
