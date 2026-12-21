// Package yakala sanal karta düşen bağlantıları beyne bağlar: hedef sahte bir
// IP ise ad bilinir, gerçek IP ise TLS açılışından ya da Host başlığından
// okunur. Şifreli trafik açılmaz. Kartın kendisi (sing-box) kart paketindedir.
package yakala

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"aralik/internal/aktar"
	"aralik/internal/beyin"
	"aralik/internal/dns"
	"aralik/internal/hafiza"
	"aralik/internal/yollar"
)

const (
	// ilkSoz istemcinin konuşması için beklenen süredir; susarsa sunucunun
	// önce konuştuğu bir protokol olabilir.
	ilkSoz = time.Second
	// ilkKayit konuşmaya başlayan istemcinin ilk kaydı tamamlama süresidir.
	ilkKayit = 15 * time.Second
	// engelBakis düz HTTP cevabı beklenirken sınamanın sonucuna bakma aralığıdır.
	engelBakis = 250 * time.Millisecond
)

// Akis karta düşen bir akışın hedefidir.
type Akis struct {
	Hedef netip.AddrPort
	Ad    string // sahte IP'nin adı; gerçek IP'de boş
}

// Bekçi, sahte aralıkta ayrılmış bekçi adresinin (dns.Tablo.BekciAdresi)
// BekciPortu'na bağlanıp BekciCevabi'nı bekler: DNS cevap verse de bağlantı
// yolu takılmışsa böyle anlaşılır. Kartın durağı olmaz: sing-tun durağı DNS
// adresi sayar, oraya giden her TCP bağlantısını DNS akışı diye kendisi açar.
const (
	BekciPortu  = 9
	BekciCevabi = "aralik\n"
)

// Bekci akışın motorun bekçisinden geldiğini söyler: bekçi adresinin adı
// yalnız sahte IP tablosundan gelir.
func (a Akis) Bekci() bool {
	return a.Ad == dns.Bekci && a.Hedef.Port() == BekciPortu
}

// Yakalayici akışları beyinle açar. Alanlar kurulduktan sonra değiştirilmez.
type Yakalayici struct {
	B       *beyin.Beyin
	UDP     func(ctx context.Context, ag, adres string) (net.Conn, error) // karta bağlı soket
	Haric   func(ad string) bool                                          // nil = hariç ad yok
	Goruldu func(ad string)                                               // karttan geçen her ad; nil olabilir
	IPTV    func() bool                                                   // engelli yayınlar açılsın mı; nil = hayır (bkz. yayin.go)
	Kucuk   yollar.Cevirici                                               // alış penceresi küçük soket

	// Acildi sonucu belli olan her bağlantıyı, Aktarildi biten her aktarımı
	// bildirir; sorun bildirirken gerekir. İkisi de nil olabilir, çabuk dönmelidir.
	Acildi    func(Olay)
	Aktarildi func(ad string, kapi uint16, gelen, giden int64, sure time.Duration)

	yayincilar yayincilar
	yayinBekle time.Duration // 0 = yayinBekleme

	acik atomic.Int64
	udp  sync.Map // cevap almış UDP oturumları → ad
}

// Olay karttan geçen bir bağlantının sonucudur.
type Olay struct {
	Ad   string // okunamadıysa boş
	Kapi uint16
	Yol  string // açan yöntemin kimliği; TLS olmayanda "düz" ya da "udp"; açılmadıysa boş
	ECH  bool   // asıl ad şifreliydi
	Hata error
	Sure time.Duration
}

func (y *Yakalayici) bildir(e Olay, basla time.Time) {
	if y.Acildi == nil {
		return
	}
	if e.Sure = time.Since(basla); e.Hata != nil {
		e.Yol = ""
	}
	y.Acildi(e)
}

// duz hedefe yöntemsiz bağlanır.
func (y *Yakalayici) duz(ctx context.Context, a Akis) (net.Conn, error) {
	basla := time.Now()
	uzak, err := y.B.Ham(ctx, a.Ad, a.hedef())
	y.bildir(Olay{Ad: a.Ad, Kapi: a.Hedef.Port(), Yol: "düz", Hata: err}, basla)
	return uzak, err
}

