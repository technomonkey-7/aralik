// Package servis motoru Windows servisi olarak çalıştırır. Kurma ve kaldırma
// kurulum/aralik.iss'tedir: program kendini kopyalayıp servis kurarsa
// antivirüsler bunu zararlı davranış sayıyor.
package servis

import (
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Ad servisin adıdır.
const Ad = "Aralik"

// hafizaDosyasi veri klasöründeki hafızanın adıdır.
const hafizaDosyasi = "hafiza.json"

// veriIzni veri klasörünün güvenlik tanımıdır: yalnız SYSTEM ve yöneticiler;
// üst klasörden (ProgramData'da kullanıcılar dosya oluşturabilir) izin alınmaz.
const veriIzni = "O:BAG:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"

// veriYolu verinin yerini verir. Ortam değişkenlerine
// bakılmaz: onları sıradan kullanıcı değiştirebilir.
func veriYolu() (string, error) {
	v, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(v, "Aralik"), nil
}

// veriKlasoru korumalı klasörü oluşturur; varsa bize ait olduğunu doğrular ve
// izinlerini yeniden yazar. ProgramData'da klasörü önceden bir başkası açmış
// olabilir: o zaman içindekilere güvenilmez ve kurulum durur.
func veriKlasoru(yol string) error {
	sd, err := windows.SecurityDescriptorFromString(veriIzni)
	if err != nil {
		return err
	}
	ad, err := windows.UTF16PtrFromString(yol)
	if err != nil {
		return err
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	err = windows.CreateDirectory(ad, &sa)
	if err == nil {
		return nil
	}
	if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return fmt.Errorf("veri klasörü oluşturulamadı: %w", err)
	}
	h, err := klasorAc(yol)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if err := windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		return fmt.Errorf("veri klasörünün izinleri yazılamadı: %w", err)
	}
	return nil
}

// klasorAc klasörü bağlantı izlemeden açar; bağlantı noktasını ve sahibi
// SYSTEM, yöneticiler ya da TrustedInstaller olmayan klasörü reddeder.
func klasorAc(yol string) (windows.Handle, error) {
	ad, err := windows.UTF16PtrFromString(yol)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(ad, windows.READ_CONTROL|windows.WRITE_DAC|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, fmt.Errorf("%s açılamadı: %w", yol, err)
	}
	if err := klasorDenetle(h); err != nil {
		windows.CloseHandle(h)
		return 0, fmt.Errorf("%s: %w; klasörü silip yeniden dene", yol, err)
	}
	return h, nil
}

func klasorDenetle(h windows.Handle) error {
	var b windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &b); err != nil {
		return err
	}
	if b.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("klasör başka yere giden bir bağlantı")
	}
	if b.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return errors.New("klasör değil")
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	sahip, _, err := sd.Owner()
	if err != nil || !guvenilir(sahip) {
		return errors.New("klasörün sahibi yönetici değil; kurulumdan önce başkası hazırlamış olabilir")
	}
	return nil
}

const trustedInstaller = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"

func guvenilir(s *windows.SID) bool {
	return s != nil && (s.IsWellKnown(windows.WinLocalSystemSid) || s.IsWellKnown(windows.WinBuiltinAdministratorsSid) || s.String() == trustedInstaller)
}
