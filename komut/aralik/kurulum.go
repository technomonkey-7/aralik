package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"aralik/internal/iletisim"
	"aralik/internal/motor"
)

// Kurulum sihirbazının (kurulum/aralik.iss) sorduğu iki şey burada: sihirbazı
// açan oturumun kullanıcısı kim, kurulan motor sağlam mı.

// saglam kurulumun tuttuğunu gösteren hallerdir. Motorun kendi suçu olmayan
// beklemeler (internet yok, başka VPN açık) ve kullanıcının kapatmış olması
// da sağlamdır; yoksa güncelleme boşuna geri alınırdı.
func saglam(d motor.Durum) bool {
	switch d.Hal {
	case motor.Calisiyor, motor.Duraklatildi, motor.VPNBekliyor:
		return true
	case motor.Hata:
		return d.Kod == "ag-yok"
	}
	return false
}

// kartHali motora sorulamadığında dışarıdan görülebilendir.
type kartHali int

const (
	bilinmiyor kartHali = iota
	kartAcik
	kartBozuk
)

// kartaBak sanal karta, kart yoksa motorun kendi kaydına bakar. Kaydı yalnız
// yönetici okuyabilir; sihirbaz öyle çalışır.
func kartaBak() kartHali {
	if k, err := net.InterfaceByName("aralik"); err == nil && k.Flags&net.FlagUp != 0 {
		return kartAcik
	}
	v, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return bilinmiyor
	}
	if b, err := os.ReadFile(filepath.Join(v, "Aralik", "motor.log")); err == nil && kayittanBozuk(b) {
		return kartBozuk
	}
	return bilinmiyor
}

// kayittanBozuk servisin son başlayışından beri kartın açılamadığını söyler.
func kayittanBozuk(b []byte) bool {
	i := bytes.LastIndex(b, []byte("servis başlıyor"))
	return i >= 0 && bytes.Contains(b[i:], []byte("kart açılamadı"))
}

// denetle motor sağlam olana kadar, en çok sure boyunca sorar. Sihirbaz başka
// bir yönetici hesabıyla açıldıysa motor ona cevap vermez; o zaman bak'a göre
// karar verir. 0 sağlam · 1 sağlam değil · 3 anlaşılamadı.
func denetle(ctx context.Context, sor func(context.Context, iletisim.Istek) (iletisim.Cevap, error), bak func() kartHali, sure, ara time.Duration) int {
	ctx, iptal := context.WithTimeout(ctx, sure)
	defer iptal()
	son := 1
	for {
		c, err := sor(ctx, iletisim.Istek{Is: "durum"})
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			switch bak() {
			case kartAcik:
				return 0
			case kartBozuk:
				son = 1
			default:
				son = 3
			}
		} else if err == nil && c.Tamam && c.Durum != nil && saglam(*c.Durum) {
			return 0
		}
		select {
		case <-ctx.Done():
			return son
		case <-time.After(ara):
		}
	}
}

var (
	wtsapi      = windows.NewLazySystemDLL("wtsapi32.dll")
	oturumBilgi = wtsapi.NewProc("WTSQuerySessionInformationW")
)

// oturumMetni bu sürecin oturumuna ait bir bilgiyi verir.
func oturumMetni(bilgi uintptr) (string, error) {
	var p *uint16
	var n uint32
	const buOturum = ^uintptr(0) // WTS_CURRENT_SESSION
	r, _, err := oturumBilgi.Call(0, buOturum, bilgi, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "", err
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(p)))
	return windows.UTF16PtrToString(p), nil
}

// oturumSahibiMi bu sürecin paneli oturumun sahibi adına açıp açamayacağını
// söyler (bkz. oturumBen).
func oturumSahibiMi() int {
	s, err := oturumSID()
	if err != nil {
		return 1
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return 1
	}
	return oturumBen(u.User.Sid.String(), s, yukseltilmis())
}

// oturumBen: 0 açabilir · 1 sihirbaz başka bir yönetici hesabıyla açılmış,
// açamaz · 2 hesap doğru ama "yönetici olarak çalıştır" denmiş: panel bu
// yetkiyle açılmamalı, sıradan yetkili kısayol ona seslenemez.
func oturumBen(ben, sahip string, yuksek bool) int {
	switch {
	case sahip == "" || ben != sahip:
		return 1
	case yuksek:
		return 2
	}
	return 0
}

// yukseltilmis sürecin yönetici onayıyla yükseltildiğini söyler. Hesap
// denetimi kapalıysa herkes tek yetkiyle çalışır; o yükseltilmiş sayılmaz.
func yukseltilmis() bool {
	const tam = 2 // TokenElevationTypeFull
	var tur, n uint32
	err := windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenElevationType, (*byte)(unsafe.Pointer(&tur)), uint32(unsafe.Sizeof(tur)), &n)
	return err == nil && tur == tam
}

// oturumSID Windows'ta oturum açmış olan kullanıcıdır. Yönetici onayını başka
// bir hesap vermişse süreç o hesapla çalışır, ama Aralık'ı kullanacak olan
// oturumun sahibidir.
func oturumSID() (string, error) {
	const ad, alan = 5, 7 // WTSUserName, WTSDomainName
	k, err := oturumMetni(ad)
	if err != nil {
		return "", fmt.Errorf("oturum okunamadı: %w", err)
	}
	if k == "" {
		return "", errors.New("bu oturumda kullanıcı yok")
	}
	if a, err := oturumMetni(alan); err == nil && a != "" {
		k = a + `\` + k
	}
	sid, _, tur, err := windows.LookupSID("", k)
	if err != nil {
		return "", fmt.Errorf("kullanıcı bulunamadı: %w", err)
	}
	if tur != windows.SidTypeUser {
		return "", fmt.Errorf("oturumun sahibi kullanıcı değil (tür %d)", tur)
	}
	return sid.String(), nil
}
