package ag

import (
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func tabloOku() (tablo, error) {
	var ham *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_INET, &ham); err != nil {
		return tablo{}, fmt.Errorf("rotalar okunamadı: %w", err)
	}
	defer windows.FreeMibTable(unsafe.Pointer(ham))
	var rotalar []rota
	for _, s := range ham.Rows() {
		rotalar = append(rotalar, rota{
			hedef: netip.PrefixFrom(adresV4(&s.DestinationPrefix.Prefix), int(s.DestinationPrefix.PrefixLength)),
			durak: adresV4(&s.NextHop),
			luid:  s.InterfaceLuid,
			olcu:  s.Metric,
		})
	}
	return tabloKur(rotalar, kartOku)
}

func adresV4(a *windows.RawSockaddrInet) netip.Addr {
	return netip.AddrFrom4((*windows.RawSockaddrInet4)(unsafe.Pointer(a)).Addr)
}

// kartOku kartları tek tek sorar: x/sys v0.51.0'da MibIpInterfaceRow Windows'un
// yapısından 8 bayt uzundur, GetIpInterfaceTable'ın ilk satırdan sonrası kayar.
func kartOku(luid uint64) (kart, error) {
	ip := windows.MibIpInterfaceRow{Family: windows.AF_INET, InterfaceLuid: luid}
	if err := windows.GetIpInterfaceEntry(&ip); err != nil {
		return kart{}, kartHatasi(err)
	}
	k := windows.MibIfRow2{InterfaceLuid: luid}
	if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &k); err != nil {
		return kart{}, kartHatasi(err)
	}
	return kart{
		indeks:  ip.InterfaceIndex,
		ad:      windows.UTF16ToString(k.Alias[:]),
		tanim:   windows.UTF16ToString(k.Description[:]),
		olcu:    ip.Metric,
		donanim: k.InterfaceAndOperStatusFlags&1 != 0, // HardwareInterface
		ortam:   k.PhysicalMediumType,
		bagli:   ip.Connected != 0,
		iletir:  ip.ForwardingEnabled != 0 || ip.WeakHostSend != 0,
	}, nil
}

func kartHatasi(err error) error {
	if errors.Is(err, windows.ERROR_NOT_FOUND) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return errKartGitti
	}
	return err
}

// ayrintiOku a.Luid kartının DNS sunucularını, son ekini ve alt ağlarını doldurur.
func ayrintiOku(a *Arayuz) error {
	var ilk *windows.IpAdapterAddresses
	boy := uint32(15000) // Microsoft'un önerdiği ilk boy
	for {
		b := make([]byte, boy)
		ilk = (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST, 0, ilk, &boy)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) || boy <= uint32(len(b)) {
			return fmt.Errorf("kartın ayrıntıları okunamadı: %w", err)
		}
	}
	for k := ilk; k != nil; k = k.Next {
		if k.Luid != a.Luid {
			continue
		}
		a.SonEk = windows.UTF16PtrToString(k.DnsSuffix)
		for d := k.FirstDnsServerAddress; d != nil; d = d.Next {
			// fec0::/10 ağdan gelmez: IPv6 DNS'i olmayan karta Windows'un yazdığı boş yer tutucudur.
			if ip := soketAdresi(&d.Address); ip.IsValid() && !eskiYerel.Contains(ip) {
				a.DNS = append(a.DNS, ip)
			}
		}
		for u := k.FirstUnicastAddress; u != nil; u = u.Next {
			if p, err := soketAdresi(&u.Address).WithZone("").Prefix(int(u.OnLinkPrefixLength)); err == nil {
				a.AltAglar = append(a.AltAglar, p)
			}
		}
		return nil
	}
	return errors.New("kartın ayrıntıları okunamadı: kart listede yok")
}

var eskiYerel = netip.MustParsePrefix("fec0::/10")

func soketAdresi(s *windows.SocketAddress) netip.Addr {
	ip, _ := netip.AddrFromSlice(s.IP())
	if ip.Is6() && ip.IsLinkLocalUnicast() {
		ip = ip.WithZone(strconv.FormatUint(uint64((*windows.RawSockaddrInet6)(unsafe.Pointer(s.Sockaddr)).Scope_id), 10))
	}
	return ip
}

