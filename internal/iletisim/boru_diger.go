//go:build !windows

package iletisim

import "context"

// Sun yalnız Windows'ta desteklenir.
func Sun(context.Context, string, func(context.Context, Istek) Cevap) error { return ErrServisYok }

// Sor yalnız Windows'ta desteklenir.
func Sor(context.Context, Istek) (Cevap, error) { return Cevap{}, ErrServisYok }
