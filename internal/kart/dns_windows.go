package kart

import (
	"context"
	"errors"
	"net/netip"

	"aralik/internal/dns"
	"aralik/internal/yakala"

	mdns "github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	sdns "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
)

const turCevap = "aralik-cevap"

// dnsKaydet iki DNS sunucusu tanıtır: soruları cevaplayan bizimki ve
// sing-box'ın sahte IP'yi ada çevirirken baktığı, soru almayan "fakeip".
func dnsKaydet(r *sdns.TransportRegistry, a yakala.KartAyari) {
	sdns.RegisterTransport[option.StubOptions](r, turCevap, func(_ context.Context, _ log.ContextLogger, ad string, _ option.StubOptions) (adapter.DNSTransport, error) {
		return &cevapSunucu{sdns.NewTransportAdapter(turCevap, ad, nil), a.Cevapla}, nil
	})
	sdns.RegisterTransport[option.StubOptions](r, C.DNSTypeFakeIP, func(_ context.Context, _ log.ContextLogger, ad string, _ option.StubOptions) (adapter.DNSTransport, error) {
		return &sahteSunucu{cevapSunucu{sdns.NewTransportAdapter(C.DNSTypeFakeIP, ad, nil), a.Cevapla}, a.Tablo}, nil
	})
}

type cevapSunucu struct {
	sdns.TransportAdapter
	cevapla func(ctx context.Context, sorgu []byte) ([]byte, error)
}

func (c *cevapSunucu) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (c *cevapSunucu) Reset()                                         {}

func (c *cevapSunucu) Exchange(ctx context.Context, q *mdns.Msg) (*mdns.Msg, error) {
	sorgu, err := q.Pack()
	if err != nil {
		return nil, err
	}
	b, err := c.cevapla(ctx, sorgu)
	if err != nil {
		return nil, err
	}
	r := new(mdns.Msg)
	if err := r.Unpack(b); err != nil {
		return nil, err
	}
	return r, nil
}

func (c *cevapSunucu) ExchangeAsync(ctx context.Context, q *mdns.Msg, bitti func(*mdns.Msg, error)) {
	go func() { bitti(c.Exchange(ctx, q)) }()
}

type sahteSunucu struct {
	cevapSunucu
	tablo *dns.Tablo
}

func (s *sahteSunucu) Store() adapter.FakeIPStore { return sahteDepo{s.tablo} }

// sahteDepo dns.Tablo'yu sing-box'a gösterir; adresleri sing-box değil Cevaplayici dağıtır.
type sahteDepo struct{ t *dns.Tablo }

func (d sahteDepo) Start() error                        { return nil }
func (d sahteDepo) Close() error                        { return nil }
func (d sahteDepo) Reset() error                        { return nil }
func (d sahteDepo) Contains(ip netip.Addr) bool         { return d.t.Icinde(ip.Unmap()) }
func (d sahteDepo) Lookup(ip netip.Addr) (string, bool) { return d.t.Ad(ip.Unmap()) }
func (d sahteDepo) Create(string, bool) (netip.Addr, error) {
	return netip.Addr{}, errors.New("sahte adresi sing-box dağıtmaz")
}
