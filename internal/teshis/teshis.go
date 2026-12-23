// Package teshis bir adın neden açılmadığını kontrollü denemelerle bulur:
// şifreli ve düz DNS'i karşılaştırır, aynı sunucuya zararsız bir adla
// bağlanır, aynı adı başka adreslerde ve kardeş adreste dener, paket bölmeyi
// sınar. Sonuç bir engel türü ve kullanıcıya gösterilecek düz Türkçe kanıt
// satırlarıdır. Denemeler yalnız TLS el sıkışmasıdır; sayfa istenmez.
package teshis

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"aralik/internal/cozucu"
	"aralik/internal/yollar"
	"aralik/internal/yontem"
)

// Tur bir adın engel türüdür.
type Tur string

// Engel türleri.
const (
	Acik           Tur = "acik"            // engel yok
	SNISessiz      Tur = "sni-sessiz"      // alan adı görülünce bağlantı sessizce yutuluyor
	SNIRST         Tur = "sni-rst"         // alan adı görülünce bağlantı kesiliyor
	IPEngeli       Tur = "ip"              // adres engelli; aynı ad başka adreste açılıyor
	DNSEngeli      Tur = "dns"             // düz DNS yalan söylüyor; doğru adres açık
	SahteSertifika Tur = "sahte-sertifika" // yolda *.btk.gov.tr sertifikası veriliyor
	Yavaslatma     Tur = "yavaslatma"      // bant daraltma (ölçümü sonraki aşamada)
	SiteKapali     Tur = "site-kapali"     // sunucu hiçbir yolla cevap vermiyor; engel kanıtı yok
	Bilinmiyor     Tur = "bilinmiyor"      // teşhis yapılamadı
)

// Turler bütün engel türlerini sabit sırayla verir.
func Turler() []Tur {
	return []Tur{Acik, SNISessiz, SNIRST, IPEngeli, DNSEngeli, SahteSertifika, Yavaslatma, SiteKapali, Bilinmiyor}
}

// Tek bir denemenin sonuç durumları (Deneme.Durum).
const (
	DurumAcik    = "acik"            // el sıkışma tamamlandı, sertifika doğrulandı
	DurumSessiz  = "sessiz"          // TCP kuruldu, el sıkışmaya cevap gelmedi
	DurumRST     = "rst"             // bağlantı RST ile kesildi
	DurumIP      = "ip"              // TCP kurulamadı
	DurumSahte   = "sahte-sertifika" // *.btk.gov.tr adına, istenen adı tutmayan sertifika
	DurumBozuk   = "bozuk-sertifika" // sunucu cevap verdi, sertifika başka nedenle doğrulanmadı
	DurumKapandi = "kapandi"         // bağlantı el sıkışmada kapatıldı (EOF)
	DurumAlarm   = "alarm"           // sunucu cevap verdi ama el sıkışmayı reddetti (TLS uyarısı)
	DurumYok     = "yok"             // gereken bağlantı kurucu yok (ör. tünel kurulu değil)
	DurumIptal   = "iptal"           // çağıranın bağlamı bitti; sonuç bilinmiyor
)

// VarsayilanSure Teshisci.Sure boşken kullanılan aşama zaman aşımıdır.
const VarsayilanSure = 3 * time.Second

// VarsayilanZararsiz Teshisci.ZararsizAd boşken kullanılan engelsiz addır.
const VarsayilanZararsiz = "www.example.com"

// ipBasinaEnCok aynı adrese aynı anda yapılabilecek en çok deneme sayısıdır.
const ipBasinaEnCok = 3

// Deneme tek bir el sıkışma denemesinin sonucudur.
type Deneme struct {
	Durum     string        // Durum* sabitlerinden biri
	Sure      time.Duration // denemenin başından sonucuna kadar geçen süre
	Sertifika [32]byte      // sunucunun yaprak sertifikasının SHA-256'sı; görülmediyse sıfır
}

// Sonuc bir adın teşhisidir.
type Sonuc struct {
	Ad    string
	Tur   Tur
	IPler []netip.Addr // şifreli DNS'in verdiği adresler
	Kanit []string     // ekranda gösterilecek Türkçe satırlar, adım sırasıyla
}

