//go:build !hataayikla

package main

import (
	"slices"
	"strings"
	"testing"
)

// Panelin tarayıcısı kendi başına Microsoft'a bağlanıyordu (bileşen ve ayar
// indirme). Panel bütünüyle programın içinden gelir; dışarı çıkmamalı.
func TestTarayiciDisariCikmaz(t *testing.T) {
	a := tarayiciArgs()
	for _, ister := range []string{"--disable-component-update", "--disable-background-networking", "--no-proxy-server", `--host-resolver-rules="MAP * ~NOTFOUND"`} {
		if !slices.Contains(a, ister) {
			t.Errorf("%s yok: %q", ister, a)
		}
	}
	for _, x := range a {
		if strings.Contains(x, "remote-debugging") {
			t.Errorf("üretimde hata ayıklama kapısı açık: %s", x)
		}
	}
}
