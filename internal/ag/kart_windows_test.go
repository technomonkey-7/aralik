package ag

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestFizikselGercek(t *testing.T) {
	if testing.Short() {
		t.Skip("ağ gerektirir")
	}
	a, err := Fiziksel(0)
	if err != nil {
		t.Fatal(err)
	}
	g, err := net.InterfaceByIndex(int(a.Index))
	if err != nil || g.Name != a.Ad {
		t.Fatalf("kart %d %q, Windows'ta %+v (%v)", a.Index, a.Ad, g, err)
	}
	if len(a.DNS) == 0 || a.Luid == 0 {
		t.Fatalf("eksik: %+v", a)
	}
	for _, p := range a.AltAglar {
		if p.Contains(a.GecitV4) {
			return
		}
	}
	t.Fatalf("ağ geçidi %v alt ağlarda yok: %v", a.GecitV4, a.AltAglar)
}

func TestOlmayanKart(t *testing.T) {
	if _, err := kartOku(0xffff_ffff_ffff_0000); !errors.Is(err, errKartGitti) {
		t.Fatalf("hata = %v, %v beklenirdi", err, errKartGitti)
	}
	if v, err := BaskaVPN(0); err != nil {
		t.Fatalf("VPN %+v, hata %v", v, err)
	}
}

func TestBagliSoket(t *testing.T) {
	kartlar, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var geri uint32
	for _, k := range kartlar {
		if k.Flags&net.FlagLoopback != 0 {
			geri = uint32(k.Index)
		}
	}
	bagla := Bagli(func() (Arayuz, error) { return Arayuz{Index: geri}, nil })
	for _, d := range []struct {
		ag, yerel, hedef string
		duzey            int
		deger            uint32
	}{
		{"udp4", "127.0.0.1:0", "192.0.2.1:53", windows.IPPROTO_IP, geri},
		{"udp6", "[::1]:0", "[2001:db8::1]:53", windows.IPPROTO_IPV6, geri},
		{"udp4", "127.0.0.1:0", "127.0.0.1:53", windows.IPPROTO_IP, 0}, // karta bağlı soket geri döngüye ulaşamaz
	} {
		s, err := net.ListenPacket(d.ag, d.yerel)
		if err != nil {
			t.Logf("%s yok: %v", d.ag, err)
			continue
		}
		ham, err := s.(*net.UDPConn).SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		if err := bagla(d.ag, d.hedef, ham); err != nil {
			t.Fatalf("%s %s: %v", d.ag, d.hedef, err)
		}
		var v int
		ham.Control(func(fd uintptr) { v, err = windows.GetsockoptInt(windows.Handle(fd), d.duzey, tekYonKart) })
		if err != nil || uint32(v) != d.deger { // Windows indeksi bilgisayar sırasıyla geri verir
			t.Fatalf("%s %s: indeks %d (%v), %d beklenirdi", d.ag, d.hedef, v, err, d.deger)
		}
		s.Close()
	}
}

// Windows'un kendi ilk bildirimi gerçek geri çağrıyı dolaşıp kanala düşer.
func TestBildirimGelir(t *testing.T) {
	olay := make(chan struct{}, 1)
	birak, err := abone(olay)
	if err != nil {
		t.Fatal(err)
	}
	defer birak()
	rotaGeri, kartGeri := geriCagrilar()
	for ad, kaydol := range map[string]func(*windows.Handle) error{
		"rota": func(k *windows.Handle) error {
			return windows.NotifyRouteChange2(windows.AF_INET, rotaGeri, nil, true, k)
		},
		"kart": func(k *windows.Handle) error {
			return windows.NotifyIpInterfaceChange(windows.AF_INET, kartGeri, nil, true, k)
		},
	} {
		var kulp windows.Handle
		if err := kaydol(&kulp); err != nil {
			t.Fatal(ad, err)
		}
		select {
		case <-olay:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s bildirimi gelmedi", ad)
		}
		if err := windows.CancelMibChangeNotify2(kulp); err != nil {
			t.Fatal(ad, err)
		}
	}
}