// Teshisci kontrollü denemelerle engel türünü bulur. Alanlar kurulduktan
// sonra değiştirilmemelidir; yöntemleri eşzamanlı çağrılabilir.
type Teshisci struct {
	Cevir yollar.Cevirici // doğrudan bağlantı kurar
	Tunel yollar.Cevirici // tünelden bağlantı kurar; nil = tünel yok
	// Sifreli DoH'tur. Duz ağın kendi DNS'idir (nil olabilir): bilgisayar
	// Aralık olmasa ona sorardı. Teşhis adı zaten açık SNI ile yazdığı için ağ
	// buradan yeni bir ad öğrenmez.
	Sifreli, Duz cozucu.Cozucu
	Kok          *x509.CertPool // sertifika kökleri; nil = sistem kökleri
	ZararsizAd   string         // "IP mi, alan adı mı" ayrımında kullanılan engelsiz ad
	Sure         time.Duration  // TCP kurma ve el sıkışma için ayrı ayrı zaman aşımı; 0 = 3 sn
	HizSuresi    time.Duration  // tek hız ölçümünün en uzun süresi; 0 = 5 sn

	mu    sync.Mutex
	sinir map[netip.Addr]*ipSiniri
}

func (t *Teshisci) sure() time.Duration {
	if t.Sure > 0 {
		return t.Sure
	}
	return VarsayilanSure
}

func (t *Teshisci) zararsiz() string {
	if t.ZararsizAd != "" {
		return t.ZararsizAd
	}
	return VarsayilanZararsiz
}

// ipSiniri bir adrese aynı anda yapılan denemeleri sınırlar.
type ipSiniri struct {
	yer      chan struct{}
	kullanan int
}

// yerAl ip için deneme hakkı alır; bırakma işlevini döner.
func (t *Teshisci) yerAl(ctx context.Context, ip netip.Addr) (func(), error) {
	t.mu.Lock()
	if t.sinir == nil {
		t.sinir = map[netip.Addr]*ipSiniri{}
	}
	s := t.sinir[ip]
	if s == nil {
		s = &ipSiniri{yer: make(chan struct{}, ipBasinaEnCok)}
		t.sinir[ip] = s
	}
	s.kullanan++
	t.mu.Unlock()

	birak := func() {
		t.mu.Lock()
		s.kullanan--
		if s.kullanan == 0 {
			delete(t.sinir, ip)
		}
		t.mu.Unlock()
	}
	select {
	case s.yer <- struct{}{}:
		return func() { <-s.yer; birak() }, nil
	case <-ctx.Done():
		birak()
		return nil, ctx.Err()
	}
}

// ilkYazan ilk Write'ı (ClientHello) yönteme göre bölerek yollar.
type ilkYazan struct {
	net.Conn
	y       yontem.Yontem
	yazildi bool
}

