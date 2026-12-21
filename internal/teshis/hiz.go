package teshis

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"time"

	"aralik/internal/yontem"
)

// hizEnCok bir hız ölçümünde indirilecek en çok bayttır.
const hizEnCok = 512 << 10

// hizEnAz bundan kısa sayfadan hız çıkarılmaz: süreyi sunucunun cevap
// gecikmesi belirler.
const hizEnAz = 64 << 10

// ErrOlculemedi sayfanın hız ölçmeye yetmediğini bildirir.
var ErrOlculemedi = errors.New("hız ölçülemedi: sayfa çok kısa")

// Hiz ip:443'ten y yöntemiyle tek bir "GET /" indirir ve ilk gövde baytından
// sonraki süreyi ölçer (en çok 512 KB ya da HizSuresi). Yalnız kullanıcı
// teşhis isteyince çağrılır; sayfanın içeriği atılır.
func (t *Teshisci) Hiz(ctx context.Context, ad string, ip netip.Addr, y yontem.Yontem) (bayt int64, sure time.Duration, err error) {
	cevir := t.Cevir
	if y.Tasima == "tunel" {
		cevir = t.Tunel
	}
	if cevir == nil {
		return 0, 0, errors.New("bağlantı kurucu tanımlı değil")
	}
	enUzun := t.HizSuresi
	if enUzun <= 0 {
		enUzun = 5 * time.Second
	}
	ctx, iptal := context.WithTimeout(ctx, 3*t.sure()+enUzun)
	defer iptal()
	c, err := cevir(ctx, "tcp", netip.AddrPortFrom(ip.Unmap(), 443).String())
	if err != nil {
		return 0, 0, fmt.Errorf("bağlanılamadı: %w", err)
	}
	defer c.Close()
	dur := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer dur()
	tc := tls.Client(&ilkYazan{Conn: c, y: y}, &tls.Config{ServerName: ad, RootCAs: t.Kok, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}})
	istek, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+ad+"/", nil)
	if err != nil {
		return 0, 0, err
	}
	istek.Header.Set("User-Agent", "Mozilla/5.0")
	istek.Header.Set("Accept-Encoding", "identity")
	istek.Close = true
	if err := istek.Write(tc); err != nil {
		return 0, 0, fmt.Errorf("istek yollanamadı: %w", err)
	}
	r, err := http.ReadResponse(bufio.NewReader(tc), istek)
	if err != nil {
		return 0, 0, fmt.Errorf("cevap gelmedi: %w", err)
	}
	defer r.Body.Close()
	ilk := make([]byte, 1)
	if _, err := io.ReadFull(r.Body, ilk); err != nil {
		return 0, 0, ErrOlculemedi
	}
	bas := time.Now()
	_ = c.SetReadDeadline(bas.Add(enUzun))
	n, err := io.Copy(io.Discard, io.LimitReader(r.Body, hizEnCok))
	sure = max(time.Since(bas), time.Microsecond)
	if ctx.Err() != nil {
		return n, sure, ctx.Err()
	}
	if n < hizEnAz && sure < enUzun {
		if err != nil {
			return n, sure, fmt.Errorf("indirme yarıda kesildi: %w", err)
		}
		return n, sure, ErrOlculemedi
	}
	return n, sure, nil
}
