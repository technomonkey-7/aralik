package vekil

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"time"
)

var errBaskaBetik = errors.New("başka bir vekil betiği ayarlı")

const pacYolu = "/liste.pac"

// pacAdresi AutoConfigURL değerini üretir. adres loopback bir IP:port olmalıdır.
func pacAdresi(adres string, an time.Time) (string, error) {
	ap, err := netip.ParseAddrPort(adres)
	if err != nil || !ap.Addr().IsLoopback() || ap.Port() == 0 {
		return "", fmt.Errorf("vekil betiği yalnız loopback IP:port için yazılır, verilen: %q", adres)
	}
	return fmt.Sprintf("http://%s%s?v=%d", ap, pacYolu, an.Unix()), nil
}

// bizim değerin bu programın yazdığı biçimde olduğunu söyler: http, loopback
// IP (ad değil) ve kapı, yol /liste.pac. Yazan da silen de yalnız buna bakar;
// böylece yazılabilen her değer kapanışta silinebilir.
func bizim(deger string) bool {
	u, err := url.Parse(deger)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Path != pacYolu || u.RawPath != "" || u.Fragment != "" {
		return false
	}
	ap, err := netip.ParseAddrPort(u.Host)
	return err == nil && ap.Addr().IsLoopback() && ap.Port() != 0
}

// pacDegeri mevcut AutoConfigURL değerine bakarak yeni değeri seçer. Mevcut
// değer boşsa ya da bizimse yenisi döner; başkasının betiğiyse hata.
func pacDegeri(mevcut, adres string, an time.Time) (string, error) {
	if mevcut != "" && !bizim(mevcut) {
		return "", errBaskaBetik
	}
	yeni, err := pacAdresi(adres, an)
	if err != nil {
		return "", err
	}
	if !bizim(yeni) { // olmamalı; olursa kapanışta silinemeyecek bir değer yazılmasın
		return "", fmt.Errorf("vekil betiği adresi tanınmıyor: %q", yeni)
	}
	return yeni, nil
}

// pacKaldirilsin mevcut değerin silinmesi gerekip gerekmediğini söyler:
// yalnız bizimse silinir, başkasınınkine dokunulmaz.
func pacKaldirilsin(mevcut string) (bool, error) {
	if mevcut == "" {
		return false, nil
	}
	if !bizim(mevcut) {
		return false, errBaskaBetik
	}
	return true, nil
}
