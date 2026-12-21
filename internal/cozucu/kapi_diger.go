//go:build !windows

package cozucu

// kapiyiKaristir yalnız Windows'ta gerekir; öbür sistemler kapıyı zaten rastgele seçer.
func kapiyiKaristir(uintptr) {}
