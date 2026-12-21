package arayuz

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// cikisSuresi motorun durmasının en çok beklendiği süredir.
const cikisSuresi = 10 * time.Second

// Servis motor servisinin Windows'taki denetimidir. Kurulum, kurulumu yapan
// kullanıcıya yalnız başlat, durdur ve durum sorma hakkı verir.
type Servis interface {
	Durdur(ctx context.Context) error
	Baslat(ctx context.Context) error
	Calisiyor() (bool, error)
}

// Cikis "Çık"tır: motoru durdurur, durmasını bekler, sonra Kapat'ı çağırır.
// Motor durmazsa ya da durdurulamazsa Kapat yine çağrılır, hatayla: arayüz
// kullanıcıya söyleyip kapanır. İkinci çağrı ilkini bekler.
type Cikis struct {
	Servis Servis
	Kapat  func(err error)
	Sure   time.Duration // 0: 10 sn

	bir sync.Once
	err error
}

func (c *Cikis) Cik(ctx context.Context) error {
	c.bir.Do(func() {
		c.err = c.durdur(ctx)
		c.Kapat(c.err)
	})
	return c.err
}

func (c *Cikis) durdur(ctx context.Context) error {
	sure := c.Sure
	if sure <= 0 {
		sure = cikisSuresi
	}
	ctx, iptal := context.WithTimeout(ctx, sure)
	defer iptal()
	if err := c.Servis.Durdur(ctx); err != nil {
		return fmt.Errorf("motor durdurulamadı: %w", err)
	}
	for {
		calisiyor, err := c.Servis.Calisiyor()
		if err == nil && !calisiyor {
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("motor 10 saniyede durmadı")
		case <-time.After(100 * time.Millisecond):
		}
	}
}