// Kendi /32 rotalarımız ağ değişikliği sayılırsa yenileme kendini tetikler.
func TestTekAdresRotasiBildirilmez(t *testing.T) {
	olay := make(chan struct{}, 1)
	birak, err := abone(olay)
	if err != nil {
		t.Fatal(err)
	}
	defer birak()
	for bit, bekle := range map[uint8]int{0: 1, 1: 1, 24: 1, 32: 0} {
		rotaDegisti(0, &windows.MibIpForwardRow2{DestinationPrefix: windows.IpAddressPrefix{PrefixLength: bit}}, windows.MibAddInstance)
		if len(olay) != bekle {
			t.Errorf("/%d: %d bildirim, %d beklenirdi", bit, len(olay), bekle)
		}
		select {
		case <-olay:
		default:
		}
	}
}

func TestIzleBirakir(t *testing.T) {
	ctx, iptal := context.WithCancel(context.Background())
	if err := Izle(ctx, func() {}); err != nil {
		t.Fatal(err)
	}
	iptal()
	for son := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		izleyen.Lock()
		n := len(izleyen.kanallar)
		izleyen.Unlock()
		if n == 0 {
			return
		}
		if time.Now().After(son) {
			t.Fatalf("iptalden sonra %d abone kaldı", n)
		}
	}
}

func TestSoketAdresi(t *testing.T) {
	for _, d := range []struct{ metin, bekle string }{
		{"192.168.50.1", "192.168.50.1"},
		{"2001:db8::1", "2001:db8::1"},
		{"fe80::1", "fe80::1%7"}, // bölgesi olmayan yerel adrese bağlanılamaz
	} {
		var ham syscall.RawSockaddrAny
		boy := unsafe.Sizeof(windows.RawSockaddrInet4{})
		if a := netip.MustParseAddr(d.metin); a.Is4() {
			*(*windows.RawSockaddrInet4)(unsafe.Pointer(&ham)) = windows.RawSockaddrInet4{Family: windows.AF_INET, Addr: a.As4()}
		} else {
			boy = unsafe.Sizeof(windows.RawSockaddrInet6{})
			*(*windows.RawSockaddrInet6)(unsafe.Pointer(&ham)) = windows.RawSockaddrInet6{Family: windows.AF_INET6, Addr: a.As16(), Scope_id: 7}
		}
		if g := soketAdresi(&windows.SocketAddress{Sockaddr: &ham, SockaddrLength: int32(boy)}); g.String() != d.bekle {
			t.Errorf("%s: %v, %s beklenirdi", d.metin, g, d.bekle)
		}
	}
}

func TestUlasilamazMi(t *testing.T) {
	// Windows kartı duraklatınca bağlanmak "ulaşılamaz ağ" ile hemen düşer;
	// takılan motorda ise soru gider, cevap gelmez (zaman aşımı).
	for _, d := range []struct {
		err  error
		evet bool
	}{
		{&net.OpError{Op: "dial", Net: "udp", Err: os.NewSyscallError("connect", windows.WSAENETUNREACH)}, true},
		{fmt.Errorf("DNS: %w", &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", windows.WSAEHOSTUNREACH)}), true},
		{&net.OpError{Op: "read", Err: os.ErrDeadlineExceeded}, false},
		{errors.New("beklenmeyen cevap"), false},
		{nil, false},
	} {
		if UlasilamazMi(d.err) != d.evet {
			t.Errorf("%v: ulaşılamaz = %v", d.err, !d.evet)
		}
	}
}

func TestWindowsSor(t *testing.T) {
	// Windows bu adı hosts dosyasından ya da kendisi cevaplar, ağa sormaz.
	if err := WindowsSor("localhost"); err != nil {
		t.Errorf("localhost: %v", err)
	}
	if err := WindowsSor("gecersiz ad..test"); err == nil {
		t.Error("geçersiz ada cevap geldi")
	}
}
