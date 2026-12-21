package yakala

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sync/atomic"
	"time"
)

// udpSessiz iki yönde de paket geçmeyen oturumun kapanma süresidir.
const udpSessiz = 2 * time.Minute

// UDPAdlari şu anda cevap alan UDP oturumlarının adlarını verir. VPN sunucusuna
// adla bağlanan program da bunların arasındadır.
func (y *Yakalayici) UDPAdlari() []string {
	var l []string
	y.udp.Range(func(_, ad any) bool { l = append(l, ad.(string)); return true })
	slices.Sort(l)
	return slices.Compact(l)
}

// PaketAl karttan gelen tek hedefli bir UDP oturumunu taşır. Cevaplar,
// uygulamanın yolladığı adresten (sahte IP) gelmiş görünür. QUIC (443) buraya
// gelmez; kart onu reddeder.
func (y *Yakalayici) PaketAl(ctx context.Context, p net.PacketConn, a Akis) {
	defer p.Close()
	y.acik.Add(1)
	defer y.acik.Add(-1)
	y.goruldu(a.Ad)
	uc := a.Hedef
	if a.Ad != "" {
		ipler, err := y.B.Adresler(ctx, a.Ad)
		if err != nil || len(ipler) == 0 {
			return
		}
		uc = netip.AddrPortFrom(ipler[0], a.Hedef.Port())
	}
	basla := time.Now()
	uzak, err := y.UDP(ctx, "udp", uc.String())
	y.bildir(Olay{Ad: a.Ad, Kapi: uc.Port(), Yol: "udp", Hata: err}, basla)
	if err != nil {
		return
	}
	defer uzak.Close()
	dur := context.AfterFunc(ctx, func() { _ = p.Close(); _ = uzak.Close() })
	defer dur()

	var istemci atomic.Pointer[net.Addr]
	defer y.udp.Delete(&istemci)
	uzat := func() {
		son := time.Now().Add(udpSessiz)
		_ = p.SetReadDeadline(son)
		_ = uzak.SetReadDeadline(son)
	}
	uzat()
	bitti := make(chan struct{})
	go func() {
		defer close(bitti)
		defer p.Close() // karşı yön de bitsin
		b := make([]byte, 64<<10)
		ilk := true
		for {
			n, err := uzak.Read(b)
			if err != nil {
				return
			}
			if ilk && a.Ad != "" {
				ilk = false
				y.udp.Store(&istemci, a.Ad)
				y.B.BaskaKapiCalisti(a.Ad) // sınanmaz: bkz. sina
			}
			kim := istemci.Load()
			if kim == nil {
				continue
			}
			uzat()
			if _, err := p.WriteTo(b[:n], *kim); err != nil {
				return
			}
		}
	}()
	b := make([]byte, 64<<10)
	for {
		n, kim, err := p.ReadFrom(b)
		if err != nil {
			break
		}
		istemci.Store(&kim)
		uzat()
		if _, err := uzak.Write(b[:n]); err != nil {
			break
		}
	}
	_ = uzak.Close()
	<-bitti
}