// tasi iki yönü bitene kadar taşır (bkz. aktar.Iki).
func (y *Yakalayici) tasi(ctx context.Context, c, uzak net.Conn, oku io.Reader, ad string, kapi uint16) {
	basla := time.Now()
	gelen, giden := aktar.Iki(ctx, c, uzak, oku)
	if y.Aktarildi != nil {
		y.Aktarildi(ad, kapi, gelen, giden, time.Since(basla))
	}
}

// Acik şu anda taşınan bağlantı sayısıdır.
func (y *Yakalayici) Acik() int { return int(y.acik.Load()) }

// KartAyari sanal kartın çalışması için gerekenlerdir.
type KartAyari struct {
	Cevapla func(ctx context.Context, sorgu []byte) ([]byte, error)
	Tablo   *dns.Tablo
	Yakala  *Yakalayici
	Gunluk  func(string)
}

// KartUcu açık bir sanal karttır.
type KartUcu interface {
	Luid() uint64
	Durak() netip.Addr // karta yazılan rotaların sonraki durağı
	Kapat() error
}

func (y *Yakalayici) haric(ad string) bool { return y.Haric != nil && ad != "" && y.Haric(ad) }

func (y *Yakalayici) goruldu(ad string) {
	if y.Goruldu != nil && ad != "" {
		y.Goruldu(ad)
	}
}

// kayit adın bu ağdaki öğrenilmiş çözümüdür.
func (y *Yakalayici) kayit(ad string) (hafiza.Site, bool) {
	if y.B.D == nil || ad == "" {
		return hafiza.Site{}, false
	}
	return y.B.D.Site(y.ag(), ad)
}

// TCP karttan gelen bağlantıyı sonuna kadar taşır ve kapatır. kabul istemciye
// "bağlandı" der; hedefe ulaşılamadan gereken yerlerde çağrılmaz ki uygulama
// gerçek hatayı görsün.
func (y *Yakalayici) TCP(ctx context.Context, c net.Conn, kabul func() error, a Akis) {
	defer c.Close()
	y.acik.Add(1)
	defer y.acik.Add(-1)
	dur := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer dur()
	if a.Bekci() {
		if kabul() == nil {
			_, _ = io.WriteString(c, BekciCevabi)
		}
		return
	}
	y.goruldu(a.Ad)
	switch kapi := a.Hedef.Port(); {
	case kapi == 443:
		if kabul() == nil {
			y.tls(ctx, c, a)
		}
	case kapi == 80, yayinKapilari[kapi] && y.IPTV != nil && y.IPTV():
		y.http(ctx, c, kabul, a)
	default:
		uzak, err := y.duz(ctx, a)
		if err != nil {
			return
		}
		defer uzak.Close()
		if kabul() != nil {
			return
		}
		y.tasi(ctx, c, uzak, c, a.Ad, a.Hedef.Port())
	}
}

// sina doğrudan açılan adı arka planda sınatır: temiz çıkarsa sonraki bağlantılar
// programa uğramaz. Sınama 443'e adı açık yazan bir TLS bağlantısıdır; bu yüzden
// yalnız adı sağlayıcının zaten gördüğü bağlantılardan (TLS, düz HTTP) çağrılır.
// Adı yalnız SSH, posta ya da UDP için kullanılan site karttan geçmeye devam eder.
func (y *Yakalayici) sina(ad string) {
	if ad != "" && !y.haric(ad) {
		y.B.SinaArkada(ad) // temiz ve engelli adı sınamaz
	}
}

func (y *Yakalayici) tls(ctx context.Context, c net.Conn, a Akis) {
	br := bufio.NewReader(c)
	_ = c.SetReadDeadline(time.Now().Add(ilkSoz))
	_, err := br.Peek(1)
	if zamanAsimi(err) {
		if !y.susanIstemci(ctx, c, br, a) {
			return
		}
	} else if err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Now().Add(ilkKayit))
	kayit, err := yollar.AcilisOku(br)
	_ = c.SetReadDeadline(time.Time{})
	tls := err == nil
	if err != nil && !errors.Is(err, yollar.ErrTLSDegil) {
		return
	}
	ad, gizli := a.Ad, false
	if tls {
		sni, _, _, _ := yollar.SNI(yollar.Birlestir(kayit))
		if ad == "" {
			if ad = sni; ad != "" {
				y.goruldu(ad)
			}
		} else {
			// Açılıştaki ad farklıysa asıl ad şifrelidir (ECH). Ayrı bir sınama onu
			// hatta açık yazardı; engel de ancak ECH'siz programda görülür.
			gizli = sni != "" && !strings.EqualFold(sni, ad)
		}
	}
	if !tls || ad == "" || y.haric(ad) {
		y.ham(ctx, c, br, kayit, a)
		return
	}
	basla := time.Now()
	uzak, karar, err := y.B.BaglaHedef(ctx, ad, a.hedef(), kayit)
	y.bildir(Olay{Ad: ad, Kapi: 443, Yol: karar.Yontem.Kimlik(), ECH: gizli, Hata: err}, basla)
	if err != nil {
		return
	}
	defer uzak.Close()
	switch {
	case gizli:
	case karar.Yeni:
		y.B.OgrenArkada(ad)
	default:
		y.sina(ad)
	}
	y.tasi(ctx, c, uzak, br, ad, 443)
}

