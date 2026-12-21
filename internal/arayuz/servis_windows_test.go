package arayuz

import (
	"context"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// halDizisi sorulan her durumda sıradakini verir; sonuncusu kalır.
func halDizisi(h ...uint32) func() (uint32, error) {
	return func() (uint32, error) {
		x := h[0]
		if len(h) > 1 {
			h = h[1:]
		}
		return x, nil
	}
}

func TestServisBaslatilir(t *testing.T) {
	for _, d := range []struct {
		ad     string
		haller []uint32
		baslat int
		hata   bool
	}{
		{"duruyor", []uint32{windows.SERVICE_STOPPED, windows.SERVICE_START_PENDING, windows.SERVICE_START_PENDING, windows.SERVICE_RUNNING}, 1, false},
		{"çalışıyor", []uint32{windows.SERVICE_RUNNING}, 0, false},
		{"başlıyor", []uint32{windows.SERVICE_START_PENDING, windows.SERVICE_RUNNING}, 0, false},
		{"durmakta", []uint32{windows.SERVICE_STOP_PENDING, windows.SERVICE_STOPPED, windows.SERVICE_START_PENDING, windows.SERVICE_RUNNING}, 1, false},
		{"başlayınca ölüyor", []uint32{windows.SERVICE_STOPPED, windows.SERVICE_START_PENDING, windows.SERVICE_STOPPED}, 1, true},
		{"başlayamıyor", []uint32{windows.SERVICE_START_PENDING}, 0, true},
	} {
		ctx, iptal := context.WithTimeout(context.Background(), 300*time.Millisecond)
		n := 0
		hal := halDizisi(d.haller...)
		err := servisBaslat(ctx, hal, func() error { n++; return nil }, time.Millisecond)
		iptal()
		if n != d.baslat || (err != nil) != d.hata {
			t.Errorf("%s: %d kez başlatıldı, %v", d.ad, n, err)
		}
	}
}
