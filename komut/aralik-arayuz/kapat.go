package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// kapatAdi çalışan arayüzün dinlediği kapatma isteğidir (oturuma özel).
const kapatAdi = `Local\aralik.arayuz.kapat`

// kapatIzni: arayüzü açan kullanıcı, yöneticiler (kurulum sihirbazı) ve SYSTEM.
const kapatIzni = "D:(A;;GA;;;OW)(A;;GA;;;BA)(A;;GA;;;SY)"

// kapatDinle istek gelince kapat'ı bir kez çağırır. birak dinlemeyi bitirir.
func kapatDinle(ad string, kapat func()) (birak func(), err error) {
	sd, err := windows.SecurityDescriptorFromString(kapatIzni)
	if err != nil {
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(ad)
	if err != nil {
		return nil, err
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	olay, err := windows.CreateEvent(&sa, 1, 0, p)
	if err != nil {
		return nil, err
	}
	bitti, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(olay)
		return nil, err
	}
	go func() {
		n, err := windows.WaitForMultipleObjects([]windows.Handle{olay, bitti}, false, windows.INFINITE)
		_ = windows.CloseHandle(olay)
		_ = windows.CloseHandle(bitti)
		if err == nil && n == windows.WAIT_OBJECT_0 {
			kapat()
		}
	}()
	return func() { _ = windows.SetEvent(bitti) }, nil
}

// kapatIste çalışan arayüze kapanmasını söyler; dinleyen yoksa false.
func kapatIste(ad string) bool {
	p, err := windows.UTF16PtrFromString(ad)
	if err != nil {
		return false
	}
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, p)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	return windows.SetEvent(h) == nil
}

// kapatVeBekle "--kapat"tır. 0: kapandı · 1: çalışan arayüz yok ya da eski
// sürüm (istek dinlemiyor) · 2: süresinde kapanmadı.
func kapatVeBekle() int {
	if !kapatIste(kapatAdi) {
		return 1
	}
	son := time.Now().Add(8 * time.Second)
	for baskaArayuzVar() {
		if time.Now().After(son) {
			return 2
		}
		time.Sleep(100 * time.Millisecond)
	}
	return 0
}

// baskaArayuzVar bu oturumda bu programın başka bir kopyası çalışıyor mu.
func baskaArayuzVar() bool {
	ben, err := os.Executable()
	if err != nil {
		return false
	}
	var oturum uint32
	_ = windows.ProcessIdToSessionId(uint32(os.Getpid()), &oturum)
	s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(s)
	p := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(s, &p); err == nil; err = windows.Process32Next(s, &p) {
		var o uint32
		if p.ProcessID != uint32(os.Getpid()) && strings.EqualFold(windows.UTF16ToString(p.ExeFile[:]), filepath.Base(ben)) &&
			windows.ProcessIdToSessionId(p.ProcessID, &o) == nil && o == oturum {
			return true
		}
	}
	return false
}
