// Package motor sanal kartı, DNS kararını, beyni ve rotaları birlikte çalıştırır.
package motor

import "time"

// Hal motorun şu anki durumudur.
type Hal string

const (
	Calisiyor    Hal = "calisiyor"
	Duraklatildi Hal = "duraklatildi"
	VPNBekliyor  Hal = "vpn-bekliyor" // başka bir VPN açık; kapanınca devam eder
	Hata         Hal = "hata"
)

// Durum motorun dışarıya gösterilen özetidir; site adı içermez.
type Durum struct {
	Hal      Hal    `json:"hal"`
	Neden    string `json:"neden,omitempty"` // düz Türkçe
	Kod      string `json:"kod,omitempty"`   // hatanın türü: ag-yok, kart, kart-yenileniyor, vpn-yoklama
	VPN      string `json:"vpn,omitempty"`   // beklenen VPN'in adı
	Site     int    `json:"site"`            // öğrenilmiş engelli site
	Rota     int    `json:"rota"`            // karta yönlenen gerçek IP
	Acik     int    `json:"acik"`            // karttan geçen açık bağlantı
	GizliDNS bool   `json:"gizli_dns"`
	IPTV     bool   `json:"iptv"` // engelli yayınları aç
	// Tanınan IPTV sunucuları ve bunlardan bu ağda engelli olanlar.
	Yayin        int       `json:"yayin"`
	YayinEngelli int       `json:"yayin_engelli"`
	Surum        string    `json:"surum"`
	Basladi      time.Time `json:"basladi"`
}
