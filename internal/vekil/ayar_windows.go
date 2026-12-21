package vekil

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	internetAnahtar = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	pacDeger        = "AutoConfigURL"

	internetOptionSettingsChanged = 39
	internetOptionRefresh         = 37
)

var internetSetOption = windows.NewLazySystemDLL("wininet.dll").NewProc("InternetSetOptionW")

// PacAyarla Windows'un otomatik vekil betiğini http://<adres>/liste.pac?v=<zaman>
// yapar. Başkasının ayarladığı bir betik varsa dokunmaz ve hata verir.
func PacAyarla(adres string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetAnahtar, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("vekil ayarı açılamadı: %w", err)
	}
	defer k.Close()
	mevcut, _, err := k.GetStringValue(pacDeger)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("vekil ayarı okunamadı: %w", err)
	}
	yeni, err := pacDegeri(mevcut, adres, time.Now())
	if err != nil {
		return err
	}
	if err := k.SetStringValue(pacDeger, yeni); err != nil {
		return fmt.Errorf("vekil ayarı yazılamadı: %w", err)
	}
	bildir()
	return nil
}

// PacKaldir bizim yazdığımız otomatik vekil betiği ayarını siler. Ayar yoksa
// bir şey yapmaz; başkasının betiğine dokunmaz ve hata verir.
func PacKaldir() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, internetAnahtar, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("vekil ayarı açılamadı: %w", err)
	}
	defer k.Close()
	mevcut, _, err := k.GetStringValue(pacDeger)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("vekil ayarı okunamadı: %w", err)
	}
	sil, err := pacKaldirilsin(mevcut)
	if err != nil || !sil {
		return err
	}
	if err := k.DeleteValue(pacDeger); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("vekil ayarı silinemedi: %w", err)
	}
	bildir()
	return nil
}

// bildir çalışan programlara vekil ayarının değiştiğini duyurur.
func bildir() {
	for _, o := range []uintptr{internetOptionSettingsChanged, internetOptionRefresh} {
		_, _, _ = internetSetOption.Call(0, o, 0, 0)
	}
}
