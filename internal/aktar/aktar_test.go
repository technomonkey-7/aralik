package aktar

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// cift TCP bağlantısının iki ucunu verir (net.Pipe yarım kapatma bilmez).
func cift(t *testing.T) (a, b net.Conn) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	kabul := make(chan net.Conn, 1)
	go func() { c, _ := l.Accept(); kabul <- c }()
	a, err = net.Dial("tcp4", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	b = <-kabul
	t.Cleanup(func() { a.Close(); b.Close() })
	return a, b
}

func TestIkiYarimKapatma(t *testing.T) {
	istemci, yerel := cift(t)
	uzak, sunucu := cift(t)
	bitti := make(chan struct{})
	// Önceden okunmuş baytlar yerelOku ile öne eklenir.
	go func() {
		defer close(bitti)
		gelen, giden := Iki(context.Background(), yerel, uzak, io.MultiReader(strings.NewReader("ön-"), yerel))
		if gelen != int64(len("geç cevap")) || giden != int64(len("ön-istek")) {
			t.Errorf("gelen %d, giden %d bayt", gelen, giden)
		}
	}()

	io.WriteString(istemci, "istek")
	istemci.(*net.TCPConn).CloseWrite()
	b, err := io.ReadAll(sunucu) // yarım kapatma sunucuya ulaşmazsa burada takılır
	if err != nil || string(b) != "ön-istek" {
		t.Fatalf("sunucu %q, %v", b, err)
	}
	io.WriteString(sunucu, "geç cevap")
	sunucu.Close()
	if b, err = io.ReadAll(istemci); err != nil || string(b) != "geç cevap" {
		t.Fatalf("istemci %q, %v", b, err)
	}
	select {
	case <-bitti:
	case <-time.After(5 * time.Second):
		t.Fatal("iki yön de bitti ama Iki dönmedi")
	}
}

func TestIkiIptal(t *testing.T) {
	_, yerel := cift(t)
	uzak, _ := cift(t)
	ctx, iptal := context.WithCancel(context.Background())
	bitti := make(chan struct{})
	go func() { defer close(bitti); Iki(ctx, yerel, uzak, yerel) }()
	iptal()
	select {
	case <-bitti:
	case <-time.After(2 * time.Second):
		t.Fatal("iptalden sonra kapanmadı")
	}
}

// yarimsiz yarım kapatmayı bilmeyen bir bağlantıyı saran bağlantıdır (ör. beynin döndürdüğü).
type yarimsiz struct{ net.Conn }

func (yarimsiz) CloseWrite() error { return errors.ErrUnsupported }

func TestIkiYarimKapanamayan(t *testing.T) {
	istemci, yerel := cift(t)
	uzak, _ := net.Pipe()
	bitti := make(chan struct{})
	go func() { defer close(bitti); Iki(context.Background(), yerel, yarimsiz{uzak}, yerel) }()
	istemci.Close()
	select {
	case <-bitti:
	case <-time.After(2 * time.Second):
		t.Fatal("istemci gitti ama uzak bağlantı açık kaldı")
	}
}
