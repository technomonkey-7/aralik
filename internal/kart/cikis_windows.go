package kart

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"

	"aralik/internal/yakala"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const (
	turCikis = "aralik"
	turDongu = "aralik-dongu"
)

var errKullanilmaz = errors.New("bu çıkıştan bağlantı açılmaz")

// cikisKaydet karttan gelen akışları alan iki çıkış tanıtır: beyne verilenler
// ve motorun kendi bağlantıları. İkincisi hiç olmamalı (soketler fiziksel
// karta bağlıdır); olursa trafik kendine dönmesin diye reddedilir.
func cikisKaydet(r *outbound.Registry, ctx context.Context, a yakala.KartAyari) {
	yeni := func(tur string, dongu bool) {
		outbound.Register[option.StubOptions](r, tur, func(_ context.Context, _ adapter.Router, _ log.ContextLogger, ad string, _ option.StubOptions) (adapter.Outbound, error) {
			return &cikis{Adapter: outbound.NewAdapter(tur, ad, []string{N.NetworkTCP, N.NetworkUDP}, nil), ctx: ctx, a: a, dongu: dongu}, nil
		})
	}
	yeni(turCikis, false)
	yeni(turDongu, true)
}

type cikis struct {
	outbound.Adapter
	ctx    context.Context
	a      yakala.KartAyari
	dongu  bool
	uyarma sync.Once
}

func (c *cikis) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, errKullanilmaz
}

func (c *cikis) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errKullanilmaz
}

func (c *cikis) kendimiz() bool {
	if c.dongu {
		c.uyarma.Do(func() {
			if c.a.Gunluk != nil {
				c.a.Gunluk("motorun kendi bağlantısı karta düştü, reddedildi")
			}
		})
	}
	return c.dongu
}

func akis(m adapter.InboundContext) yakala.Akis {
	if m.FakeIP {
		return yakala.Akis{Hedef: netip.AddrPortFrom(m.OriginDestination.Addr.Unmap(), m.Destination.Port), Ad: m.Destination.Fqdn}
	}
	return yakala.Akis{Hedef: netip.AddrPortFrom(m.Destination.Addr.Unmap(), m.Destination.Port)}
}

// yarimKapanan sing-box'ın sarmaladığı bağlantıya CloseWrite'ını geri verir:
// onsuz bir yön bitince öbür yön de kesilir.
type yarimKapanan struct {
	net.Conn
	ic N.WriteCloser
}

func (y yarimKapanan) CloseWrite() error { return y.ic.CloseWrite() }

func baglantiYap(c net.Conn) net.Conn {
	if ic, ok := common.Cast[N.WriteCloser](c); ok {
		return yarimKapanan{c, ic}
	}
	return c
}

func (c *cikis) NewConnection(_ context.Context, conn net.Conn, m adapter.InboundContext, kapandi N.CloseHandlerFunc) {
	// Bekçi motorun içinden bağlanır; döngü kuralı onu reddetmemeli.
	if !akis(m).Bekci() && c.kendimiz() {
		N.CloseOnHandshakeFailure(conn, kapandi, errKullanilmaz)
		return
	}
	c.a.Yakala.TCP(c.ctx, baglantiYap(conn), func() error { return N.ReportConnHandshakeSuccess(conn, nil) }, akis(m))
	if kapandi != nil {
		kapandi(nil)
	}
}

func (c *cikis) NewPacketConnection(_ context.Context, conn N.PacketConn, m adapter.InboundContext, kapandi N.CloseHandlerFunc) {
	if c.kendimiz() {
		N.CloseOnHandshakeFailure(conn, kapandi, errKullanilmaz)
		return
	}
	if err := N.ReportPacketConnHandshakeSuccess(conn, nil); err != nil {
		N.CloseOnHandshakeFailure(conn, kapandi, err)
		return
	}
	c.a.Yakala.PaketAl(c.ctx, bufio.NewNetPacketConn(conn), akis(m))
	if kapandi != nil {
		kapandi(nil)
	}
}
