package servis

import (
	"os"
	"strings"
	"sync"
	"time"
)

// gunluk motorun kısa olay günlüğüdür. Site adı ve IP yazılmaz (bunu çağıranlar
// sağlar). Boyu enCok'u aşınca bir önceki dosya atılır.
type gunluk struct {
	yol   string
	enCok int64
	mu    sync.Mutex
}

func damga() string { return time.Now().Format("02.01.2006 15:04:05 ") }

func (g *gunluk) Yaz(s string) { g.ekle(damga() + s + "\n") }

func (g *gunluk) ekle(satirlar string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if b, err := os.Stat(g.yol); err == nil && b.Size() > g.enCok {
		_ = os.Rename(g.yol, g.yol+".eski")
	}
	f, err := os.OpenFile(g.yol, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(satirlar)
}

// arkaGunluk satırları bekletmeden alır, arka planda toplu yazar: çağıranlar
// programların bağlantılarını taşıyan işlerdir. Kuyruk doluysa satır atılır.
type arkaGunluk struct {
	g      gunluk
	kuyruk chan any // damgalı satır (string) ya da sırası gelince çağrılacak func()
}

// arkaGunlukAc yazıcıyı başlatır; süreç boyunca yaşar.
func arkaGunlukAc(yol string, enCok int64) *arkaGunluk {
	a := &arkaGunluk{g: gunluk{yol: yol, enCok: enCok}, kuyruk: make(chan any, 1024)}
	go a.yazici()
	return a
}

func (a *arkaGunluk) yazici() {
	var b strings.Builder
	bosalt := func() {
		if b.Len() > 0 {
			a.g.ekle(b.String())
			b.Reset()
		}
	}
	for x := range a.kuyruk {
		switch x := x.(type) {
		case string:
			b.WriteString(x)
		case func():
			bosalt()
			x()
		}
		if len(a.kuyruk) == 0 {
			bosalt()
		}
	}
}

// Yaz satırı kuyruğa koyar.
func (a *arkaGunluk) Yaz(s string) {
	select {
	case a.kuyruk <- damga() + strings.ReplaceAll(s, "\n", " ") + "\n":
	default:
	}
}

// sirada f'yi kuyruktakilerden sonra çalıştırır ve bitmesini en çok 2 sn bekler.
func (a *arkaGunluk) sirada(f func()) {
	zaman := time.After(2 * time.Second)
	bitti := make(chan struct{})
	select {
	case a.kuyruk <- func() { f(); close(bitti) }:
	case <-zaman:
		return
	}
	select {
	case <-bitti:
	case <-zaman:
	}
}

// Bekle şimdiye kadarki satırların diske yazılmasını bekler.
func (a *arkaGunluk) Bekle() { a.sirada(func() {}) }

// Sil kaydı ve bir öncekini siler.
func (a *arkaGunluk) Sil() {
	a.sirada(func() {
		_ = os.Remove(a.g.yol)
		_ = os.Remove(a.g.yol + ".eski")
	})
}
