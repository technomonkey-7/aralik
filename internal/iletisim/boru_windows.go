package iletisim

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

const (
	kanal = `\\.\pipe\Aralik`
	// erisim istemcinin hakkıdır: oku ve yaz. FILE_CREATE_PIPE_INSTANCE (0x4)
	// yoktur; kullanıcı aynı adla ikinci kanal açıp servisi taklit edemez.
	erisim = 0x12018b
	enCok  = 8 // aynı anda konuşulan istemci
	// cevapSuresi teşhis gibi uzun işlemleri de kapsar.
	cevapSuresi = 90 * time.Second
)

// sessizlik isteğini yollamayan istemciye tanınan süredir.
var sessizlik = 10 * time.Second

// izinler kanalın güvenlik tanımıdır: ağdan erişim yasak, SYSTEM her şeyi
// yapar, kurulumu yapan kullanıcı yalnız konuşur.
func izinler(sahipSID string) string {
	if !sidGecerli(sahipSID) {
		return "geçersiz SID"
	}
	return fmt.Sprintf("O:SYG:SYD:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;%#x;;;%s)", erisim, sahipSID)
}

// Sun kanalı açar ve ctx bitene kadar istekleri isle'ye verir. İsteklerin
// biçimi ve alan adları isle'ye gelmeden denetlenir.
func Sun(ctx context.Context, sahipSID string, isle func(context.Context, Istek) Cevap) error {
	return sun(ctx, kanal, izinler(sahipSID), isle, nil)
}

func sun(ctx context.Context, yol, izin string, isle func(context.Context, Istek) Cevap, hazir func()) error {
	l, err := winio.ListenPipe(yol, &winio.PipeConfig{SecurityDescriptor: izin})
	if err != nil {
		return fmt.Errorf("kanal açılamadı: %w", err)
	}
	dur := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer dur()
	defer l.Close()
	if hazir != nil {
		hazir()
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	yer := make(chan struct{}, enCok)
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("kanal: %w", err)
		}
		select {
		case yer <- struct{}{}:
		default:
			_ = c.Close()
			continue
		}
		wg.Go(func() {
			defer func() { <-yer }()
			konus(ctx, c, isle)
		})
	}
}

func konus(ctx context.Context, c net.Conn, isle func(context.Context, Istek) Cevap) {
	defer c.Close()
	dur := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer dur()
	_ = c.SetDeadline(time.Now().Add(sessizlik))
	var i Istek
	err := satirOku(c, istekEnFazla, &i)
	if err == nil {
		err = denetle(i)
	}
	cevap := Cevap{}
	if err != nil {
		cevap.Hata = err.Error()
	} else {
		ictx, iptal := context.WithTimeout(ctx, cevapSuresi)
		cevap = isle(ictx, i)
		iptal()
	}
	_ = c.SetDeadline(time.Now().Add(sessizlik))
	if satirYaz(c, cevap) == nil {
		// İstemci okumadan kapatılırsa kanaldaki cevap kaybolur: kapatmasını bekle.
		_, _ = c.Read(make([]byte, 1))
	}
}

// Sor servise tek bir istek yollar. Kanal yoksa ErrServisYok döner.
func Sor(ctx context.Context, i Istek) (Cevap, error) {
	return sor(ctx, kanal, sistemMi, i)
}

func sor(ctx context.Context, yol string, sahip func(*windows.SID) bool, i Istek) (Cevap, error) {
	bctx, iptal := context.WithTimeout(ctx, 5*time.Second)
	c, err := winio.DialPipeAccess(bctx, yol, erisim)
	iptal()
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return Cevap{}, ErrServisYok
	}
	if err != nil {
		return Cevap{}, fmt.Errorf("servise bağlanılamadı: %w", err)
	}
	defer c.Close()
	dur := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer dur()
	if err := sahipDenetle(c, sahip); err != nil {
		return Cevap{}, err
	}
	_ = c.SetDeadline(time.Now().Add(cevapSuresi + sessizlik))
	if err := satirYaz(c, i); err != nil {
		return Cevap{}, fmt.Errorf("istek yollanamadı: %w", err)
	}
	var cevap Cevap
	if err := satirOku(c, cevapEnFazla, &cevap); err != nil {
		return Cevap{}, fmt.Errorf("servis cevap vermedi: %w", err)
	}
	return cevap, nil
}

// sahipDenetle kanalı gerçekten servisin açtığını doğrular: servis
// çalışmıyorken başka bir program aynı adla kanal açmış olabilir.
func sahipDenetle(c net.Conn, sahip func(*windows.SID) bool) error {
	h, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return errors.New("kanalın sahibi okunamadı")
	}
	sd, err := windows.GetSecurityInfo(windows.Handle(h.Fd()), windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("kanalın sahibi okunamadı: %w", err)
	}
	sid, _, err := sd.Owner()
	if err != nil || !sahip(sid) {
		return errors.New("kanalı Aralık servisi açmamış; istek yollanmadı")
	}
	return nil
}

func sistemMi(s *windows.SID) bool { return s != nil && s.IsWellKnown(windows.WinLocalSystemSid) }
