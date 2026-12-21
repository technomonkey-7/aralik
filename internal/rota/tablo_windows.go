package rota

import (
	"fmt"
	"net/netip"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// x/sys rota tablosunu okur ama değiştiren çağrıları içermez.
var (
	iphlpapi                 = windows.NewLazySystemDLL("iphlpapi.dll")
	initializeIPForwardEntry = iphlpapi.NewProc("InitializeIpForwardEntry")
	createIPForwardEntry2    = iphlpapi.NewProc("CreateIpForwardEntry2")
	deleteIPForwardEntry2    = iphlpapi.NewProc("DeleteIpForwardEntry2")
)

type windowsTablo struct {
	luid  uint64
	durak netip.Addr
}

// WindowsTablo rotaları luid kartına, durak (kartın ağındaki IPv4 adresi)
// üzerinden yazar; yönetici yetkisi ister. Rotalar kalıcı değildir: kart
// kapanınca ya da bilgisayar yeniden başlayınca gider.
func WindowsTablo(luid uint64, durak netip.Addr) Tablo { return windowsTablo{luid, durak} }

// Ekle aynı rota zaten varsa hata vermez.
func (w windowsTablo) Ekle(p netip.Prefix) error {
	return w.yaz("eklenemedi", createIPForwardEntry2, p, windows.ERROR_OBJECT_ALREADY_EXISTS)
}

// Sil rota ya da kartı zaten gitmişse hata vermez.
func (w windowsTablo) Sil(p netip.Prefix) error {
	return w.yaz("silinemedi", deleteIPForwardEntry2, p, windows.ERROR_NOT_FOUND, windows.ERROR_FILE_NOT_FOUND)
}

func (w windowsTablo) yaz(ne string, islev *windows.LazyProc, p netip.Prefix, sayilmaz ...windows.Errno) error {
	r := w.satir(p)
	e, _, _ := islev.Call(uintptr(unsafe.Pointer(&r)))
	if hata := windows.Errno(e); hata != 0 && !slices.Contains(sayilmaz, hata) {
		return fmt.Errorf("rota %s: %w", ne, hata)
	}
	return nil
}

func (w windowsTablo) satir(p netip.Prefix) (r windows.MibIpForwardRow2) {
	initializeIPForwardEntry.Call(uintptr(unsafe.Pointer(&r)))
	r.InterfaceLuid = w.luid
	r.DestinationPrefix = windows.IpAddressPrefix{Prefix: soketAdresi(p.Addr()), PrefixLength: uint8(p.Bits())}
	r.NextHop = soketAdresi(w.durak)
	r.Metric = 0
	return r
}

func soketAdresi(ip netip.Addr) (r windows.RawSockaddrInet) {
	*(*windows.RawSockaddrInet4)(unsafe.Pointer(&r)) = windows.RawSockaddrInet4{Family: windows.AF_INET, Addr: ip.As4()}
	return r
}
