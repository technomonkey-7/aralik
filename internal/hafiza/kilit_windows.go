package hafiza

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// kilitBekleme başka bir sürecin yazmasını en çok bekleme süresidir.
const kilitBekleme = 5 * time.Second

// kilitle süreçler arası yazma kilidini alır. Kilidi tutan süreç ölürse
// Windows kilidi kendisi bırakır; geride kalan boş dosya zararsızdır.
func kilitle(yol string) (birak func(), err error) {
	f, err := os.OpenFile(yol, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	h := windows.Handle(f.Fd())
	for son := time.Now().Add(kilitBekleme); ; time.Sleep(10 * time.Millisecond) {
		err = windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
		if err == nil {
			return func() {
				_ = windows.UnlockFileEx(h, 0, 1, 0, &windows.Overlapped{})
				_ = f.Close()
			}, nil
		}
		if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) || time.Now().After(son) {
			_ = f.Close()
			return nil, err
		}
	}
}
