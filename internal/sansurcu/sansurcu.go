// Package sansurcu testlerde kullanılan sahte bir DPI/sansür kutusudur.
// Bağlantılar net.Pipe üzerinden kurulur; böylece istemcinin her Write'ı
// sansürcüye ayrı bir parça olarak ulaşır ve testler belirlenimli olur.
package sansurcu

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// Kural sansürcünün neyi nasıl engelleyeceğini söyler.
type Kural struct {
	Yasak  []string                     // son ek eşleşmesi
	Tepki  string                       // "sessiz" | "rst" | "sahte-sertifika" | "ip" | "kis" (bant daraltma); düz HTTP'de ayrıca "engel-sayfasi"
	Yakala func(parcalar [][]byte) bool // sansürcü bu parçalardan SNI'ı okuyabildi mi; nil = hep okur
}

type adBilgisi struct {
	ad   string
	sira int
}

type sunucuKusuru struct {
	onek netip.Prefix
	f    func(parcalar [][]byte) bool
}

// Sansurcu sahte ağ yoludur.
type Sansurcu struct {
	mu       sync.Mutex
	kural    Kural
	adlar    map[string][]netip.Addr
	ipler    map[netip.Addr]adBilgisi
	kapali   map[string]bool
	zehirli  map[string]netip.Addr
	yavas    map[string]time.Duration
	engelli  map[netip.Addr]bool // TCP hiç kurulamayan adresler
	kendi    map[string]bool     // sunucuları SNI'a bakmadan kendi sertifikasını veren adlar
	kusurlar []sunucuKusuru
	ham      map[string]string       // TLS bilmeyen sunucular: ad → bağlanınca söylediği ilk söz
	kapi     map[netip.AddrPort]bool // bağlantıyı hemen reddeden kapılar
	sayfa    map[string]int          // adın verdiği sayfanın boyu
	dinle    func(sni string)        // sunucu ucunda görülen her SNI
	istekler map[string]int          // sunucuya ulaşan düz HTTP istekleri (Host → sayı)
	acik     map[net.Conn]struct{}
	bitti    bool
	bitis    chan struct{} // kapat'ta kapanır; bekleyen gecikmeleri keser
	wg       sync.WaitGroup

	sert *sertifikalar
}

// Yeni sansürcüyü kurar; test bitince bağlantıları kapatır.
func Yeni(t testing.TB, k Kural) *Sansurcu {
	t.Helper()
	switch k.Tepki {
	case "", "sessiz", "rst", "sahte-sertifika", "ip", "kis", "engel-sayfasi":
	default:
		t.Fatalf("bilinmeyen sansürcü tepkisi %q", k.Tepki)
	}
	sert, err := yeniSertifikalar()
	if err != nil {
		t.Fatalf("test sertifikası üretilemedi: %v", err)
	}
	s := &Sansurcu{
		kural:    k,
		adlar:    map[string][]netip.Addr{},
		ipler:    map[netip.Addr]adBilgisi{},
		kapali:   map[string]bool{},
		zehirli:  map[string]netip.Addr{},
		yavas:    map[string]time.Duration{},
		engelli:  map[netip.Addr]bool{},
		kendi:    map[string]bool{},
		ham:      map[string]string{},
		kapi:     map[netip.AddrPort]bool{},
		sayfa:    map[string]int{},
		istekler: map[string]int{},
		acik:     map[net.Conn]struct{}{},
		bitis:    make(chan struct{}),
		sert:     sert,
	}
	t.Cleanup(s.kapat)
	return s
}

