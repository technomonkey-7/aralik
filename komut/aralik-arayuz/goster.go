package main

import (
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"aralik/internal/arayuz"
)

// hazir bir pencerenin sayfası ilk kez yüklenince açılan kapıdır. WebView2
// hazır değilken pencereyi göstermek ya da rengini değiştirmek Wails'i
// düşürüyor; tarayıcı verisi olmayan ilk açılışta hep öyle oluyordu.
type hazir struct {
	bir sync.Once
	c   chan struct{}
}

func yeniHazir() *hazir { return &hazir{c: make(chan struct{})} }

func (h *hazir) tamam() { h.bir.Do(func() { close(h.c) }) }

func (h *hazir) bekle(sure time.Duration) bool {
	select {
	case <-h.c:
		return true
	case <-time.After(sure):
		select { // ikisi birden hazırsa
		case <-h.c:
			return true
		default:
			return false
		}
	}
}

// acilisSuresi WebView2'nin ilk açılışına tanınan süredir (yavaş disk).
const acilisSuresi = time.Minute

var dwmOznitelik = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

// perdele pencereyi ekranda göstermeden açık tutar (DWMWA_CLOAK).
func perdele(w *application.WebviewWindow, ort bool) {
	var v uint32
	if ort {
		v = 1
	}
	if h := w.NativeWindow(); h != nil {
		_, _, _ = dwmOznitelik.Call(uintptr(h), 13, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
	}
}

// perdeli pencereyi ac ile açar ama ilk karesi çizilene kadar göstermez:
// yeni açılan pencere bir kare boyunca beyaz görünüyordu. Ana kolda
// çağrılmaz (bekler).
func perdeli(w *application.WebviewWindow, ac func()) {
	perdele(w, true)
	defer perdele(w, false)
	ac()
	time.Sleep(20 * time.Millisecond)
}

// tikAcar simgeye basınca panelin açılıp açılmayacağıdır. Panel açıkken
// simgeye basmak önce odağı aldırır ve paneli gizler, tık ondan sonra gelir;
// o tık paneli yeniden açmamalı.
func tikAcar(gorunur bool, odakGideliden time.Duration) bool {
	return !gorunur && odakGideliden > 250*time.Millisecond
}

// paneliAc paneli simgenin yanında açar; simge daha kurulmadıysa bir şey
// yapmaz. Boy her açılışta yeniden verilir: Wails gizli pencerenin eski
// ekrandaki boyunu koruyor, monitör değişince panel ölçeğe uymuyordu.
func (h *Hizmet) paneliAc() {
	t := h.tepsi.Load()
	if t == nil || !h.panelHazir.bekle(acilisSuresi) {
		return
	}
	if h.panel.IsVisible() {
		h.panel.Focus()
		return
	}
	h.tazele()
	err := t.t.PositionWindow(h.panel, panelBosluk) // önce simgenin ekranına
	h.panel.SetSize(panelGenislik, panelYukseklik)
	if err != nil {
		h.paneliKoseyeKoy()
	}
	perdeli(h.panel, t.t.ShowWindow)
}

// paneliKoseyeKoy simgenin yeri bilinmiyorken paneli saatin köşesine koyar.
func (h *Hizmet) paneliKoseyeKoy() {
	s := h.app.Screen.GetPrimary()
	if s == nil {
		return
	}
	x, y := arayuz.PanelYeri(dikdortgen(s.Bounds), dikdortgen(s.WorkArea), panelGenislik, panelYukseklik, panelBosluk)
	h.panel.SetPosition(x, y)
}

func dikdortgen(r application.Rect) arayuz.PencereYeri {
	return arayuz.PencereYeri{X: r.X, Y: r.Y, Genislik: r.Width, Yukseklik: r.Height}
}

// simgeyeBas sol tıktır: panel kapalıysa açar, açıksa kapatır.
func (h *Hizmet) simgeyeBas() {
	gorunur := h.panel.IsVisible()
	if tikAcar(gorunur, time.Since(time.UnixMilli(h.odakGitti.Load()))) {
		h.paneliAc()
	} else if gorunur {
		h.panel.Hide()
	}
}

// pencereyiAc tam pencereyi son yerinde, bugünkü ekranlara sığdırıp açar.
func (h *Hizmet) pencereyiAc() {
	if !h.pencereHazir.bekle(acilisSuresi) {
		return
	}
	h.tazele()
	if h.pencere.IsVisible() || h.pencere.IsMaximised() || h.pencere.IsMinimised() {
		h.pencere.Show()
		h.pencere.Focus()
		return
	}
	y := arayuz.PencereAcilisi(h.Ayar().Pencere, calismaAlanlari(h.app))
	h.pencere.SetBounds(application.Rect{X: y.X, Y: y.Y, Width: y.Genislik, Height: y.Yukseklik})
	perdeli(h.pencere, func() { h.pencere.Show() })
	h.pencere.Focus()
}

// calismaAlanlari ekranların görev çubuğu dışındaki alanlarıdır, ilki birincil.
func calismaAlanlari(app *application.App) []arayuz.PencereYeri {
	var l []arayuz.PencereYeri
	for _, s := range app.Screen.GetAll() {
		a := dikdortgen(s.WorkArea)
		if s.IsPrimary {
			l = append([]arayuz.PencereYeri{a}, l...)
		} else {
			l = append(l, a)
		}
	}
	return l
}

// koyuWindows Windows uygulama temasının koyu olup olmadığıdır.
func koyuWindows() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && v == 0
}

func zeminRengi(tema string) application.RGBA {
	z := arayuz.Zemin(tema, koyuWindows())
	return application.NewRGB(z[0], z[1], z[2])
}

// zeminiYenile iki pencerenin zeminini temaya uydurur.
func (h *Hizmet) zeminiYenile() {
	r := zeminRengi(h.Ayar().Tema)
	if h.panelHazir.bekle(0) {
		h.panel.SetBackgroundColour(r)
	}
	if h.pencereHazir.bekle(0) {
		h.pencere.SetBackgroundColour(r)
	}
}
