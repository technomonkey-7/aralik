package ag

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

// Arayuz internete çıkan fiziksel karttır.
type Arayuz struct {
	Index    uint32
	Luid     uint64
	Ad       string
	DNS      []netip.Addr // ağın kendi DNS sunucuları
	SonEk    string       // ağın verdiği DNS son eki; boş olabilir
	GecitV4  netip.Addr   // ağ geçidi yoksa geçersiz
	AltAglar []netip.Prefix
	Iletir   bool // forwarding ya da weak host send açık: Windows karta bağlamayı yok sayar
}

// VPN internet trafiğini üstüne almış başka bir sanal karttır.
type VPN struct {
	Var bool
	Ad  string
}

// kart bir arayüzün seçimde kullanılan yanıdır. İletme ve ölçü IPv4'ünküdür:
// gerçek IP rotaları yalnız IPv4'tür, IPv6'da weak host send'i Teredo da açar.
// bluetooth telefondan Bluetooth ile alınan internettir; Windows bu kartı donanım saymaz.
const bluetooth = 10 // NdisPhysicalMediumBluetooth

type kart struct {
	indeks  uint32
	ad      string
	tanim   string
	olcu    uint32
	donanim bool
	ortam   uint32 // NDIS_PHYSICAL_MEDIUM
	bagli   bool
	iletir  bool
}

func (k kart) fiziksel() bool {
	return k.donanim || k.ortam == bluetooth || strings.HasPrefix(k.tanim, "Hyper-V Virtual Ethernet Adapter")
}

type rota struct {
	hedef netip.Prefix
	durak netip.Addr
	luid  uint64
	olcu  uint32
}

// tablo IPv4 rotalarını ve kartlarını (anahtar: LUID) tutar.
type tablo struct {
	rotalar []rota
	kartlar map[uint64]kart
}

// errKartGitti rotası okunduktan sonra kaldırılmış kartı bildirir.
var errKartGitti = errors.New("kart artık yok")

// tabloKur rotaları, oku'nun verdiği kartlarla birleştirir. Bu arada kaldırılan
// kart atlanır; başka bir okuma hatası tabloyu geçersiz kılar, çünkü atlanan
// kart VPN olabilir.
func tabloKur(rotalar []rota, oku func(luid uint64) (kart, error)) (tablo, error) {
	t := tablo{rotalar: rotalar, kartlar: map[uint64]kart{}}
	gitti := map[uint64]bool{}
	for _, r := range rotalar {
		if _, ok := t.kartlar[r.luid]; ok || gitti[r.luid] {
			continue
		}
		k, err := oku(r.luid)
		switch {
		case errors.Is(err, errKartGitti):
			gitti[r.luid] = true
		case err != nil:
			return tablo{}, fmt.Errorf("ağ kartı okunamadı: %w", err)
		default:
			t.kartlar[r.luid] = k
		}
	}
	return t, nil
}

// enIyi uygun rotalardan Windows'un seçeceğini verir: en uzun önek, sonra rota
// ile kartın toplam ölçüsü. Windows bağlı olmayan kartların rotalarını da
// tabloda tutar; onlar sayılmaz.
func (t tablo) enIyi(uygun func(rota, kart) bool) (en rota, bulundu bool) {
	var enOlcu uint64
	for _, r := range t.rotalar {
		k, ok := t.kartlar[r.luid]
		if !ok || !k.bagli || !uygun(r, k) {
			continue
		}
		olcu := uint64(r.olcu) + uint64(k.olcu)
		if !bulundu || r.hedef.Bits() > en.hedef.Bits() || r.hedef.Bits() == en.hedef.Bits() && olcu < enOlcu {
			en, enOlcu, bulundu = r, olcu, true
		}
	}
	return en, bulundu
}

func (t tablo) fiziksel(bizim uint64) (rota, bool) {
	return t.enIyi(func(r rota, k kart) bool {
		return r.hedef.Bits() == 0 && r.luid != bizim && k.fiziksel()
	})
}

// vpnHedefleri birbirinden uzak üç genel adrestir; bir VPN internetin tamamını
// alıyorsa en az ikisi ona gider, yalnız şirket ağını alıyorsa hiçbiri gitmez.
var vpnHedefleri = [...]netip.Addr{
	netip.AddrFrom4([4]byte{8, 8, 8, 8}),
	netip.AddrFrom4([4]byte{93, 184, 215, 14}),
	netip.AddrFrom4([4]byte{151, 101, 1, 1}),
}

// vpn bizim rotalarımızı hiç hesaba katmaz: öğrenilmiş bir sitenin rotası
// denetim adresini örtüp VPN'i gizleyebilirdi.
func (t tablo) vpn(bizim uint64) VPN {
	sayi := map[uint64]int{}
	for _, h := range vpnHedefleri {
		r, ok := t.enIyi(func(r rota, _ kart) bool { return r.luid != bizim && r.hedef.Contains(h) })
		if !ok || t.kartlar[r.luid].fiziksel() {
			continue
		}
		if sayi[r.luid]++; sayi[r.luid] == 2 {
			return VPN{Var: true, Ad: t.kartlar[r.luid].ad}
		}
	}
	return VPN{}
}

