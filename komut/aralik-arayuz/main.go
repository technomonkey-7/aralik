// Komut aralik-arayuz saatin yanındaki simge, panel ve tam penceredir.
// Yetkisiz çalışır; motorla yalnız \\.\pipe\Aralik üzerinden konuşur ve
// ağa çıkmaz (ekran yalnız programın içindeki dosyaları yükler).
//
// Windows oturumu açılınca "--oturum" ile başlar ve görünmez; Başlat
// menüsünden ya da ikinci kez açılınca panel görünür. Kurulum, güncellemeden
// sonra "--oturum --gizli" ile açar: görünmez ama oturum yeni açılmış sayılmaz
// (eski sürümler "--gizli"yi bilmez).
package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"aralik/internal/arayuz"
)

//go:embed all:frontend/dist
var dosyalar embed.FS

// Ölçüler (belge bölüm 5).
const (
	panelGenislik  = 340
	panelYukseklik = 450 // taslaktaki panelin ölçülen yüksekliği
	panelBosluk    = 8
	pencereEnAzG   = 860
	pencereEnAzY   = 560
)

// windowsDili Windows'un görüntü dilleri ve bölge ayarından ilk açılışın dilidir.
func windowsDili() string {
	l, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	bolge := ""
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\International`, registry.QUERY_VALUE); err == nil {
		bolge, _, _ = k.GetStringValue("LocaleName")
		k.Close()
	}
	return arayuz.IlkDil(l, bolge)
}

// acilisTuru programın nasıl açıldığını söyler: oturum, Windows oturumu yeni
// açıldı; gizli, panel görünmemeli.
func acilisTuru(args []string) (oturum, gizli bool) {
	guncelleme := slices.Contains(args, "--gizli")
	oturum = slices.Contains(args, "--oturum") && !guncelleme
	return oturum, oturum || guncelleme
}

func main() {
	if slices.Contains(os.Args[1:], "--kapat") { // kurulum sihirbazı çağırır
		os.Exit(kapatVeBekle())
	}
	icerik, err := fs.Sub(dosyalar, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	ayarKlasoru, _ := os.UserConfigDir()
	yerelKlasor, _ := os.UserCacheDir()
	h := &Hizmet{panelHazir: yeniHazir(), pencereHazir: yeniHazir(), kanal: arayuz.Kanal{}, servis: arayuz.WindowsServis{}, ayarYolu: filepath.Join(ayarKlasoru, "Aralik", "arayuz.json")}
	h.y = &arayuz.Yoklayici{Kanal: h.kanal}
	h.ayar = arayuz.AyarOku(h.ayarYolu, windowsDili())
	h.cikis = &arayuz.Cikis{Servis: h.servis, Kapat: h.kapan}
	oturum, gizli := acilisTuru(os.Args)

	app := application.New(application.Options{
		Name:        "Aralık",
		Description: "Engelli siteleri açar",
		Services:    []application.Service{application.NewService(h)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(icerik)},
		Windows: application.WindowsOptions{
			WebviewUserDataPath:   filepath.Join(yerelKlasor, "Aralik", "arayuz"),
			AdditionalBrowserArgs: tarayiciArgs(),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "aralik.arayuz",
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				oturum, gizli := acilisTuru(d.Args)
				if oturum { // kullanıcı paneli Windows'un açılış kaydından önce açmış
					go func() { _ = h.y.Basla(context.Background(), h.servis, true) }()
				}
				if !gizli {
					h.paneliAc()
				}
			},
		},
	})
	h.app = app
	h.yay = func(olay string, veri ...any) { app.Event.Emit(olay, veri...) }
	h.yerSor, h.taniBitti = h.kayitYeri, h.sonucuGoster
	h.panel = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "panel", Title: "Aralık", URL: "/?gorunum=panel",
		Width: panelGenislik, Height: panelYukseklik, DisableResize: true,
		Frameless: true, AlwaysOnTop: true, Hidden: true, HideOnFocusLost: true,
		BackgroundColour: zeminRengi(h.ayar.Tema),
		Windows:          application.WindowsWindow{HiddenOnTaskbar: true},
	})
	h.panel.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { h.odakGitti.Store(time.Now().UnixMilli()) })
	h.pencere = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "pencere", Title: "Aralık", URL: "/?gorunum=pencere",
		Width: arayuz.PencereGenislik, Height: arayuz.PencereYukseklik, MinWidth: pencereEnAzG, MinHeight: pencereEnAzY,
		Frameless: true, Hidden: true,
		BackgroundColour: zeminRengi(h.ayar.Tema),
	}) // yeri her açılışta pencereyiAc verir
	h.panel.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) { h.panelHazir.tamam() })
	h.pencere.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) { h.pencereHazir.tamam() })
	h.pencere.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) { go h.tazele() }) // uzun süre açık kalabilir
	// Pencereyi kapatmak yalnız gizler; Aralık çalışmaya devam eder.
	h.pencere.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		h.pencereYeriniSakla()
		h.pencere.Hide()
	})
	app.Event.OnApplicationEvent(events.Common.ThemeChanged, func(*application.ApplicationEvent) { h.zeminiYenile() })
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		ctx := context.Background()
		t := yeniTepsi(app, h)
		t.guncelle(h.y.Ekran(), h.Ayar().Dil)
		h.tepsi.Store(t)
		go h.y.Dongu(ctx, h.gorunur, func(e arayuz.Ekran) {
			app.Event.Emit("ekran", e)
			t.guncelle(e, h.Ayar().Dil)
		}, func() { app.Event.Emit("siteler") })
		go func() { _ = h.y.Basla(ctx, h.servis, oturum) }()
		if !gizli || !h.ayar.IlkAcilis {
			h.paneliAc()
			h.ilkAcilisiYaz()
		}
	})
	// Motor çalışmaya devam eder; yalnız simge ve pencereler kapanır.
	if birak, err := kapatDinle(kapatAdi, app.Quit); err == nil {
		defer birak()
	}
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// olculen pencerenin yerini ve halini söyleyen kısmıdır.
type olculen interface {
	Position() (int, int)
	Size() (int, int)
	IsMaximised() bool
	IsMinimised() bool
}

// pencereYeri saklanacak yerdir; büyütülmüş ya da küçültülmüşken nil: o ölçü
// pencerenin kendi ölçüsü değil, saklanırsa sonraki açılış bozuk olur.
func pencereYeri(p olculen) *arayuz.PencereYeri {
	if p.IsMaximised() || p.IsMinimised() {
		return nil
	}
	x, y := p.Position()
	g, yk := p.Size()
	return &arayuz.PencereYeri{X: x, Y: y, Genislik: g, Yukseklik: yk}
}

func (h *Hizmet) pencereYeriniSakla() {
	yer := pencereYeri(h.pencere)
	if yer == nil {
		return
	}
	h.mu.Lock()
	h.ayar.Pencere = yer
	a := h.ayar
	h.mu.Unlock()
	_ = arayuz.AyarYaz(h.ayarYolu, a)
}

func (h *Hizmet) ilkAcilisiYaz() {
	h.mu.Lock()
	if h.ayar.IlkAcilis {
		h.mu.Unlock()
		return
	}
	h.ayar.IlkAcilis = true
	a := h.ayar
	h.mu.Unlock()
	_ = arayuz.AyarYaz(h.ayarYolu, a)
}
