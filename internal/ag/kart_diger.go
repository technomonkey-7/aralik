//go:build !windows

package ag

import "errors"

var errYalnizWindows = errors.New("ağ kartı işlemleri yalnız Windows'ta desteklenir")

func tabloOku() (tablo, error) { return tablo{}, errYalnizWindows }

func ayrintiOku(*Arayuz) error { return errYalnizWindows }

func secenekYaz(uintptr, int, int, int) error { return errYalnizWindows }

func abone(chan<- struct{}) (func(), error) { return nil, errYalnizWindows }

// KartBagli bu işletim sisteminde desteklenmez.
func KartBagli(uint64) (bool, error) { return false, errYalnizWindows }

// KartOzeti bu işletim sisteminde desteklenmez.
func KartOzeti(uint64) string { return errYalnizWindows.Error() }

// KartBilgisi bu işletim sisteminde desteklenmez.
func KartBilgisi(uint64) string { return errYalnizWindows.Error() }