// Fiziksel internete çıkan kartı verir: en düşük ölçülü IPv4 varsayılan rotanın
// kartı. bizim (LUID; kart yoksa 0) ve VPN kartları sayılmaz. Her çağrı Windows'un
// tablolarını okur; sonucu Izle haber verene dek saklamak çağırana düşer.
func Fiziksel(bizim uint64) (Arayuz, error) {
	t, err := tabloOku()
	if err != nil {
		return Arayuz{}, err
	}
	r, ok := t.fiziksel(bizim)
	if !ok {
		return Arayuz{}, errors.New("internete çıkan fiziksel kart bulunamadı")
	}
	k := t.kartlar[r.luid]
	a := Arayuz{Index: k.indeks, Luid: r.luid, Ad: k.ad, Iletir: k.iletir}
	if !r.durak.IsUnspecified() {
		a.GecitV4 = r.durak
	}
	if err := ayrintiOku(&a); err != nil {
		return Arayuz{}, err
	}
	return a, nil
}

// BaskaVPN internet trafiğini bizim dışımızda bir sanal kartın alıp almadığını
// söyler. Hata "VPN yok" demek değildir: çağıran önceki kararını korur.
func BaskaVPN(bizim uint64) (VPN, error) {
	t, err := tabloOku()
	if err != nil {
		return VPN{}, err
	}
	return t.vpn(bizim), nil
}

// tekYonKart IP_UNICAST_IF ve IPV6_UNICAST_IF'in ortak numarasıdır.
const tekYonKart = 31

// kartSecenegi soketi karta bağlayan seçeneğin düzeyini ve değerini verir.
// Windows indeksi IPv4'te ağ, IPv6'da bilgisayar bayt sırasıyla ister.
func kartSecenegi(ag string, indeks uint32) (duzey, deger int) {
	if strings.HasSuffix(ag, "6") {
		return syscall.IPPROTO_IPV6, int(indeks)
	}
	return syscall.IPPROTO_IP, int(binary.NativeEndian.Uint32(binary.BigEndian.AppendUint32(nil, indeks)))
}

// Bagli, açtığı her soketi bul'un verdiği karta bağlayan bir net.Dialer.Control
// üretir; kart bulunamazsa soket açılmaz. Geri döngü adresleri (127.0.0.1'deki
// yerel DNS gibi) bağlanmaz: Windows karta bağlı soketi oraya ulaştırmaz ve o
// trafik zaten bilgisayardan çıkmaz.
func Bagli(bul func() (Arayuz, error)) func(ag, adres string, c syscall.RawConn) error {
	return func(ag, adres string, c syscall.RawConn) error {
		if h, err := netip.ParseAddrPort(adres); err == nil && h.Addr().Unmap().IsLoopback() {
			return nil
		}
		a, err := bul()
		if err != nil {
			return fmt.Errorf("soket fiziksel karta bağlanamadı: %w", err)
		}
		if a.Index == 0 {
			return errors.New("soket fiziksel karta bağlanamadı: kart indeksi yok")
		}
		duzey, deger := kartSecenegi(ag, a.Index)
		var serr error
		err = c.Control(func(fd uintptr) { serr = secenekYaz(fd, duzey, tekYonKart, deger) })
		return errors.Join(err, serr)
	}
}

// KucukPencere once'nin yaptığına ek olarak soketin alış penceresini bayt'a
// indirir: karşı taraf cevabını en çok bu boyda parçalarla yollar. Pencere
// bağlanmadan önce verilmelidir; bağlantı kurulunca Windows onu büyütmez.
func KucukPencere(once func(ag, adres string, c syscall.RawConn) error, bayt int) func(ag, adres string, c syscall.RawConn) error {
	return func(ag, adres string, c syscall.RawConn) error {
		if err := once(ag, adres, c); err != nil {
			return err
		}
		var serr error
		err := c.Control(func(fd uintptr) { serr = secenekYaz(fd, syscall.SOL_SOCKET, syscall.SO_RCVBUF, bayt) })
		return errors.Join(err, serr)
	}
}

// toplamaSuresi bir ağ değişikliğinin art arda gelen bildirimlerinin tek
// çağrıda toplandığı süredir.
const toplamaSuresi = 500 * time.Millisecond

// Izle rota ya da arayüz değişince degisti'yi çağırır. Beklemez: bildirime
// kaydolunca döner ve ctx bitene dek arka planda sürer. degisti'nin çağrıları
// üst üste binmez. Tek adreslik (/32) rotalar bildirilmez: onları Aralık'ın
// kendisi ekleyip siler, fiziksel kartı ve VPN kararını değiştirmezler.
func Izle(ctx context.Context, degisti func()) error {
	olay := make(chan struct{}, 1)
	birak, err := abone(olay)
	if err != nil {
		return err
	}
	go func() {
		defer birak()
		topla(ctx, olay, degisti)
	}()
	return nil
}

func topla(ctx context.Context, olay <-chan struct{}, degisti func()) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-olay:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(toplamaSuresi):
		}
		select { // beklerken gelen bildirim bu çağrıya girer
		case <-olay:
		default:
		}
		degisti()
	}
}