func secenekYaz(fd uintptr, duzey, ad, deger int) error {
	return windows.SetsockoptInt(windows.Handle(fd), duzey, ad, deger)
}

var izleyen = struct {
	sync.Mutex
	kanallar map[chan<- struct{}]bool
}{kanallar: map[chan<- struct{}]bool{}}

func bildir() {
	izleyen.Lock()
	defer izleyen.Unlock()
	for k := range izleyen.kanallar {
		select {
		case k <- struct{}{}:
		default: // zaten bekleyen bir bildirim var
		}
	}
}

func rotaDegisti(_ uintptr, r *windows.MibIpForwardRow2, _ uint32) uintptr {
	if r == nil || r.DestinationPrefix.PrefixLength < 32 {
		bildir()
	}
	return 0
}

func kartDegisti(uintptr, *windows.MibIpInterfaceRow, uint32) uintptr {
	bildir()
	return 0
}

// geriCagrilar süreç başına bir kez oluşur: Go geri çağrı yerlerini geri almaz.
var geriCagrilar = sync.OnceValues(func() (rota, kart uintptr) {
	return syscall.NewCallback(rotaDegisti), syscall.NewCallback(kartDegisti)
})

// abone rota ve arayüz bildirimlerini olay kanalına yollatır. birak, Windows'ta
// süren geri çağrıları bekler.
func abone(olay chan<- struct{}) (birak func(), err error) {
	rotaGeri, kartGeri := geriCagrilar()
	var kulplar []windows.Handle
	birak = func() {
		for _, k := range kulplar {
			windows.CancelMibChangeNotify2(k) // geri çağrı izleyen kilidini ister: kilitsiz çağrılır
		}
		izleyen.Lock()
		delete(izleyen.kanallar, olay)
		izleyen.Unlock()
	}
	izleyen.Lock()
	izleyen.kanallar[olay] = true
	izleyen.Unlock()

	var kulp windows.Handle
	if err = windows.NotifyRouteChange2(windows.AF_INET, rotaGeri, nil, false, &kulp); err == nil {
		kulplar = append(kulplar, kulp)
		if err = windows.NotifyIpInterfaceChange(windows.AF_INET, kartGeri, nil, false, &kulp); err == nil {
			kulplar = append(kulplar, kulp)
			return birak, nil
		}
	}
	birak()
	return nil, fmt.Errorf("ağ değişikliği izlenemiyor: %w", err)
}

// KartBagli kartın (LUID) IPv4 arayüzünün Windows'ta bağlı olup olmadığını söyler.
func KartBagli(luid uint64) (bool, error) {
	k, err := kartOku(luid)
	if err != nil {
		return false, err
	}
	return k.bagli, nil
}

// KartOzeti kartın Windows'taki hâlini kayıt için kısaca yazar.
func KartOzeti(luid uint64) string {
	k, err := kartOku(luid)
	if err != nil {
		return "kart okunamadı: " + err.Error()
	}
	a := Arayuz{Index: k.indeks, Luid: luid}
	if err := ayrintiOku(&a); err != nil {
		return fmt.Sprintf("kart %d bağlı=%v ölçü=%d, %v", k.indeks, k.bagli, k.olcu, err)
	}
	return fmt.Sprintf("kart %d bağlı=%v ölçü=%d DNS=%v", k.indeks, k.bagli, k.olcu, a.DNS)
}

// KartBilgisi kartın modelini, bağlantı hızını ve en büyük paket boyunu yazar.
func KartBilgisi(luid uint64) string {
	k := windows.MibIfRow2{InterfaceLuid: luid}
	if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &k); err != nil {
		return "okunamadı: " + err.Error()
	}
	return fmt.Sprintf("%s, bağlantı hızı %d/%d Mbit/sn, MTU %d", windows.UTF16ToString(k.Description[:]), k.ReceiveLinkSpeed/1e6, k.TransmitLinkSpeed/1e6, k.Mtu)
}