func (s *Sansurcu) kapat() {
	s.mu.Lock()
	if !s.bitti {
		close(s.bitis)
	}
	s.bitti = true
	for c := range s.acik {
		c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func norm(ad string) string { return strings.ToLower(strings.TrimSuffix(ad, ".")) }

// Kok test sertifika kökünü verir.
func (s *Sansurcu) Kok() *x509.CertPool { return s.sert.havuz }

// KuralDegis kuralı çalışırken değiştirir; açık bağlantıları etkilemez.
func (s *Sansurcu) KuralDegis(k Kural) {
	s.mu.Lock()
	s.kural = k
	s.mu.Unlock()
}

// SunucuKusuru önekteki sunucunun, f(parcalar) true ise bağlantıyı RST ile
// kesmesini sağlar.
func (s *Sansurcu) SunucuKusuru(onek netip.Prefix, f func(parcalar [][]byte) bool) {
	s.mu.Lock()
	s.kusurlar = append(s.kusurlar, sunucuKusuru{onek, f})
	s.mu.Unlock()
}

// Kapat adın gerçekten kapalı olmasını sağlar: tüm IP'leri her SNI ile ölüdür.
func (s *Sansurcu) Kapat(ad string) {
	s.mu.Lock()
	s.kapali[norm(ad)] = true
	s.mu.Unlock()
}

// Engelle ip'ye TCP bağlantısının hiç kurulamamasını sağlar (kurala bakmadan).
func (s *Sansurcu) Engelle(ip netip.Addr) {
	s.mu.Lock()
	s.engelli[ip.Unmap()] = true
	s.mu.Unlock()
}

// KendiSertifikasi adın sunucularının, el sıkışmadaki ada bakmadan hep adın
// kendi sertifikasını vermesini sağlar (başka sitenin sunucusuna gelmiş gibi).
func (s *Sansurcu) KendiSertifikasi(ad string) {
	s.mu.Lock()
	s.kendi[norm(ad)] = true
	s.mu.Unlock()
}

// Yavaslat SNI'ı ad (ya da alt alanı) olan el sıkışmaya sunucunun d gecikmeyle
// cevap vermesini sağlar: engel değil, yavaş bir site taklidi. Aynı sunucuya
// başka adla gelen el sıkışma hızlı cevap alır.
func (s *Sansurcu) Yavaslat(ad string, d time.Duration) {
	s.mu.Lock()
	s.yavas[norm(ad)] = d
	s.mu.Unlock()
}

// yavaslik sni için gecikmeyi verir (en uzun eşleşen son ek); kilit tutulurken çağrılır.
// HamSunucu adın sunucusunu TLS bilmeyen bir sunucu yapar: bağlanınca selam'ı
// (boş olabilir) yollar, sonra gelen her şeyi geri yollar.
func (s *Sansurcu) HamSunucu(ad, selam string) {
	s.mu.Lock()
	s.ham[norm(ad)] = selam
	s.mu.Unlock()
}

// KapaliKapi adın bütün adreslerinde bu kapıya bağlantıyı hemen reddettirir.
func (s *Sansurcu) KapaliKapi(ad string, kapi uint16) {
	ipler := s.Adresler(ad)
	s.mu.Lock()
	for _, ip := range ipler {
		s.kapi[netip.AddrPortFrom(ip, kapi)] = true
	}
	s.mu.Unlock()
}

// Sayfa adın TLS sunucusunun verdiği sayfayı boy bayt yapar.
func (s *Sansurcu) Sayfa(ad string, boy int) {
	s.mu.Lock()
	s.sayfa[norm(ad)] = boy
	s.mu.Unlock()
}

// Dinle hatta görülen her SNI için f'yi çağırır.
func (s *Sansurcu) Dinle(f func(sni string)) {
	s.mu.Lock()
	s.dinle = f
	s.mu.Unlock()
}

// Istekler adın sunucusuna düz HTTP ile ulaşan istek sayısıdır.
func (s *Sansurcu) Istekler(ad string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.istekler[norm(ad)]
}

func (s *Sansurcu) yavaslik(sni string) time.Duration {
	var d time.Duration
	eslesen := -1
	for ad, g := range s.yavas {
		if (sni == ad || strings.HasSuffix(sni, "."+ad)) && len(ad) > eslesen {
			d, eslesen = g, len(ad)
		}
	}
	return d
}

// Adresler ada türetilmiş iki sahte IP verir (10.x.y.z); aynı ad hep aynı IP'leri alır.
func (s *Sansurcu) Adresler(ad string) []netip.Addr {
	ad = norm(ad)
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]netip.Addr(nil), s.adresler(ad)...)
}

