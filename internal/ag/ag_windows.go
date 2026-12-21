package ag

import (
	"errors"
	"fmt"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi     = windows.NewLazySystemDLL("iphlpapi.dll")
	getBestRoute = iphlpapi.NewProc("GetBestRoute")
	sendARP      = iphlpapi.NewProc("SendARP")
)

// mibIPForwardRow Windows'taki MIB_IPFORWARDROW yapısıdır (56 bayt).
type mibIPForwardRow struct {
	Dest, Mask, Policy, NextHop, IfIndex, Type, Proto, Age, NextHopAS uint32
	Metric1, Metric2, Metric3, Metric4, Metric5                       uint32
}

// Kimlik varsayılan rotanın ağ geçidinin MAC adresinden ağ kimliği üretir
// (SHA-256'nın ilk 12 onaltılık hanesi). Ağ geçidi yoksa (doğrudan bağlı)
// arayüzün kendi MAC adresi kullanılır.
func Kimlik() (string, error) {
	hedef := uint32(1) | 1<<8 | 1<<16 | 1<<24 // 1.1.1.1 (ağ sırası, bellekte 1,1,1,1)
	var r mibIPForwardRow
	if e, _, _ := getBestRoute.Call(uintptr(hedef), 0, uintptr(unsafe.Pointer(&r))); e != 0 {
		return "", fmt.Errorf("varsayılan rota bulunamadı: %w", windows.Errno(e))
	}
	arayuz, err := net.InterfaceByIndex(int(r.IfIndex))
	if err != nil {
		return "", fmt.Errorf("rota arayüzü bulunamadı: %w", err)
	}
	if r.NextHop == 0 || r.NextHop == hedef || arayuzunAdresi(arayuz, r.NextHop) {
		if len(arayuz.HardwareAddr) == 0 {
			return "", errors.New("arayüzün MAC adresi yok")
		}
		return macKimlik(arayuz.HardwareAddr), nil
	}
	var mac [8]byte
	uz := uint32(len(mac))
	if e, _, _ := sendARP.Call(uintptr(r.NextHop), 0, uintptr(unsafe.Pointer(&mac[0])), uintptr(unsafe.Pointer(&uz))); e != 0 {
		return "", fmt.Errorf("ağ geçidinin MAC adresi alınamadı: %w", windows.Errno(e))
	}
	if uz == 0 || uz > uint32(len(mac)) {
		return "", errors.New("ağ geçidinin MAC adresi geçersiz")
	}
	return macKimlik(mac[:uz]), nil
}

func arayuzunAdresi(a *net.Interface, ip uint32) bool {
	adresler, _ := a.Addrs()
	b := [4]byte{byte(ip), byte(ip >> 8), byte(ip >> 16), byte(ip >> 24)}
	for _, ad := range adresler {
		if n, ok := ad.(*net.IPNet); ok && n.IP.Equal(net.IP(b[:])) {
			return true
		}
	}
	return false
}

// UlasilamazMi hatanın hedef ağa ya da makineye giden yol olmadığı için
// (WSAENETUNREACH, WSAEHOSTUNREACH) hemen düşen bir bağlantıdan geldiğini söyler.
func UlasilamazMi(err error) bool {
	return errors.Is(err, windows.WSAENETUNREACH) || errors.Is(err, windows.WSAEHOSTUNREACH)
}

// WindowsSor adın A kaydını Windows'un DNS istemci servisine sordurur ve
// önbelleği atlatır: soru, sıradan programların sorularının çıktığı süreçten
// çıkar. Cevap gelene kadar bekler (en çok ~12 sn), kesilemez.
func WindowsSor(ad string) error {
	const (
		onbelleksiz = 0x8 // DNS_QUERY_BYPASS_CACHE
		listeyiSil  = 1   // DnsFreeRecordList
	)
	var r *windows.DNSRecord
	err := windows.DnsQuery(ad, windows.DNS_TYPE_A, onbelleksiz, nil, &r, nil)
	if r != nil {
		windows.DnsRecordListFree(r, listeyiSil)
	}
	return err
}