// hedef beyne verilecek asıl adrestir; sahte IP'de yalnız kapı verilir.
func (a Akis) hedef() netip.AddrPort {
	if a.Ad != "" {
		return netip.AddrPortFrom(netip.Addr{}, a.Hedef.Port())
	}
	return a.Hedef
}

// ham okunmuş baytları ve gerisini yöntemsiz bir bağlantıdan taşır.
func (y *Yakalayici) ham(ctx context.Context, c net.Conn, br *bufio.Reader, ilk []byte, a Akis) {
	uzak, err := y.duz(ctx, a)
	if err != nil {
		return
	}
	defer uzak.Close()
	if _, err := uzak.Write(ilk); err != nil {
		return
	}
	y.tasi(ctx, c, uzak, br, a.Ad, a.Hedef.Port())
}

// susanIstemci ilkSoz içinde konuşmayan istemci için sunucuya da bağlanır ve
// kimin önce konuşacağını bekler. İstemci TLS ile başlarsa true döner: okunan
// baytlar br'dedir ve bağlantı beyinle açılmalıdır (ham bağlantı engelli
// sitede işe yaramaz). Öbür durumlarda akışı kendisi taşır ve false döner.
func (y *Yakalayici) susanIstemci(ctx context.Context, c net.Conn, br *bufio.Reader, a Akis) bool {
	uzak, err := y.duz(ctx, a)
	if err != nil {
		// Sunucuya ulaşılamıyor olabilir ama istemci TLS konuşacaksa beyin başka yol dener.
		_ = c.SetReadDeadline(time.Now().Add(ilkKayit))
		_, err := br.Peek(1)
		return err == nil
	}
	defer uzak.Close()
	ubr := bufio.NewReader(uzak)
	_ = c.SetReadDeadline(time.Time{})
	var mu sync.Mutex
	konustu := false
	sunucu := make(chan bool, 1)
	go func() {
		_, err := ubr.Peek(1)
		mu.Lock()
		if !konustu {
			_ = c.SetReadDeadline(time.Unix(1, 0)) // istemciyi bekleyen okumayı bırak
		}
		mu.Unlock()
		sunucu <- err == nil
	}()
	ilk, err := br.Peek(1)
	mu.Lock()
	konustu = err == nil
	mu.Unlock()
	if konustu && ilk[0] == 0x16 {
		_ = uzak.Close()
		<-sunucu
		return true
	}
	if !konustu && (!zamanAsimi(err) || !<-sunucu) {
		return false
	}
	_ = c.SetReadDeadline(time.Time{})
	okur := io.Reader(ubr)
	if konustu {
		okur = okuyucu(func(p []byte) (int, error) { // ubr'yi öbür iş bırakınca oku
			if sunucu != nil {
				<-sunucu
				sunucu = nil
			}
			return ubr.Read(p)
		})
	}
	y.tasi(ctx, c, &onekli{Conn: uzak, r: okur}, br, a.Ad, a.Hedef.Port())
	return false
}

type okuyucu func([]byte) (int, error)

func (o okuyucu) Read(p []byte) (int, error) { return o(p) }

// onekli bağlantının okunmasını r'den yapar (önceden okunmuş baytlar için).
type onekli struct {
	net.Conn
	r io.Reader
}

func (o *onekli) Read(p []byte) (int, error) { return o.r.Read(p) }

func (o *onekli) CloseWrite() error {
	if h, ok := o.Conn.(interface{ CloseWrite() error }); ok {
		return h.CloseWrite()
	}
	return o.Conn.Close()
}

func zamanAsimi(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