func (s *Sansurcu) adresler(ad string) []netip.Addr {
	if a, ok := s.adlar[ad]; ok {
		return a
	}
	for sayac := 0; ; sayac++ {
		h := sha256.Sum256([]byte(fmt.Sprintf("%s#%d", ad, sayac)))
		a0 := netip.AddrFrom4([4]byte{10, h[0], h[1], h[2] &^ 1})
		a1 := netip.AddrFrom4([4]byte{10, h[0], h[1], h[2] | 1})
		if _, var0 := s.ipler[a0]; var0 {
			continue
		}
		if _, var1 := s.ipler[a1]; var1 {
			continue
		}
		s.ipler[a0] = adBilgisi{ad, 0}
		s.ipler[a1] = adBilgisi{ad, 1}
		s.adlar[ad] = []netip.Addr{a0, a1}
		return s.adlar[ad]
	}
}

// Ad şifreli DNS gibi davranan çözücünün adıdır (hep doğru cevap verir).
func (s *Sansurcu) Ad() string { return "sansurcu-sifreli" }

// Coz adın doğru (sahte) adreslerini verir.
func (s *Sansurcu) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.Adresler(ad), nil
}

// DuzCozucu zehirlenebilen düz DNS gibi davranan çözücüdür.
type DuzCozucu struct{ s *Sansurcu }

// DuzCozucu düz DNS taklidini verir.
func (s *Sansurcu) DuzCozucu() *DuzCozucu { return &DuzCozucu{s} }

// Ad çözücünün adıdır.
func (d *DuzCozucu) Ad() string { return "sansurcu-duz" }

// Coz zehirlenmiş ad için sahte IP'yi, diğerlerinde doğruyu verir.
func (d *DuzCozucu) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d.s.mu.Lock()
	ip, zehirli := d.s.zehirli[norm(ad)]
	d.s.mu.Unlock()
	if zehirli {
		return []netip.Addr{ip}, nil
	}
	return d.s.Adresler(ad), nil
}

// Zehirle düz çözücünün o ad için verilen IP'yi dönmesini sağlar.
func (s *Sansurcu) Zehirle(ad string, ip netip.Addr) {
	s.mu.Lock()
	s.zehirli[norm(ad)] = ip
	s.mu.Unlock()
}

// Superonline ilk parça 5 bayttan kısaysa SNI'ı göremeyen sansürcüyü taklit eder.
func Superonline() func([][]byte) bool {
	return func(parcalar [][]byte) bool {
		return len(parcalar) > 0 && len(parcalar[0]) >= 5
	}
}

func yasakMi(k Kural, ad string) bool {
	ad = norm(ad)
	for _, y := range k.Yasak {
		y = norm(y)
		if ad == y || strings.HasSuffix(ad, "."+y) {
			return true
		}
	}
	return false
}

func zamanAsimi(ag, adres string, err error) error {
	return &net.OpError{Op: "dial", Net: ag, Err: err}
}

// Cevir istemciye sansürcünün önünden geçen bir bağlantı verir.
// adres bir IP (ör. Adresler'den) ya da ad olabilir; bilinmeyen IP'ler de kabul edilir.
func (s *Sansurcu) Cevir(ctx context.Context, ag, adres string) (net.Conn, error) {
	if ag != "tcp" && ag != "tcp4" {
		return nil, &net.OpError{Op: "dial", Net: ag, Err: net.UnknownNetworkError(ag)}
	}
	host, portS, err := net.SplitHostPort(adres)
	if err != nil {
		return nil, &net.OpError{Op: "dial", Net: ag, Err: err}
	}
	var port int
	fmt.Sscanf(portS, "%d", &port)
	ip, err := netip.ParseAddr(host)
	if err != nil {
		ip = s.Adresler(host)[0]
	}
	ip = ip.Unmap()
	if err := ctx.Err(); err != nil {
		return nil, zamanAsimi(ag, adres, err)
	}

	s.mu.Lock()
	bilgi, kayitli := s.ipler[ip]
	kural := s.kural
	engelli := s.engelli[ip]
	reddeder := s.kapi[netip.AddrPortFrom(ip, uint16(port))]
	if s.bitti {
		s.mu.Unlock()
		return nil, zamanAsimi(ag, adres, net.ErrClosed)
	}
	s.mu.Unlock()
	if reddeder {
		return nil, zamanAsimi(ag, adres, os.NewSyscallError("connect", syscall.ECONNREFUSED))
	}
	if engelli || (kayitli && kural.Tepki == "ip" && bilgi.sira == 0 && yasakMi(kural, bilgi.ad)) {
		// TCP hiç kurulamaz: ctx bitene kadar bekle.
		<-ctx.Done()
		return nil, zamanAsimi(ag, adres, ctx.Err())
	}

	istemciUcu, ham := net.Pipe()
	sunucuUcu := yeniTamponlu(ham)
	w := &istemciBaglanti{Conn: istemciUcu, sunucu: sunucuUcu, hedef: net.TCPAddrFromAddrPort(netip.AddrPortFrom(ip, uint16(port)))}
	s.mu.Lock()
	if s.bitti {
		s.mu.Unlock()
		istemciUcu.Close()
		sunucuUcu.Close()
		return nil, zamanAsimi(ag, adres, net.ErrClosed)
	}
	s.acik[istemciUcu] = struct{}{}
	s.acik[ham] = struct{}{}
	s.wg.Add(2)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		sunucuUcu.pompala()
	}()
	go func() {
		defer s.wg.Done()
		s.sunucuTarafi(sunucuUcu, w, netip.AddrPortFrom(ip, uint16(port)), bilgi, kayitli)
		s.mu.Lock()
		delete(s.acik, ham)
		delete(s.acik, istemciUcu)
		s.mu.Unlock()
	}()
	return w, nil
}

