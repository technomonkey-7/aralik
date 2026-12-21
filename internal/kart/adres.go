// Package kart sanal ağ kartını sing-box ile açar ve karttan gelen DNS
// sorularını, bağlantıları bizim paketlerimize verir. sing-box'ı içe aktaran
// tek paket budur.
package kart

import (
	"errors"
	"net/netip"
	"slices"
)

// adaylar kartın IPv4 adresi için sırayla denenir.
var adaylar = []netip.Prefix{
	netip.MustParsePrefix("172.19.0.1/30"),
	netip.MustParsePrefix("10.255.255.1/30"),
	netip.MustParsePrefix("192.168.255.253/30"),
}

// kartV6 sıkı yönlendirmede bütün IPv6'nın kesilmemesi için gerekir; kartta
// IPv6 trafiği taşınmaz.
var kartV6 = netip.MustParsePrefix("fdfe:dcba:9876::1/126")

// adresSec bu bilgisayarın ağlarıyla çakışmayan ilk adayı verir.
func adresSec(kullanilan []netip.Prefix) (netip.Prefix, error) {
	for _, a := range adaylar {
		if !slices.ContainsFunc(kullanilan, a.Overlaps) {
			return a, nil
		}
	}
	return netip.Prefix{}, errors.New("sanal karta boş adres bulunamadı")
}
