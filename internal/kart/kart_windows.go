package kart

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync"

	"aralik/internal/yakala"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/adapter/service"
	C "github.com/sagernet/sing-box/constant"
	sdns "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/tun"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/windnsapi"
	"golang.org/x/sys/windows"
)

// Ad kartın Windows'ta görünen adıdır.
const Ad = "aralik"

type kart struct {
	kutu  *box.Box
	iptal context.CancelFunc
	luid  uint64
	durak netip.Addr
	bir   sync.Once
}

func (k *kart) Luid() uint64      { return k.luid }
func (k *kart) Durak() netip.Addr { return k.durak }

// Kapat kartı kaldırır; kartın DNS'i, rotaları ve süzgeçleri onunla gider.
func (k *kart) Kapat() (err error) {
	k.bir.Do(func() {
		k.iptal()
		err = k.kutu.Close()
		_ = windnsapi.FlushResolverCache() // sahte IP'ler Windows'un önbelleğinde kalmasın
	})
	return err
}

// Ac sanal kartı açar. Yönetici (servis) yetkisi gerekir. ctx bitince karttan
// geçen bağlantılar kapanır; kart Kapat ile kalkar.
func Ac(ctx context.Context, a yakala.KartAyari) (yakala.KartUcu, error) {
	var kullanilan []netip.Prefix
	agAdresleri, err := net.InterfaceAddrs()
	if err != nil {
		return nil, fmt.Errorf("ağ adresleri okunamadı: %w", err)
	}
	for _, x := range agAdresleri {
		if p, err := netip.ParsePrefix(x.String()); err == nil {
			kullanilan = append(kullanilan, p)
		}
	}
	adres, err := adresSec(kullanilan)
	if err != nil {
		return nil, err
	}
	ctx, iptal := context.WithCancel(ctx)
	kutu, err := kutuKur(ctx, a, adres)
	if err != nil {
		iptal()
		return nil, err
	}
	k := &kart{kutu: kutu, iptal: iptal, durak: adres.Addr().Next()}
	if err := kutu.Start(); err != nil {
		_ = k.Kapat()
		return nil, fmt.Errorf("kart başlatılamadı: %w", err)
	}
	if k.luid, err = luidBul(); err != nil {
		_ = k.Kapat()
		return nil, err
	}
	return k, nil
}

func luidBul() (uint64, error) {
	i, err := net.InterfaceByName(Ad)
	if err != nil {
		return 0, fmt.Errorf("kart bulunamadı: %w", err)
	}
	satir := windows.MibIfRow2{InterfaceIndex: uint32(i.Index)}
	if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &satir); err != nil {
		return 0, fmt.Errorf("kart okunamadı: %w", err)
	}
	return satir.InterfaceLuid, nil
}

// kutuKur sing-box'ı yalnız gereken parçalarla kurar; kartı açmaz.
func kutuKur(ctx context.Context, a yakala.KartAyari, adres netip.Prefix) (*box.Box, error) {
	giris := inbound.NewRegistry()
	tun.RegisterInbound(giris)
	cikis := outbound.NewRegistry()
	cikisKaydet(cikis, ctx, a)
	dnsler := sdns.NewTransportRegistry()
	dnsKaydet(dnsler, a)
	ctx = box.Context(ctx, giris, cikis, endpoint.NewRegistry(), dnsler, service.NewRegistry(), certificate.NewRegistry())

	program, err := os.Executable()
	if err != nil {
		return nil, err
	}
	yol, err := json.Marshal(program)
	if err != nil {
		return nil, err
	}
	var secenek option.Options
	secenek, err = json.UnmarshalExtendedContext[option.Options](ctx, []byte(ayarMetni(adres, string(yol))))
	if err != nil {
		return nil, fmt.Errorf("kart ayarı geçersiz: %w", err)
	}
	k, err := box.New(box.Options{Context: ctx, Options: secenek})
	if err != nil {
		return nil, fmt.Errorf("kart kurulamadı: %w", err)
	}
	return k, nil
}

// ayarMetni sing-box ayarıdır. strict_route Windows'un soruları öbür
// kartlardan da (açık) yollamasını keser; DNS önbelleği kapalıdır ki karar
// değişince eski cevap kalmasın; no_drop olmadan sing-box çok sayıda QUIC
// reddinden sonra sessizce düşürmeye geçer ve tarayıcı bekler.
// Günlük kapalıdır: satırlarda site adları geçer, dışarıdan verilen günlükçü de
// sing-box'a çalışma klasöründe (serviste System32) önbellek dosyası açtırır.
func ayarMetni(adres netip.Prefix, programYolu string) string {
	return fmt.Sprintf(`{
 "log": {"disabled": true},
 "dns": {
  "servers": [{"type": %q, "tag": "cevap"}, {"type": %q, "tag": "sahte"}],
  "final": "cevap",
  "disable_cache": true
 },
 "inbounds": [{
  "type": "tun", "tag": "kart", "interface_name": %q,
  "address": [%q, %q],
  "route_address": ["198.18.0.0/15", %q],
  "auto_route": true, "strict_route": true, "stack": "gvisor",
  "udp_mapping": "address_and_port_dependent", "udp_filtering": "address_and_port_dependent", "udp_timeout": "2m", "udp_nat_max": 1024
 }],
 "outbounds": [{"type": %q, "tag": "aralik"}, {"type": %q, "tag": "dongu"}],
 "route": {
  "rules": [
   {"process_path": [%s], "action": "route", "outbound": "dongu"},
   {"network": "udp", "port": 443, "action": "reject", "no_drop": true}
  ],
  "final": "aralik",
  "auto_detect_interface": false
 }
}`, turCevap, C.DNSTypeFakeIP, Ad, adres, kartV6, kartV6.Masked(), turCikis, turDongu, programYolu)
}