// istemciBaglanti istemcinin gördüğü bağlantıdır; RST'yi ECONNRESET olarak bildirir.
type istemciBaglanti struct {
	net.Conn
	sunucu *tamponluBaglanti
	hedef  net.Addr
	rst    atomic.Bool
}

func (w *istemciBaglanti) RemoteAddr() net.Addr { return w.hedef }

func (w *istemciBaglanti) rstHatasi(op string, err error) error {
	if err != nil && w.rst.Load() {
		if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
			return &net.OpError{Op: op, Net: "tcp", Err: os.NewSyscallError(op, syscall.ECONNRESET)}
		}
	}
	return err
}

func (w *istemciBaglanti) Read(p []byte) (int, error) {
	n, err := w.Conn.Read(p)
	return n, w.rstHatasi("read", err)
}

func (w *istemciBaglanti) Write(p []byte) (int, error) {
	n, err := w.Conn.Write(p)
	return n, w.rstHatasi("write", err)
}

// sifirla bağlantıyı RST ile koparır.
func (w *istemciBaglanti) sifirla() {
	w.rst.Store(true)
	w.sunucu.iptal()
}

// tamponluBaglanti sunucu ucunun yazdıklarını sınırsız bir kuyrukta tutar.
// net.Pipe'ın, okuyan gelene kadar yazanı bloklaması gerçek TCP'de olmayan
// kilitlenmeler yaratır (ör. istemci sertifikayı reddedip alarm yollarken
// sunucu hâlâ el sıkışma mesajını yazıyordur). Okuma yönü (istemciden gelen
// parçalar) aynen kalır, yani parça sınırları korunur.
type tamponluBaglanti struct {
	net.Conn
	mu        sync.Mutex
	degisti   *sync.Cond
	kuyruk    [][]byte
	kapaniyor bool
	hata      error
}

func yeniTamponlu(c net.Conn) *tamponluBaglanti {
	t := &tamponluBaglanti{Conn: c}
	t.degisti = sync.NewCond(&t.mu)
	return t
}

func (t *tamponluBaglanti) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hata != nil {
		return 0, t.hata
	}
	if t.kapaniyor {
		return 0, io.ErrClosedPipe
	}
	t.kuyruk = append(t.kuyruk, append([]byte(nil), p...))
	t.degisti.Signal()
	return len(p), nil
}

// pompala kuyruktaki baytları sırayla alttaki bağlantıya yazar; kuyruk
// boşalıp Close çağrılmışsa bağlantıyı kapatır.
func (t *tamponluBaglanti) pompala() {
	for {
		t.mu.Lock()
		for len(t.kuyruk) == 0 && !t.kapaniyor {
			t.degisti.Wait()
		}
		if len(t.kuyruk) == 0 {
			t.mu.Unlock()
			t.Conn.Close()
			return
		}
		b := t.kuyruk[0]
		t.kuyruk = t.kuyruk[1:]
		t.mu.Unlock()
		if _, err := t.Conn.Write(b); err != nil {
			t.mu.Lock()
			t.hata = err
			t.kuyruk = nil
			t.mu.Unlock()
			t.Conn.Close()
			return
		}
	}
}

