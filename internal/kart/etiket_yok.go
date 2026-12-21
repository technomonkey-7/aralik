//go:build !with_gvisor || !with_external_windivert

package kart

// Bu paket yalnız şu etiketlerle derlenir:
//
//	go build -tags with_gvisor,with_external_windivert
//
// with_external_windivert olmadan sing-box WinDivert sürücüsünü programa gömer.
var _ = eksik_etiket_with_gvisor_with_external_windivert