func (w *ilkYazan) Write(p []byte) (int, error) {
	if w.yazildi {
		return w.Conn.Write(p)
	}
	w.yazildi = true
	if err := yollar.Yolla(w.Conn, p, w.y); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Dene ip:443'e bağlanır ve ad için, ilk paketi y yöntemine göre yollayarak
// TLS el sıkışması yapar; sayfa istemez, sonra bağlantıyı kapatır. y.Hedef
// yok sayılır (adresi çağıran seçer); y.Tasima "tunel" ise Tunel kullanılır.
func (t *Teshisci) Dene(ctx context.Context, ad string, ip netip.Addr, y yontem.Yontem) Deneme {
	return t.dene(ctx, ad, ip, y, t.sure())
}

// dene Dene'nin aşama zaman aşımı verilebilen hâlidir.
func (t *Teshisci) dene(ctx context.Context, ad string, ip netip.Addr, y yontem.Yontem, sure time.Duration) Deneme {
	cevir := t.Cevir
	if y.Tasima == "tunel" {
		cevir = t.Tunel
	}
	if cevir == nil {
		return Deneme{Durum: DurumYok}
	}
	ip = ip.Unmap()
	birak, err := t.yerAl(ctx, ip)
	if err != nil {
		return Deneme{Durum: DurumIptal}
	}
	defer birak()

	basla := time.Now()
	tctx, tIptal := context.WithTimeout(ctx, sure)
	c, err := cevir(tctx, "tcp", netip.AddrPortFrom(ip, 443).String())
	tIptal()
	if err != nil {
		if ctx.Err() != nil {
			return Deneme{Durum: DurumIptal, Sure: time.Since(basla)}
		}
		return Deneme{Durum: DurumIP, Sure: time.Since(basla)}
	}
	defer c.Close()

	hctx, hIptal := context.WithTimeout(ctx, sure)
	defer hIptal()
	if son, ok := hctx.Deadline(); ok {
		c.SetDeadline(son)
	}
	tc := tls.Client(&ilkYazan{Conn: c, y: y}, &tls.Config{
		ServerName: ad,
		RootCAs:    t.Kok,
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"h2", "http/1.1"},
	})
	err = tc.HandshakeContext(hctx)
	d := Deneme{Sure: time.Since(basla)}
	if err == nil {
		d.Durum = DurumAcik
		if pc := tc.ConnectionState().PeerCertificates; len(pc) > 0 {
			d.Sertifika = sha256.Sum256(pc[0].Raw)
		}
		return d
	}
	if ctx.Err() != nil {
		d.Durum = DurumIptal
		return d
	}
	durum, yaprak := sinifla(err, ad)
	d.Durum = durum
	if yaprak != nil {
		d.Sertifika = sha256.Sum256(yaprak.Raw)
	}
	return d
}

// sinifla el sıkışma hatasını bir duruma çevirir; sertifika görüldüyse
// yaprağı da verir.
func sinifla(err error, ad string) (string, *x509.Certificate) {
	var dog *tls.CertificateVerificationError
	if errors.As(err, &dog) {
		var yaprak *x509.Certificate
		if len(dog.UnverifiedCertificates) > 0 {
			yaprak = dog.UnverifiedCertificates[0]
		}
		if yaprak != nil && btkMi(yaprak) && yaprak.VerifyHostname(ad) != nil {
			return DurumSahte, yaprak
		}
		return DurumBozuk, yaprak
	}
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) ||
		(errors.As(err, &ne) && ne.Timeout()) {
		return DurumSessiz, nil
	}
	if sifirlandi(err) {
		return DurumRST, nil
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, io.ErrClosedPipe) || errors.Is(err, net.ErrClosed) {
		return DurumKapandi, nil
	}
	var oe *net.OpError
	if errors.As(err, &oe) {
		if oe.Op == "remote error" {
			return DurumAlarm, nil // karşı taraf TLS uyarısı yolladı
		}
		return DurumKapandi, nil
	}
	// crypto/tls'nin protokol hataları: karşıdan bir şey geldi ama el sıkışma değil.
	return DurumAlarm, nil
}

// wsaeconnreset Windows'un RST hatasıdır; syscall.ECONNRESET onu kapsamaz.
const wsaeconnreset = syscall.Errno(10054)

func sifirlandi(err error) bool {
	var no syscall.Errno
	return errors.Is(err, syscall.ECONNRESET) || (errors.As(err, &no) && no == wsaeconnreset)
}

// btkMi sertifika adlarından biri btk.gov.tr ile bitiyor mu.
func btkMi(c *x509.Certificate) bool {
	for _, a := range append([]string{c.Subject.CommonName}, c.DNSNames...) {
		a = strings.TrimPrefix(norm(a), "*.")
		if a == "btk.gov.tr" || strings.HasSuffix(a, ".btk.gov.tr") {
			return true
		}
	}
	return false
}

func norm(ad string) string { return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ad), ".")) }

// KardesAdi ad için cozucu.Kardes tablosundaki kardeş adı verir: tablodaki
// anahtarın kendisi ya da alt alanı eşleşir, en uzun anahtar kazanır. Adın
// kendisi zaten kardeşse eşleşme yoktur.
func KardesAdi(ad string) (string, bool) {
	ad = norm(ad)
	anahtar, hedef := "", ""
	for k, v := range cozucu.Kardes {
		k = norm(k)
		if (ad == k || strings.HasSuffix(ad, "."+k)) && len(k) > len(anahtar) {
			anahtar, hedef = k, norm(v)
		}
	}
	if anahtar == "" || hedef == "" || hedef == ad {
		return "", false
	}
	return hedef, true
}