// Close bekleyen yazıları teslim edip bağlantıyı kapatır.
func (t *tamponluBaglanti) Close() error {
	t.mu.Lock()
	t.kapaniyor = true
	t.degisti.Signal()
	t.mu.Unlock()
	return nil
}

// iptal bekleyenleri atıp bağlantıyı hemen kapatır.
func (t *tamponluBaglanti) iptal() {
	t.mu.Lock()
	t.kapaniyor = true
	t.hata = io.ErrClosedPipe
	t.kuyruk = nil
	t.degisti.Signal()
	t.mu.Unlock()
	t.Conn.Close()
}

// bosalt gelen her şeyi atar; bağlantı kapanana kadar sürer.
func bosalt(c net.Conn) {
	io.Copy(io.Discard, c)
}

func (s *Sansurcu) sunucuTarafi(c net.Conn, w *istemciBaglanti, uc netip.AddrPort, bilgi adBilgisi, kayitli bool) {
	defer c.Close()

	s.mu.Lock()
	olu := kayitli && s.kapali[bilgi.ad]
	selam, ham := s.ham[bilgi.ad]
	s.mu.Unlock()
	hedef := uc.Addr()
	switch {
	case olu:
		bosalt(c)
		return
	case kayitli && ham:
		io.WriteString(c, selam)
		io.Copy(c, c)
		return
	case uc.Port() == 80:
		s.httpSun(c, w, bilgi.ad)
		return
	}

	parcalar, tum := topla(c)
	if len(tum) == 0 {
		return
	}
	s.mu.Lock()
	kural := s.kural
	s.mu.Unlock()

	sni := ""
	if hs := elSikismaMesaji(tum); hs != nil {
		sni = sniOku(hs)
	}
	s.mu.Lock()
	dinle := s.dinle
	s.mu.Unlock()
	if dinle != nil && sni != "" {
		dinle(sni)
	}
	kis := false
	if sni != "" && yasakMi(kural, sni) && (kural.Yakala == nil || kural.Yakala(parcalar)) {
		switch kural.Tepki {
		case "sessiz":
			bosalt(c)
			return
		case "rst":
			w.sifirla()
			return
		case "sahte-sertifika":
			s.tlsSun(c, tum, s.sahteYapilandirma(), sni, false)
			return
		case "kis":
			kis = true
		}
	}

	s.mu.Lock()
	var kes bool
	for _, k := range s.kusurlar {
		if k.onek.Contains(hedef) && k.f(parcalar) {
			kes = true
			break
		}
	}
	s.mu.Unlock()
	if kes {
		w.sifirla()
		return
	}
	s.mu.Lock()
	gecikme := time.Duration(0)
	if sni != "" {
		gecikme = s.yavaslik(sni)
	}
	s.mu.Unlock()
	if gecikme > 0 {
		zaman := time.NewTimer(gecikme)
		select {
		case <-zaman.C:
		case <-s.bitis:
			zaman.Stop()
			return
		}
	}
	s.mu.Lock()
	sabit := kayitli && s.kendi[bilgi.ad]
	s.mu.Unlock()
	s.tlsSun(c, tum, s.gercekYapilandirma(bilgi.ad, sabit), sni, kis)
}

// topla ilk TLS el sıkışma mesajı tamamlanana kadar her Read'i ayrı parça olarak toplar.
func topla(c net.Conn) (parcalar [][]byte, tum []byte) {
	buf := make([]byte, 1<<16)
	for {
		n, err := c.Read(buf)
		if n > 0 {
			parcalar = append(parcalar, append([]byte(nil), buf[:n]...))
			tum = append(tum, buf[:n]...)
		}
		if tamam(tum) || err != nil {
			return
		}
	}
}

