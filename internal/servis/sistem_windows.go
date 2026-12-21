package servis

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"unsafe"

	"aralik/internal/ag"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// karisanlar ağa karışabilen programlardır: süreç adının başı → gösterilen ad.
var karisanlar = map[string]string{
	"goodbyedpi": "GoodbyeDPI", "winws": "zapret", "zapret": "zapret", "ciadpi": "ByeDPI", "byedpi": "ByeDPI", "spoofdpi": "SpoofDPI", "splitwire": "SplitWire",
	"warp-svc": "Cloudflare WARP", "protonvpn": "Proton VPN", "mullvad": "Mullvad", "nordvpn": "NordVPN", "expressvpn": "ExpressVPN", "surfshark": "Surfshark",
	"windscribe": "Windscribe", "openvpn": "OpenVPN", "wireguard": "WireGuard", "tailscaled": "Tailscale", "zerotier": "ZeroTier", "psiphon": "Psiphon",
	"sing-box": "sing-box", "v2ray": "V2Ray", "xray": "Xray", "clash": "Clash", "mihomo": "Clash", "nekoray": "NekoRay", "hiddify": "Hiddify", "outline": "Outline",
	"adguard": "AdGuard", "dnscrypt-proxy": "dnscrypt-proxy", "yogadns": "YogaDNS", "nextdns": "NextDNS", "proxifier": "Proxifier",
	"netlimiter": "NetLimiter", "nlsvc": "NetLimiter", "cfosspeed": "cFosSpeed", "simplewall": "simplewall", "glasswire": "GlassWire", "killernetwork": "Killer Network",
}

// sistemBilgisi bilgisayarın sorunu etkileyebilecek yanlarıdır. Bilgisayarın ve
// kullanıcının adı alınmaz.
func sistemBilgisi() []string {
	v := windows.RtlGetVersion()
	l := []string{fmt.Sprintf("Windows %s, yapı %d.%d, %s", kayitMetni(`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "DisplayVersion"),
		v.BuildNumber, kayitSayisi(`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "UBR"), runtime.GOARCH)}
	l = append(l, fmt.Sprintf("İşlemci: %s, %d çekirdek", strings.TrimSpace(kayitMetni(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")), runtime.NumCPU()))
	l = append(l, bellek(), "Antivirüs: "+yoksa(antivirusler()), "Ağa karışabilecek programlar: "+yoksa(karisanProgramlar()))
	return l
}

func yoksa(l []string) string {
	if len(l) == 0 {
		return "görülmedi"
	}
	return strings.Join(l, ", ")
}

func kayitMetni(yol, ad string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, yol, registry.QUERY_VALUE)
	if err != nil {
		return "?"
	}
	defer k.Close()
	if s, _, err := k.GetStringValue(ad); err == nil {
		return s
	}
	return "?"
}

func kayitSayisi(yol, ad string) uint64 {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, yol, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer k.Close()
	n, _, _ := k.GetIntegerValue(ad)
	return n
}

func altAnahtarlar(yol string) []string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, yol, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	l, _ := k.ReadSubKeyNames(-1)
	return l
}

// bellekDurumu MEMORYSTATUSEX yapısıdır.
type bellekDurumu struct {
	boy, yuk                                 uint32
	toplam, bos, s1, s2, sanal, sanalBos, ek uint64
}

func bellek() string {
	d := bellekDurumu{}
	d.boy = uint32(unsafe.Sizeof(d))
	if r, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&d))); r == 0 {
		return "Bellek okunamadı: " + err.Error()
	}
	return fmt.Sprintf("Bellek: %.1f GB, %%%d dolu", float64(d.toplam)/(1<<30), d.yuk)
}

// antivirusler Windows Güvenlik Merkezi'ne kayıtlı, açık olan antivirüslerdir.
func antivirusler() (l []string) {
	const kok = `SOFTWARE\Microsoft\Security Center\Provider\Av`
	for _, a := range altAnahtarlar(kok) {
		ad := kayitMetni(kok+`\`+a, "DISPLAYNAME")
		// Durumun ikinci baytı: 0x10 açık, 0x00 ve 0x01 kapalı.
		if acik := kayitSayisi(kok+`\`+a, "STATE")>>8&0xF0 == 0x10; acik && !slices.Contains(l, ad) {
			l = append(l, ad)
		}
	}
	return l
}

// karisanProgramlar çalışan karisanlar'ı ve kayıtlı WinDivert sürücüsünü verir.
func karisanProgramlar() (l []string) {
	ekle := func(ad string) {
		if !slices.Contains(l, ad) {
			l = append(l, ad)
		}
	}
	for _, s := range surecler() {
		for on, ad := range karisanlar {
			if strings.HasPrefix(strings.ToLower(s), on) {
				ekle(ad)
			}
		}
	}
	slices.Sort(l)
	for _, s := range altAnahtarlar(`SYSTEM\CurrentControlSet\Services`) {
		if strings.HasPrefix(strings.ToLower(s), "windivert") {
			ekle(s + " sürücüsü (kayıtlı)")
		}
	}
	return l
}

func surecler() (l []string) {
	h, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(h)
	p := windows.ProcessEntry32{}
	p.Size = uint32(unsafe.Sizeof(p))
	for err = windows.Process32First(h, &p); err == nil; err = windows.Process32Next(h, &p) {
		l = append(l, windows.UTF16ToString(p.ExeFile[:]))
	}
	return l
}

// hatBilgisi internete çıkan kartı ve ağın verdiği DNS'i anlatır.
func hatBilgisi() []string {
	a, err := ag.Fiziksel(0)
	if err != nil {
		return []string{"okunamadı: " + err.Error()}
	}
	v6 := "yok"
	for _, p := range a.AltAglar {
		if ip := p.Addr(); ip.Is6() && ip.IsGlobalUnicast() && !ip.IsPrivate() {
			v6 = "var"
		}
	}
	return []string{
		"Kart: " + ag.KartBilgisi(a.Luid),
		fmt.Sprintf("Ağ geçidi: %v, DNS: %v, son ek: %q, IPv6: %s", a.GecitV4, a.DNS, a.SonEk, v6),
	}
}