// cevapGeldi sunucunun (ya da sansürcünün değil, karşı tarafın) el sıkışmaya
// cevap verdiğini söyler.
func cevapGeldi(d Deneme) bool {
	return d.Durum == DurumAcik || d.Durum == DurumBozuk || d.Durum == DurumAlarm
}

// acildi aynı adla yapılan denemenin yolu açtığını söyler (sertifika sorunu
// sitenin kendisindeyse de yol açıktır).
func acildi(d Deneme) bool { return d.Durum == DurumAcik || d.Durum == DurumBozuk }

func tcpKuruldu(d Deneme) bool {
	return d.Durum != DurumIP && d.Durum != DurumIptal && d.Durum != DurumYok && d.Durum != ""
}

func sureYaz(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	s := fmt.Sprintf("%.1f", d.Seconds())
	s = strings.TrimSuffix(s, ".0")
	return strings.Replace(s, ".", ",", 1) + " sn"
}

func yontemAdi(y yontem.Yontem) string {
	if k := y.Kimlik(); k != "dogrudan" {
		return k
	}
	return "doğrudan"
}

func adresler(a []netip.Addr) string {
	s := make([]string, len(a))
	for i, ip := range a {
		s[i] = ip.String()
	}
	return strings.Join(s, ", ")
}

// durumYaz bir denemenin sonucunu kısa Türkçe anlatır.
func durumYaz(d Deneme, sure time.Duration) string {
	switch d.Durum {
	case DurumAcik:
		return "açıldı (" + sureYaz(d.Sure) + ")"
	case DurumSessiz:
		return sureYaz(sure) + " cevapsız kaldı"
	case DurumRST:
		return "el sıkışmada kesildi (RST)"
	case DurumKapandi:
		return "el sıkışmada kapatıldı"
	case DurumIP:
		return "TCP bağlantısı " + sureYaz(sure) + " içinde kurulamadı"
	case DurumSahte:
		return "yerine *.btk.gov.tr adına sahte sertifika geldi"
	case DurumBozuk:
		return "cevap verdi ama sertifika doğrulanmadı"
	case DurumAlarm:
		return "cevap verdi ama el sıkışmayı reddetti"
	case DurumYok:
		return "denenemedi (bağlantı yolu yok)"
	}
	return "yarıda kesildi"
}

// denemeYaz durumYaz'ın cümle içinde öznesiyle kullanılan hâlidir.
func denemeYaz(d Deneme, sure time.Duration) string {
	if d.Durum == DurumIP {
		return durumYaz(d, sure)
	}
	return "bağlantı " + durumYaz(d, sure)
}

// is tek bir denemenin tarifidir.
type is struct {
	ad     string // SNI
	ip     netip.Addr
	y      yontem.Yontem
	kardes string // kardeş adresin adı; boşsa asıl adın adresi
}

// ilkAcilan işleri paralel dener (aynı adrese en çok 3) ve kabul edilen en
// küçük sıradaki işi verir; yoksa -1. Bir iş kabul edilince ondan sonrakiler
// iptal edilir, öncekilerin bitmesi beklenir; böylece sonuç belirlenimlidir.
func (t *Teshisci) ilkAcilan(ctx context.Context, isler []is, kabul func(is, Deneme) bool) (int, []Deneme) {
	n := len(isler)
	sonuc := make([]Deneme, n)
	iptaller := make([]context.CancelFunc, n)
	biten := make(chan int, n)
	for i, w := range isler {
		ictx, iptal := context.WithCancel(ctx)
		iptaller[i] = iptal
		go func() {
			sonuc[i] = t.Dene(ictx, w.ad, w.ip, w.y)
			biten <- i
		}()
	}
	enIyi := -1
	for range n {
		i := <-biten
		if kabul(isler[i], sonuc[i]) && (enIyi < 0 || i < enIyi) {
			enIyi = i
			for j := i + 1; j < n; j++ {
				iptaller[j]()
			}
		}
	}
	for _, iptal := range iptaller {
		iptal()
	}
	return enIyi, sonuc
}

