package ag

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"
)

const (
	luidKablo = iota + 1
	luidWifi
	luidBizim
	luidVPN
	luidVMnet1
	luidVMnet8
	luidHyperV
	luidBluetooth
)

func rotaYap(hedef, durak string, luid uint64, olcu uint32) rota {
	return rota{hedef: netip.MustParsePrefix(hedef), durak: netip.MustParseAddr(durak), luid: luid, olcu: olcu}
}

// evTablosu kablosu ve Wi-Fi'si bağlı, VPN'siz bir bilgisayardır; bizim kart açıktır.
func evTablosu(ek ...rota) tablo {
	return tablo{
		rotalar: append([]rota{
			rotaYap("0.0.0.0/0", "192.168.1.1", luidWifi, 0),
			rotaYap("0.0.0.0/0", "192.168.50.1", luidKablo, 0),
			rotaYap("192.168.50.0/24", "0.0.0.0", luidKablo, 256),
			rotaYap("198.18.0.0/15", "172.19.0.2", luidBizim, 0),
		}, ek...),
		kartlar: map[uint64]kart{
			luidKablo:     {indeks: 5, ad: "Ethernet 3", tanim: "ASIX USB to Gigabit Ethernet Family Adapter", olcu: 25, donanim: true, bagli: true},
			luidWifi:      {indeks: 11, ad: "WiFi", tanim: "Intel(R) Wi-Fi 6 AX201 160MHz", olcu: 45, donanim: true, bagli: true},
			luidBizim:     {indeks: 30, ad: "aralik", tanim: "sing-tun Tunnel", olcu: 0, bagli: true},
			luidVPN:       {indeks: 40, ad: "NordLynx", tanim: "NordLynx Tunnel", olcu: 5, bagli: true},
			luidVMnet1:    {indeks: 20, ad: "VMware Network Adapter VMnet1", tanim: "VMware Virtual Ethernet Adapter for VMnet1", olcu: 35, bagli: true},
			luidVMnet8:    {indeks: 9, ad: "VMware Network Adapter VMnet8", tanim: "VMware Virtual Ethernet Adapter for VMnet8", olcu: 35, bagli: true},
			luidHyperV:    {indeks: 50, ad: "vEthernet (Dış)", tanim: "Hyper-V Virtual Ethernet Adapter #2", olcu: 15, bagli: true},
			luidBluetooth: {indeks: 15, ad: "Bluetooth Network Connection", tanim: "Bluetooth Device (Personal Area Network)", ortam: 10, olcu: 65, bagli: true},
		},
	}
}

func fizikselBekle(t *testing.T, tb tablo, luid uint64) {
	t.Helper()
	r, ok := tb.fiziksel(luidBizim)
	if !ok || r.luid != luid {
		t.Fatalf("fiziksel = %d (%v), %d beklenirdi", r.luid, ok, luid)
	}
}

func TestFizikselEnDusukOlcu(t *testing.T) {
	tb := evTablosu()
	fizikselBekle(t, tb, luidKablo)
	tb.rotalar[1].olcu = 100 // Windows rota ile kartın ölçüsünü toplar: 125 > 45
	fizikselBekle(t, tb, luidWifi)
}

func TestKablosuCekilenKartSayilmaz(t *testing.T) {
	tb := evTablosu()
	k := tb.kartlar[luidKablo]
	k.bagli = false // Windows bağlı olmayan kartın varsayılan rotasını tabloda tutar
	tb.kartlar[luidKablo] = k
	fizikselBekle(t, tb, luidWifi)
}

func TestBizimKartSayilmaz(t *testing.T) {
	tb := evTablosu(rotaYap("0.0.0.0/0", "172.19.0.2", luidBizim, 0))
	fizikselBekle(t, tb, luidKablo)
	if v := tb.vpn(luidBizim); v.Var {
		t.Fatalf("bizim kart VPN sayıldı: %+v", v)
	}
	k := tb.kartlar[luidBizim]
	k.donanim = true
	tb.kartlar[luidBizim] = k
	fizikselBekle(t, tb, luidKablo)
}

func vpnBekle(t *testing.T, tb tablo) {
	t.Helper()
	if v := tb.vpn(luidBizim); !v.Var || v.Ad != "NordLynx" {
		t.Fatalf("VPN = %+v, NordLynx beklenirdi", v)
	}
	fizikselBekle(t, tb, luidKablo)
}

func TestVPNVarsayilan(t *testing.T) {
	vpnBekle(t, evTablosu(rotaYap("0.0.0.0/0", "0.0.0.0", luidVPN, 0)))
}

func TestVPNIkiyeBolunmus(t *testing.T) {
	tb := evTablosu(
		rotaYap("0.0.0.0/1", "10.8.0.1", luidVPN, 500),
		rotaYap("128.0.0.0/1", "10.8.0.1", luidVPN, 500),
	)
	vpnBekle(t, tb)
}

// Öğrenilmiş sitelerin /32 rotaları denetim adreslerini örtebilir.
func TestBizimRotaVPNiGizlemez(t *testing.T) {
	vpnBekle(t, evTablosu(
		rotaYap("0.0.0.0/0", "0.0.0.0", luidVPN, 0),
		rotaYap("93.184.215.14/32", "172.19.0.2", luidBizim, 0),
		rotaYap("151.101.1.1/32", "172.19.0.2", luidBizim, 0),
	))
}

