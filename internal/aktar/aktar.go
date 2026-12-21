// Package aktar iki bağlantı arasında çift yönlü kopyalama yapar.
package aktar

import (
	"context"
	"io"
	"net"
	"time"
)

// sonBekleme karşı taraf bitirdikten sonra istemcinin susmasına tanınan süredir.
const sonBekleme = 5 * time.Second

// Iki yerel ile uzak arasında iki yönü de bitene kadar kopyalar; bir yön
// bitince karşı tarafa yarım kapatma bildirir. yerelOku, yerel'den önceden
// okunmuş baytları da veren okuyucudur. ctx bitince iki bağlantı da kapanır;
// aksi hâlde kapatmak çağırana kalır. gelen uzaktan, giden yerelden taşınan bayttır.
func Iki(ctx context.Context, yerel, uzak net.Conn, yerelOku io.Reader) (gelen, giden int64) {
	dur := context.AfterFunc(ctx, func() {
		_ = yerel.Close()
		_ = uzak.Close()
	})
	defer dur()
	bitti := make(chan struct{})
	go func() {
		defer close(bitti)
		giden, _ = io.Copy(uzak, yerelOku)
		yarimKapat(uzak)
	}()
	gelen, _ = io.Copy(yerel, uzak)
	yarimKapat(yerel)
	_ = yerel.SetReadDeadline(time.Now().Add(sonBekleme))
	<-bitti
	return gelen, giden
}

// yarimKapat yazma yönünü kapatır; bağlantı bunu yapamıyorsa tümden kapatır.
func yarimKapat(c net.Conn) {
	if h, ok := c.(interface{ CloseWrite() error }); ok && h.CloseWrite() == nil {
		return
	}
	_ = c.Close()
}