// Bak adın engel türünü bulur. Sıra: şifreli DNS → ağın DNS'iyle karşılaştırma →
// doğrudan deneme (aynı anda aynı adrese zararsız adla deneme; doğrudan yol
// sessiz kalır ya da TCP kurulamazsa, engel saymadan önce iki kat süreyle bir
// kez daha) → başka adresler ve kardeş adres → paket bölme yöntemleri.
func (t *Teshisci) Bak(ctx context.Context, ad string) Sonuc {
	ad = norm(ad)
	s := Sonuc{Ad: ad}
	yaz := func(bicim string, a ...any) { s.Kanit = append(s.Kanit, fmt.Sprintf(bicim, a...)) }
	bitir := func(tur Tur) Sonuc { s.Tur = tur; return s }
	yarida := func() Sonuc {
		yaz("Teşhis yarıda kesildi; sonuç yok")
		return bitir(Bilinmiyor)
	}
	sure := t.sure()

	// 1. Şifreli DNS.
	if t.Sifreli == nil {
		yaz("Şifreli DNS tanımlı değil; teşhis yapılamadı")
		return bitir(Bilinmiyor)
	}
	ipler, err := t.coz(ctx, t.Sifreli, ad)
	if err != nil || len(ipler) == 0 {
		if ctx.Err() != nil {
			return yarida()
		}
		neden := "adres yok"
		if err != nil {
			neden = err.Error()
		}
		yaz("Şifreli DNS cevap vermedi (%s); teşhis yapılamadı", neden)
		return bitir(Bilinmiyor)
	}
	s.IPler = ipler
	yaz("Şifreli DNS %d adres verdi: %s", len(ipler), adresler(ipler))
	ip0 := ipler[0]

	// 2. Ağın DNS'i (arka planda), 3. doğrudan ve 4. zararsız ad (aynı anda).
	var duzIP []netip.Addr
	var duzHata error
	duzBitti := make(chan struct{})
	go func() {
		defer close(duzBitti)
		if t.Duz != nil {
			duzIP, duzHata = t.coz(ctx, t.Duz, ad)
		}
	}()
	// Zararsız ad 2×Sure bekler: doğrudan yolun ikinci denemesiyle aynı anda biter.
	zctx, zIptal := context.WithCancel(ctx)
	zch := make(chan Deneme, 1)
	go func() { zch <- t.dene(zctx, t.zararsiz(), ip0, yontem.Dogrudan(), 2*sure) }()
	ilk := t.Dene(ctx, ad, ip0, yontem.Dogrudan())
	d := ilk
	var ikinci *Deneme
	if ilk.Durum == DurumSessiz || ilk.Durum == DurumIP {
		// Yavaş site engelli sanılmasın: bir kez daha, iki kat süreyle.
		d2 := t.dene(ctx, ad, ip0, yontem.Dogrudan(), 2*sure)
		ikinci, d = &d2, d2
	}
	if d.Durum != DurumSessiz && d.Durum != DurumRST && d.Durum != DurumKapandi && d.Durum != DurumIP {
		zIptal() // zararsız ada gerek kalmadı
	}
	z := <-zch
	zIptal()
	<-duzBitti

	zehir := false
	switch {
	case t.Duz == nil:
	case duzHata != nil:
		if ctx.Err() != nil {
			return yarida()
		}
		yaz("Ağın DNS'i cevap vermedi; karşılaştırma yapılamadı")
	case cozucu.Zehirli(duzIP, ipler):
		zehir = true
		if len(duzIP) == 0 {
			yaz("Ağın DNS'i boş cevap verdi, şifreli DNS adres buldu: ağın cevabı bastırılıyor")
		} else {
			yaz("Ağın DNS'i %s dedi, şifreli DNS %s: ağın cevabı değiştiriliyor", adresler(duzIP), adresler(ipler))
		}
	case d.Durum == DurumAcik && len(duzIP) > 0 && !slices.ContainsFunc(duzIP, func(a netip.Addr) bool { return icinde(ipler, a) }):
		if b := t.Dene(ctx, ad, duzIP[0], yontem.Dogrudan()); b.Durum == DurumBozuk || b.Durum == DurumSahte {
			zehir = true
			yaz("Ağın DNS'i %s dedi, orada site yerine geçersiz sertifikalı bir sunucu var: ağın cevabı değiştiriliyor", adresler(duzIP))
		} else {
			yaz("Ağın DNS'i başka adres verdi (%s), orada %s; bu tek başına engel değildir", adresler(duzIP), denemeYaz(b, sure))
		}
	default:
		yaz("Ağın DNS'i ile şifreli DNS uyumlu")
	}

	// 3. Doğrudan denemenin sonucu.
	if ikinci != nil {
		if ilk.Durum == DurumIP {
			yaz("%s adresine TCP bağlantısı %s içinde kurulamadı", ip0, sureYaz(sure))
		} else {
			yaz("Doğrudan bağlantı %s", durumYaz(ilk, sure))
		}
		switch {
		case cevapGeldi(*ikinci):
			yaz("Site yavaş cevap verdi (%s)", sureYaz(ikinci.Sure))
		case ikinci.Durum == DurumSahte, ikinci.Durum == DurumIptal, ikinci.Durum == DurumYok:
		default:
			yaz("Doğrudan bağlantı ikinci kez denendi: %s", durumYaz(*ikinci, 2*sure))
		}
	}
	switch d.Durum {
	case DurumIptal:
		return yarida()
	case DurumYok:
		yaz("Bağlantı kurucu tanımlı değil; deneme yapılamadı")
		return bitir(Bilinmiyor)
	case DurumAcik, DurumBozuk, DurumAlarm:
		switch d.Durum {
		case DurumAcik:
			if ikinci == nil {
				yaz("Doğrudan bağlantı açıldı (%s)", sureYaz(d.Sure))
			}
		case DurumBozuk:
			yaz("Sunucu cevap verdi ama sitenin kendi sertifikası doğrulanmadı: bu bir engel değil, sitenin sorunu")
		case DurumAlarm:
			yaz("Sunucu cevap verdi ama el sıkışmayı reddetti: bu bir engel değil, sunucu tarafında bir uyumsuzluk")
		}
		if zehir {
			yaz("Doğru adresle sunucuya ulaşıldı: engel yalnız DNS'te")
			return bitir(DNSEngeli)
		}
		return bitir(Acik)
	case DurumSahte:
		yaz("Sunucunun yerine *.btk.gov.tr adına sahte sertifika geldi: bağlantı yolda yakalanıyor")
		return bitir(SahteSertifika)
	default:
		if ikinci == nil {
			yaz("Doğrudan bağlantı %s", durumYaz(d, sure))
		}
	}

	// 4. Zararsız ad: aynı sunucu başka adla cevap veriyorsa engel alan adına bakıyordur.
	if z.Durum == DurumIptal && ctx.Err() != nil {
		return yarida()
	}
	if cevapGeldi(z) {
		yaz("Zararsız adla (%s) aynı sunucu cevap verdi: engel alan adına bakıyor", t.zararsiz())
		switch d.Durum {
		case DurumSessiz:
			return bitir(SNISessiz)
		case DurumRST, DurumKapandi:
			return bitir(SNIRST)
		}
		yaz("Aynı adrese TCP bağlantısı bir kuruldu, bir kurulamadı: hat kararsız")
		return bitir(Bilinmiyor)
	}
	yaz("Zararsız adla (%s) da %s: engel yalnız alan adına bakmıyor", t.zararsiz(), durumYaz(z, 2*sure))

	tcp := tcpKuruldu(ilk) || tcpKuruldu(d) || tcpKuruldu(z)

	// 5a. Aynı adın diğer adresleri ve kardeş adres; ancak biri açılırsa "ip".
	bol2 := yontem.Dogrudan()
	bol2.Bolme = []int{2}
	var isler []is
	for _, ip := range ipler[1:] {
		isler = append(isler, is{ad: ad, ip: ip, y: yontem.Dogrudan()}, is{ad: ad, ip: ip, y: bol2})
	}
	if kardes, ok := KardesAdi(ad); ok {
		kip, err := t.coz(ctx, t.Sifreli, kardes)
		var secilen netip.Addr
		for _, a := range kip {
			if !icinde(ipler, a) {
				secilen = a
				break
			}
		}
		switch {
		case err != nil || len(kip) == 0:
			if ctx.Err() != nil {
				return yarida()
			}
			yaz("Kardeş adres %s çözülemedi", kardes)
		case !secilen.IsValid():
			yaz("Kardeş adres %s aynı adreslere çıkıyor; ayrıca denenmedi", kardes)
		default:
			isler = append(isler,
				is{ad: ad, ip: secilen, y: yontem.Dogrudan(), kardes: kardes},
				is{ad: ad, ip: secilen, y: bol2, kardes: kardes})
		}
	}
	if len(isler) == 0 {
		yaz("Denenecek başka adres ya da kardeş adres yok")
	} else {
		i, sonuclar := t.ilkAcilan(ctx, isler, func(w is, d Deneme) bool {
			if w.kardes != "" {
				return d.Durum == DurumAcik // kardeş yalnız asıl adın sertifikası doğrulanırsa sayılır
			}
			return acildi(d)
		})
		if ctx.Err() != nil {
			return yarida()
		}
		for _, d := range sonuclar {
			tcp = tcp || tcpKuruldu(d)
		}
		if i >= 0 {
			w := isler[i]
			if w.kardes != "" {
				yaz("Kardeş adres %s (%s, %s) asıl adın sertifikasıyla açıldı: engel IP'ye bakıyor", w.kardes, w.ip, yontemAdi(w.y))
			} else {
				yaz("Aynı ad başka adreste (%s, %s) açıldı: engel IP'ye bakıyor", w.ip, yontemAdi(w.y))
			}
			return bitir(IPEngeli)
		}
		yaz("Başka adresler ve kardeş adres de açılmadı")
	}

	// 5b. İlk adreste paket bölme; açarsa engel alan adınadır.
	if d.Durum == DurumIP {
		yaz("İlk adrese TCP kurulamadığı için paket bölme denenmedi")
	} else {
		var yisler []is
		for _, y := range yontem.Temel() {
			if y.Tasima == "tunel" || (y.Hedef != "" && y.Hedef != "dns") || y.Kimlik() == "dogrudan" {
				continue
			}
			yisler = append(yisler, is{ad: ad, ip: ip0, y: y})
		}
		i, sonuclar := t.ilkAcilan(ctx, yisler, func(_ is, d Deneme) bool { return acildi(d) })
		if ctx.Err() != nil {
			return yarida()
		}
		for _, d := range sonuclar {
			tcp = tcp || tcpKuruldu(d)
		}
		if i >= 0 {
			yaz("Paket bölmeyle (%s) aynı sunucu açıldı: engel alan adına bakıyor", yontemAdi(yisler[i].y))
			if d.Durum == DurumSessiz {
				return bitir(SNISessiz)
			}
			return bitir(SNIRST)
		}
		yaz("Bilinen paket bölme yöntemlerinin hiçbiri açmadı")
	}

	if !tcp {
		yaz("Hiçbir adrese TCP bağlantısı kurulamadı: site kapalı da olabilir, bütün adresleri engelli de; tünelle denenmeden ayırt edilemez")
		return bitir(Bilinmiyor)
	}
	yaz("Sunucu hiçbir adla ve yöntemle cevap vermedi: site kapalı görünüyor, engel kanıtı yok")
	return bitir(SiteKapali)
}

func (t *Teshisci) coz(ctx context.Context, c cozucu.Cozucu, ad string) ([]netip.Addr, error) {
	cctx, iptal := context.WithTimeout(ctx, 2*t.sure())
	defer iptal()
	return c.Coz(cctx, ad)
}

func icinde(a []netip.Addr, x netip.Addr) bool {
	for _, y := range a {
		if y.Unmap() == x.Unmap() {
			return true
		}
	}
	return false
}
