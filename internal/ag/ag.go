// Package ag bulunulan ağı tanır: ağın kısa kimliği, internete çıkan fiziksel
// kart, o karta bağlı soketler ve başka VPN'ler.
package ag

import (
	"crypto/sha256"
	"encoding/hex"
)

// macKimlik bir MAC adresinin SHA-256'sının ilk 12 onaltılık hanesidir.
func macKimlik(mac []byte) string {
	h := sha256.Sum256(mac)
	return hex.EncodeToString(h[:])[:12]
}
