//go:build !windows

package ag

import (
	"errors"
	"syscall"
)

// Kimlik bu işletim sisteminde desteklenmez.
func Kimlik() (string, error) {
	return "", errors.New("ağ kimliği yalnız Windows'ta desteklenir")
}

// UlasilamazMi hatanın hedef ağa giden yol olmadığı için düşen bir bağlantıdan
// geldiğini söyler.
func UlasilamazMi(err error) bool {
	return errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH)
}

// WindowsSor bu işletim sisteminde desteklenmez.
func WindowsSor(string) error { return errYalnizWindows }
