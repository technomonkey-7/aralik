//go:build !windows

package rota

import (
	"errors"
	"net/netip"
)

var errYalnizWindows = errors.New("rotalar yalnız Windows'ta değiştirilir")

type yokTablo struct{}

func (yokTablo) Ekle(netip.Prefix) error { return errYalnizWindows }
func (yokTablo) Sil(netip.Prefix) error  { return errYalnizWindows }

// WindowsTablo bu işletim sisteminde desteklenmez: her işlem hata verir.
func WindowsTablo(uint64, netip.Addr) Tablo { return yokTablo{} }
