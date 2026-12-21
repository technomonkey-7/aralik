package arayuz

import (
	"context"
	"errors"
	"time"

	"golang.org/x/sys/windows"
)

// servisAdi motor servisinin adıdır (internal/servis.Ad ile aynı).
const servisAdi = "Aralik"

// WindowsServis motor servisini Windows'un servis yöneticisiyle denetler.
// Yalnız gereken haklar istenir (mgr.Connect bütün hakları ister, kullanılmaz).
type WindowsServis struct{}

func servisAc(hak uint32) (windows.Handle, func(), error) {
	ad, _ := windows.UTF16PtrFromString(servisAdi)
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return 0, nil, err
	}
	s, err := windows.OpenService(m, ad, hak)
	if err != nil {
		windows.CloseServiceHandle(m)
		return 0, nil, err
	}
	return s, func() { windows.CloseServiceHandle(s); windows.CloseServiceHandle(m) }, nil
}

func (WindowsServis) Durdur(context.Context) error {
	s, kapat, err := servisAc(windows.SERVICE_STOP)
	if err != nil {
		return err
	}
	defer kapat()
	var d windows.SERVICE_STATUS
	err = windows.ControlService(s, windows.SERVICE_CONTROL_STOP, &d)
	if errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return nil
	}
	return err
}

// Baslat servisi başlatır ve çalışır olmasını en çok 10 sn bekler.
func (w WindowsServis) Baslat(ctx context.Context) error {
	ctx, iptal := context.WithTimeout(ctx, cikisSuresi)
	defer iptal()
	return servisBaslat(ctx, servisHali, func() error {
		s, kapat, err := servisAc(windows.SERVICE_START)
		if err != nil {
			return err
		}
		defer kapat()
		err = windows.StartService(s, 0, nil)
		if errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
			return nil
		}
		return err
	}, 100*time.Millisecond)
}

// servisBaslat duran servisi bir kez başlatır ve "çalışıyor" demesini bekler;
// durmakta olanın önce durmasını bekler.
func servisBaslat(ctx context.Context, hal func() (uint32, error), baslat func() error, ara time.Duration) error {
	basladi := false
	for {
		h, err := hal()
		switch {
		case err != nil:
		case h == windows.SERVICE_RUNNING:
			return nil
		case h == windows.SERVICE_STOPPED && basladi:
			return errors.New("motor başlarken durdu")
		case h == windows.SERVICE_STOPPED:
			if err := baslat(); err != nil {
				return err
			}
			basladi = true
		}
		select {
		case <-ctx.Done():
			return errors.New("motor 10 saniyede başlamadı")
		case <-time.After(ara):
		}
	}
}

func servisHali() (uint32, error) {
	s, kapat, err := servisAc(windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return 0, err
	}
	defer kapat()
	var d windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(s, &d); err != nil {
		return 0, err
	}
	return d.CurrentState, nil
}

// Calisiyor servisin durmuş olmadığını söyler (durmakta olan servis çalışıyor
// sayılır: süreç henüz bitmemiştir).
func (WindowsServis) Calisiyor() (bool, error) {
	h, err := servisHali()
	return err == nil && h != windows.SERVICE_STOPPED, err
}
