package rota

import (
	"net/netip"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Rota eklemek yönetici ister; burada yalnız Windows'a verilecek satır sınanır.
func TestSatir(t *testing.T) {
	w := WindowsTablo(0x1234, netip.MustParseAddr("172.19.0.2")).(windowsTablo)
	s := w.satir(netip.MustParsePrefix("162.159.128.233/32"))
	adres := func(a *windows.RawSockaddrInet) netip.Addr {
		v := (*windows.RawSockaddrInet4)(unsafe.Pointer(a))
		if v.Family != windows.AF_INET {
			t.Fatalf("aile %d", v.Family)
		}
		return netip.AddrFrom4(v.Addr)
	}
	if s.InterfaceLuid != 0x1234 || s.Metric != 0 || s.DestinationPrefix.PrefixLength != 32 ||
		adres(&s.DestinationPrefix.Prefix).String() != "162.159.128.233" || adres(&s.NextHop).String() != "172.19.0.2" {
		t.Fatalf("satır: %+v", s)
	}
	if s.ValidLifetime != 0xffffffff || s.PreferredLifetime != 0xffffffff {
		t.Fatalf("rota kendiliğinden düşer: ömür %d %d", s.ValidLifetime, s.PreferredLifetime)
	}
}
