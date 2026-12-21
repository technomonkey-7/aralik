package servis

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// yetkileriBirak sürecin sürücü yükleme dışındaki bütün ayrıcalıklarını kalıcı
// olarak siler. Kart bundan sonra da kapatılıp açılabilir (denendi).
func yetkileriBirak() error {
	var kalan windows.LUID
	ad, err := windows.UTF16PtrFromString("SeLoadDriverPrivilege")
	if err != nil {
		return err
	}
	if err := windows.LookupPrivilegeValue(nil, ad, &kalan); err != nil {
		return err
	}
	var t windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_ADJUST_PRIVILEGES, &t); err != nil {
		return err
	}
	defer t.Close()
	var n uint32
	_ = windows.GetTokenInformation(t, windows.TokenPrivileges, nil, 0, &n)
	if n == 0 {
		return errors.New("ayrıcalık listesi alınamadı")
	}
	buf := make([]byte, n)
	if err := windows.GetTokenInformation(t, windows.TokenPrivileges, &buf[0], n, &n); err != nil {
		return err
	}
	tp := (*windows.Tokenprivileges)(unsafe.Pointer(&buf[0]))
	for i := range tp.AllPrivileges() {
		p := &tp.AllPrivileges()[i]
		if p.Luid != kalan {
			p.Attributes = windows.SE_PRIVILEGE_REMOVED
		}
	}
	return windows.AdjustTokenPrivileges(t, false, tp, 0, nil, nil)
}
