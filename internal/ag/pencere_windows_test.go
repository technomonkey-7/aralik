package ag

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestKucukPencere(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	once := false
	d := net.Dialer{Control: KucukPencere(func(string, string, syscall.RawConn) error { once = true; return nil }, 1024)}
	c, err := d.DialContext(context.Background(), "tcp4", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	h, err := c.(*net.TCPConn).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if e := h.Control(func(fd uintptr) {
		n, err = windows.GetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, windows.SO_RCVBUF)
	}); e != nil || err != nil {
		t.Fatal(e, err)
	}
	if n != 1024 || !once {
		t.Fatalf("pencere %d, önceki seçenek uygulandı: %v", n, once)
	}
	// Soket karta bağlanamadıysa açılmamalı: trafik başka yoldan çıkardı.
	d.Control = KucukPencere(func(string, string, syscall.RawConn) error { return errors.New("kart yok") }, 1024)
	if c, err := d.DialContext(context.Background(), "tcp4", l.Addr().String()); err == nil {
		c.Close()
		t.Fatal("karta bağlanamayan soket açıldı")
	}
}