// kayitlardanEl, tum içindeki TLS kayıtlarının el sıkışma yüklerini birleştirir.
// tamamsa true döner (el sıkışma mesajı bitti ya da TLS değil / çözülemiyor).
func kayitlardanEl(tum []byte) (hs []byte, tamam bool) {
	if len(tum) < 5 {
		return nil, false
	}
	if tum[0] != 0x16 {
		return nil, true
	}
	pos := 0
	for pos+5 <= len(tum) {
		if tum[pos] != 0x16 {
			return hs, true
		}
		uz := int(tum[pos+3])<<8 | int(tum[pos+4])
		if pos+5+uz > len(tum) {
			return hs, false
		}
		hs = append(hs, tum[pos+5:pos+5+uz]...)
		pos += 5 + uz
		if len(hs) >= 1 && hs[0] != 1 {
			return hs, true // ClientHello değil
		}
		if len(hs) >= 4 && len(hs) >= 4+(int(hs[1])<<16|int(hs[2])<<8|int(hs[3])) {
			return hs, true
		}
	}
	return hs, false
}

func tamam(tum []byte) bool {
	if len(tum) > 1<<17 {
		return true
	}
	_, t := kayitlardanEl(tum)
	return t
}

func elSikismaMesaji(tum []byte) []byte {
	hs, _ := kayitlardanEl(tum)
	if len(hs) < 4 || hs[0] != 1 {
		return nil
	}
	return hs
}

// sniOku ClientHello'dan server_name'i çıkarır; bulamazsa "" verir.
func sniOku(hs []byte) string {
	p := hs[4:]
	atla := func(n int) bool {
		if len(p) < n {
			return false
		}
		p = p[n:]
		return true
	}
	uzun := func(b int) (int, bool) {
		if len(p) < b {
			return 0, false
		}
		n := 0
		for i := 0; i < b; i++ {
			n = n<<8 | int(p[i])
		}
		p = p[b:]
		return n, true
	}
	if !atla(2 + 32) {
		return ""
	}
	for _, b := range []int{1, 2, 1} { // oturum kimliği, şifre takımları, sıkıştırma
		n, ok := uzun(b)
		if !ok || !atla(n) {
			return ""
		}
	}
	n, ok := uzun(2)
	if !ok || len(p) < n {
		return ""
	}
	p = p[:n]
	for len(p) >= 4 {
		tur, _ := uzun(2)
		uz, _ := uzun(2)
		if len(p) < uz {
			return ""
		}
		govde := p[:uz]
		p = p[uz:]
		if tur != 0 {
			continue
		}
		if len(govde) < 5 {
			return ""
		}
		govde = govde[2:] // liste uzunluğu
		if govde[0] != 0 {
			return ""
		}
		l := int(govde[1])<<8 | int(govde[2])
		if len(govde) < 3+l {
			return ""
		}
		return norm(string(govde[3 : 3+l]))
	}
	return ""
}

// onekliBaglanti önce zaten okunmuş baytları, sonra bağlantının kendisini okutur.
type onekliBaglanti struct {
	net.Conn
	onek *bytes.Reader
}

func (o *onekliBaglanti) Read(p []byte) (int, error) {
	if o.onek.Len() > 0 {
		return o.onek.Read(p)
	}
	return o.Conn.Read(p)
}

// tlsSun el sıkışır ve her isteğe adın sayfasını verir; kis ise saniyede 20 KB ile.
func (s *Sansurcu) tlsSun(c net.Conn, onek []byte, cfg *tls.Config, ad string, kis bool) {
	tc := tls.Server(&onekliBaglanti{Conn: c, onek: bytes.NewReader(onek)}, cfg)
	if err := tc.Handshake(); err != nil {
		return
	}
	// el sıkışmadan sonra basit bir HTTP/1.1 cevabı ver; istemci isterse veri alabilsin.
	br := bufio.NewReader(tc)
	for {
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		io.Copy(io.Discard, req.Body)
		govde := []byte("tamam")
		s.mu.Lock()
		if n := s.sayfa[ad]; n > 0 {
			govde = make([]byte, n)
		}
		s.mu.Unlock()
		_, err = fmt.Fprintf(tc, "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: %d\r\n\r\n", len(govde))
		for err == nil && len(govde) > 0 {
			n := len(govde)
			if kis {
				n = min(n, 1<<10)
				select {
				case <-time.After(50 * time.Millisecond):
				case <-s.bitis:
					return
				}
			}
			_, err = tc.Write(govde[:n])
			govde = govde[n:]
		}
		if err != nil || req.Close {
			return
		}
	}
}

