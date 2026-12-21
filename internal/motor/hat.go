package motor

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"

	"aralik/internal/cozucu"
	"aralik/internal/yollar"
)

var errHatKapali = errors.New("başka bir VPN açık; motor dışarı bağlantı açmıyor")

// hat motorun dışarı açtığı bütün bağlantıların geçtiği kapıdır. Soketler
// fiziksel karta bağlı olduğu için VPN açıkken kapatılır: arka plandaki
// sınamalar ve önceden açılmış bağlantılar VPN'in dışından çıkmasın.
type hat struct {
	mu    sync.Mutex
	ctx   context.Context // nil = kapalı
	iptal context.CancelFunc
}

func (h *hat) ac() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx == nil {
		h.ctx, h.iptal = context.WithCancel(context.Background())
	}
}

func (h *hat) kapat() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx != nil {
		h.iptal()
		h.ctx = nil
	}
}

// bagla ctx'i hattın ömrüne de bağlar.
func (h *hat) bagla(ctx context.Context) (context.Context, context.Context, context.CancelFunc, error) {
	h.mu.Lock()
	hctx := h.ctx
	h.mu.Unlock()
	if hctx == nil {
		return nil, nil, nil, errHatKapali
	}
	c, iptal := context.WithCancel(ctx)
	dur := context.AfterFunc(hctx, iptal)
	return c, hctx, func() { dur(); iptal() }, nil
}

// cevir f'nin açtığı bağlantıları hat kapanınca kapatır.
func (h *hat) cevir(f yollar.Cevirici) yollar.Cevirici {
	return func(ctx context.Context, ag, adres string) (net.Conn, error) {
		c, hctx, birak, err := h.bagla(ctx)
		if err != nil {
			return nil, err
		}
		defer birak()
		b, err := f(c, ag, adres)
		if err != nil {
			return nil, err
		}
		dur := context.AfterFunc(hctx, func() { _ = b.Close() })
		if t, ok := b.(*net.TCPConn); ok {
			return &hatTCP{t, dur}, nil
		}
		return &hatBaglanti{b, dur}, nil
	}
}

type hatTCP struct {
	*net.TCPConn
	dur func() bool
}

func (c *hatTCP) Close() error { c.dur(); return c.TCPConn.Close() }

type hatBaglanti struct {
	net.Conn
	dur func() bool
}

func (c *hatBaglanti) Close() error { c.dur(); return c.Conn.Close() }

// hatCozucu hat kapalıyken sormaz (açık tutulan şifreli DNS bağlantısından da).
type hatCozucu struct {
	cozucu.Cozucu
	h *hat
}

func (c hatCozucu) Coz(ctx context.Context, ad string) ([]netip.Addr, error) {
	x, _, birak, err := c.h.bagla(ctx)
	if err != nil {
		return nil, err
	}
	defer birak()
	return c.Cozucu.Coz(x, ad)
}