func vpnYok(t *testing.T, tb tablo) {
	t.Helper()
	if v := tb.vpn(luidBizim); v.Var || v.Ad != "" {
		t.Fatalf("VPN = %+v, yok beklenirdi", v)
	}
}

func TestKismiVPN(t *testing.T) {
	vpnYok(t, evTablosu(rotaYap("10.0.0.0/8", "0.0.0.0", luidVPN, 0)))
	vpnYok(t, evTablosu(rotaYap("8.8.8.0/24", "0.0.0.0", luidVPN, 0))) // tek hedef yetmez
}

func TestVMwareVPNDegil(t *testing.T) {
	tb := evTablosu(
		rotaYap("192.168.119.0/24", "0.0.0.0", luidVMnet1, 256),
		rotaYap("192.168.160.0/24", "0.0.0.0", luidVMnet8, 256),
	)
	vpnYok(t, tb)
	fizikselBekle(t, tb, luidKablo)
}

func TestBluetoothTelefonInterneti(t *testing.T) {
	tb := evTablosu()
	tb.rotalar = []rota{rotaYap("0.0.0.0/0", "172.20.10.1", luidBluetooth, 0)}
	vpnYok(t, tb)
	fizikselBekle(t, tb, luidBluetooth)
}

func TestHyperVDisAnahtar(t *testing.T) {
	tb := evTablosu(rotaYap("0.0.0.0/0", "192.168.50.1", luidHyperV, 0))
	vpnYok(t, tb)
	fizikselBekle(t, tb, luidHyperV)
}

func TestFizikselYok(t *testing.T) {
	tb := evTablosu()
	tb.rotalar = tb.rotalar[2:]
	if r, ok := tb.fiziksel(luidBizim); ok {
		t.Fatalf("varsayılan rota yokken kart bulundu: %+v", r)
	}
}

func TestTabloOkumaHatasi(t *testing.T) {
	ev := evTablosu(
		rotaYap("0.0.0.0/0", "0.0.0.0", luidVPN, 0),
		rotaYap("10.0.0.0/8", "0.0.0.0", luidVPN, 0),
	)
	okuyan := func(hata error) func(uint64) (kart, error) {
		return func(luid uint64) (kart, error) {
			if luid == luidVPN {
				return kart{}, hata
			}
			return ev.kartlar[luid], nil
		}
	}
	// Okunamayan kart VPN olabilir: yok sayılırsa trafik onun dışına kaçar.
	red := errors.New("erişim reddedildi")
	if _, err := tabloKur(ev.rotalar, okuyan(red)); !errors.Is(err, red) {
		t.Fatalf("hata = %v, %v beklenirdi", err, red)
	}
	tb, err := tabloKur(ev.rotalar, okuyan(errKartGitti))
	if err != nil {
		t.Fatalf("kaldırılmış kart okumayı bozdu: %v", err)
	}
	vpnYok(t, tb)
	fizikselBekle(t, tb, luidKablo)
}

func TestBagliAdres(t *testing.T) {
	// 0x00000105: ağ sırası bellekte 00 00 01 05, küçük uçlu okunuşu 0x05010000.
	if d, v := kartSecenegi("tcp4", 0x105); d != 0 || v != 0x05010000 {
		t.Fatalf("IPv4: düzey %d, değer %#x", d, v)
	}
	if d, v := kartSecenegi("udp6", 0x105); d != 41 || v != 0x105 {
		t.Fatalf("IPv6: düzey %d, değer %#x", d, v)
	}
}

func TestBagliKartYoksaAcilmaz(t *testing.T) {
	yok := errors.New("kart yok")
	if err := Bagli(func() (Arayuz, error) { return Arayuz{}, yok })("tcp4", "8.8.8.8:443", nil); !errors.Is(err, yok) {
		t.Fatalf("hata = %v", err)
	}
	// İndeks 0 bağlamayı kaldırmak demektir: soket bizim karta düşebilirdi.
	if err := Bagli(func() (Arayuz, error) { return Arayuz{}, nil })("tcp4", "8.8.8.8:443", nil); err == nil {
		t.Fatal("indekssiz kartla soket açıldı")
	}
}

func TestToplanir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, iptal := context.WithCancel(t.Context())
		olay := make(chan struct{}, 1)
		var anlar []time.Duration
		bas := time.Now()
		bitti := make(chan struct{})
		go func() {
			defer close(bitti)
			topla(ctx, olay, func() { anlar = append(anlar, time.Since(bas)) })
		}()
		for range 10 { // 0-450 ms: tek çağrı
			select {
			case olay <- struct{}{}:
			default:
			}
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(time.Second)
		olay <- struct{}{} // 1500 ms: ayrı çağrı
		time.Sleep(time.Second)
		olay <- struct{}{} // beklerken iptal: çağrı yok
		time.Sleep(100 * time.Millisecond)
		iptal()
		<-bitti
		if len(anlar) != 2 || anlar[0] != 500*time.Millisecond || anlar[1] != 2*time.Second {
			t.Fatalf("çağrılar: %v", anlar)
		}
	})
}