// httpSun düz HTTP isteğini okur. Sansürcü Host başlığına bakar ve bölmeden
// etkilenmez (17.12.2026'da gerçek hatta ölçüldü).
func (s *Sansurcu) httpSun(c net.Conn, w *istemciBaglanti, kayitliAd string) {
	istek, err := http.ReadRequest(bufio.NewReader(c))
	if err != nil {
		return
	}
	s.mu.Lock()
	kural := s.kural
	s.mu.Unlock()
	ana, _, _ := strings.Cut(istek.Host, ":")
	if yasakMi(kural, ana) {
		switch kural.Tepki {
		case "rst":
			w.sifirla()
			return
		case "engel-sayfasi":
			io.WriteString(c, "HTTP/1.1 307 Temporary Redirect\r\nLocation: http://aidiyet.esb.org.tr/landpage?ms=http://"+ana+"\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
			return
		}
		bosalt(c)
		return
	}
	s.mu.Lock()
	s.istekler[norm(ana)]++
	gecikme := s.yavaslik(kayitliAd)
	s.mu.Unlock()
	select {
	case <-time.After(gecikme):
	case <-s.bitis:
		return
	}
	io.Copy(io.Discard, istek.Body)
	io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nConnection: close\r\n\r\ntamam")
}

// gercekYapilandirma SNI'daki adın sertifikasını verir; sabit ise hep kayitliAd'ınkini.
func (s *Sansurcu) gercekYapilandirma(kayitliAd string, sabit bool) *tls.Config {
	return &tls.Config{
		SessionTicketsDisabled: true,
		NextProtos:             []string{"http/1.1"},
		GetCertificate: func(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
			ad := h.ServerName
			if ad == "" || sabit {
				ad = kayitliAd
			}
			if ad == "" {
				ad = "bilinmeyen.test"
			}
			return s.sert.yaprak(norm(ad))
		},
	}
}

func (s *Sansurcu) sahteYapilandirma() *tls.Config {
	return &tls.Config{
		SessionTicketsDisabled: true,
		NextProtos:             []string{"http/1.1"},
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return s.sert.yaprak("*.btk.gov.tr")
		},
	}
}

// sertifikalar bellekte üretilen test kökünü ve ona bağlı yaprak sertifikaları tutar.
type sertifikalar struct {
	havuz  *x509.CertPool
	kok    *x509.Certificate
	kokAnh *ecdsa.PrivateKey
	yapAnh *ecdsa.PrivateKey

	mu       sync.Mutex
	onbellek map[string]*tls.Certificate
	seri     int64
}

func yeniSertifikalar() (*sertifikalar, error) {
	kokAnh, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	yapAnh, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	sablon := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "aralik test kokü"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(48 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, sablon, sablon, &kokAnh.PublicKey, kokAnh)
	if err != nil {
		return nil, err
	}
	kok, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	havuz := x509.NewCertPool()
	havuz.AddCert(kok)
	return &sertifikalar{havuz: havuz, kok: kok, kokAnh: kokAnh, yapAnh: yapAnh, onbellek: map[string]*tls.Certificate{}, seri: 1}, nil
}

// yaprak ad için kökten imzalı sertifika üretir (önbellekli).
func (c *sertifikalar) yaprak(ad string) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := c.onbellek[ad]; ok {
		return s, nil
	}
	c.seri++
	sablon := &x509.Certificate{
		SerialNumber: big.NewInt(c.seri),
		Subject:      pkix.Name{CommonName: ad},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if ip, err := netip.ParseAddr(ad); err == nil {
		sablon.IPAddresses = []net.IP{ip.AsSlice()}
	} else {
		sablon.DNSNames = []string{ad}
	}
	der, err := x509.CreateCertificate(rand.Reader, sablon, c.kok, &c.yapAnh.PublicKey, c.kokAnh)
	if err != nil {
		return nil, err
	}
	s := &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: c.yapAnh}
	c.onbellek[ad] = s
	return s, nil
}
