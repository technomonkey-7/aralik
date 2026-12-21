package main

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"aralik/internal/arayuz"
)

// tepsi saatin yanındaki simge ve sağ tık menüsüdür.
type tepsi struct {
	t                                 *application.SystemTray
	menu                              *application.Menu
	acKapat, tamPencere, ayarlar, cik *application.MenuItem

	mu  sync.Mutex
	hal string
	yaz sync.Mutex // guncelle yoklama döngüsünden ve ayar değişince çağrılır
}

// yeniTepsi simgeyi kurar; yalnız program başladıktan sonra çağrılır. Wails
// daha önce kurulan simgeyi ayrı bir kolda başlatıyor ve o sırada değişen
// resmi ilk resimle eziyordu: 80 açılışın 8'inde Aralık açıkken simge kapalı
// kalıyordu. Çalışan programda New simge hazır olunca döner. Bu yüzden tık
// işleri de burada elle bağlanır (Wails onları yalnız öbür yolda bağlıyor).
func yeniTepsi(app *application.App, h *Hizmet) *tepsi {
	t := &tepsi{t: app.SystemTray.New(), menu: app.Menu.New()}
	t.acKapat = t.menu.Add("").OnClick(func(*application.Context) {
		t.mu.Lock()
		hal := t.hal
		t.mu.Unlock()
		if hal == "kapali" || hal == "servis-yok" || hal == "izin-yok" {
			go h.Ac()
		} else {
			go h.Kapat()
		}
	})
	t.tamPencere = t.menu.Add("").OnClick(func(*application.Context) { h.TamPencere("") })
	t.ayarlar = t.menu.Add("").OnClick(func(*application.Context) {
		h.paneliAc()
		app.Event.Emit("git", "ayarlar")
	})
	t.menu.AddSeparator()
	t.cik = t.menu.Add("").OnClick(func(*application.Context) { go h.Cik() })
	t.t.SetMenu(t.menu)
	t.t.AttachWindow(h.panel).WindowOffset(panelBosluk)
	t.t.OnClick(func() { go h.simgeyeBas() }) // perde beklerken ana kol durmasın
	t.t.OnRightClick(t.t.ShowMenu)
	return t
}

// guncelle simgeyi, ipucunu ve menü yazılarını duruma ve dile göre yazar.
// İpucu simgeden sonra yazılır: Wails'te simge değişince ipucu kaybolabiliyor.
func (t *tepsi) guncelle(e arayuz.Ekran, dil string) {
	t.yaz.Lock()
	defer t.yaz.Unlock()
	t.mu.Lock()
	t.hal = e.Hal
	t.mu.Unlock()
	h := arayuz.SimgeHali(e.Hal)
	t.t.SetIcon(arayuz.Simge(h, true))
	t.t.SetDarkModeIcon(arayuz.Simge(h, false))
	t.t.SetTooltip(arayuz.Ipucu(e, dil))
	m := arayuz.Menu(e.Hal, dil)
	t.acKapat.SetLabel(m.AcKapat)
	t.tamPencere.SetLabel(m.TamPencere)
	t.ayarlar.SetLabel(m.Ayarlar)
	t.cik.SetLabel(m.Cik)
	t.menu.Update()
}
