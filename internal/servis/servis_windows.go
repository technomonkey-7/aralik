package servis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"aralik/internal/ag"
	"aralik/internal/iletisim"
	"aralik/internal/islem"
	"aralik/internal/motor"
	"aralik/internal/rota"
	"aralik/internal/yakala"

	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
)

// KartAc sanal kartı açan işlevdir (kart.Ac).
type KartAc func(context.Context, yakala.KartAyari) (yakala.KartUcu, error)

// Calistir servis yöneticisinin başlattığı süreçte motoru ve kanalı çalıştırır.
func Calistir(sahipSID, surum string, kartAc KartAc) error {
	veri, err := veriYolu()
	if err != nil {
		return err
	}
	if err := veriKlasoru(veri); err != nil {
		return err
	}
	g := &gunluk{yol: filepath.Join(veri, gunlukDosyasi), enCok: 1 << 20}
	ayrinti := arkaGunlukAc(filepath.Join(veri, ayrintiDosyasi), 2<<20)
	cokme := filepath.Join(veri, cokmeDosyasi)
	if b, err := os.Stat(cokme); err == nil && b.Size() > 0 { // servis çökmeden hemen sonra yeniden başlar: kayıt kaybolmasın
		_ = os.Rename(cokme, cokme+".eski")
	}
	if f, err := os.OpenFile(cokme, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close()
	}
	var bir sync.Once
	m, err := motor.Yeni(motor.Ayar{
		VeriYolu: filepath.Join(veri, hafizaDosyasi),
		Surum:    surum,
		KartAc: func(ctx context.Context, a yakala.KartAyari) (yakala.KartUcu, error) {
			k, err := kartAc(ctx, a)
			if err == nil {
				bir.Do(func() {
					if err := yetkileriBirak(); err != nil {
						g.Yaz("ayrıcalıklar bırakılamadı: " + err.Error())
					}
				})
			}
			return k, err
		},
		VPN:        ag.BaskaVPN,
		Fiziksel:   ag.Fiziksel,
		KartBagli:  ag.KartBagli,
		KartOzeti:  ag.KartOzeti,
		WindowsSor: ag.WindowsSor,
		Rota:       rota.WindowsTablo,
		AgIzle:     ag.Izle,
		AcilisNo:   acilisNo,
		Gunluk:     g.Yaz,
		Ayrinti:    ayrinti.Yaz,
	})
	if err != nil {
		g.Yaz("motor kurulamadı: " + err.Error())
		return err
	}
	g.Yaz("servis başlıyor, sürüm " + surum)
	h := &hizmet{m: m, sahip: sahipSID, g: g, ayrinti: ayrinti}
	return errors.Join(svc.Run(Ad, h), h.hata)
}

// acilisNo Windows'un her açılışta artırdığı sayıdır; okunamazsa 0.
func acilisNo() uint32 {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management\PrefetchParameters`, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer k.Close()
	v, _, _ := k.GetIntegerValue("BootId")
	return uint32(v)
}

type hizmet struct {
	m     *motor.Motor
	sahip string
	g     *gunluk
	hata  error

	ayrinti *arkaGunluk
}

// resumeAutomatic bilgisayar uykudan uyanınca gelen güç olayıdır (PBT_APMRESUMEAUTOMATIC).
const resumeAutomatic = 0x12

func (h *hizmet) Execute(_ []string, istek <-chan svc.ChangeRequest, durum chan<- svc.Status) (bool, uint32) {
	durum <- svc.Status{State: svc.StartPending}
	ctx, iptal := context.WithCancel(context.Background())
	defer iptal()
	motorBitti := make(chan error, 1)
	go func() { motorBitti <- h.m.Calistir(ctx) }()
	go h.kanal(ctx)
	durum <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPowerEvent}
	for {
		select {
		case r := <-istek:
			switch r.Cmd {
			case svc.Interrogate:
				durum <- r.CurrentStatus
			case svc.PowerEvent:
				if r.EventType == resumeAutomatic {
					h.m.AgDegisti()
				}
			case svc.Stop, svc.Shutdown:
				durum <- svc.Status{State: svc.StopPending, WaitHint: 10000}
				iptal()
				if err := <-motorBitti; err != nil {
					h.g.Yaz("kapanırken: " + err.Error())
				}
				h.g.Yaz("servis durdu")
				return false, 0
			}
		case h.hata = <-motorBitti:
			h.g.Yaz(fmt.Sprintf("motor durdu: %v", h.hata))
			return true, 1
		}
	}
}

// kanal komut kanalını açık tutar. Aynı adı başka bir program kapmışsa ya da
// kanal bozulursa yeniden dener; o sırada siteler açılmaya devam eder.
func (h *hizmet) kanal(ctx context.Context) {
	son := ""
	for ctx.Err() == nil {
		err := iletisim.Sun(ctx, h.sahip, h.isle)
		if ctx.Err() != nil {
			return
		}
		if s := fmt.Sprint(err); s != son {
			h.g.Yaz("komut kanalı açılamadı, yeniden denenecek: " + s)
			son = s
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
}

func (h *hizmet) isle(ctx context.Context, i iletisim.Istek) iletisim.Cevap {
	var err error
	switch i.Is {
	case "durum":
	case "duraklat":
		err = h.m.Duraklat()
	case "surdur":
		err = h.m.Surdur()
	case "oturum-acildi":
		err = h.m.OturumAcildi()
	case "tani-dosyasi":
		return iletisim.Cevap{Tamam: true, Metin: h.tani(i.Ad == "siteler").metin()}
	case "hat-testi":
		return hatCevabi(h.m.HatTesti(ctx))
	default:
		c := islem.Yap(ctx, h.m.Beyin(), i)
		h.m.Degisti()
		if i.Is == "unut" && i.Ad == "-hepsi" && c.Tamam {
			h.ayrinti.Sil()
		}
		if i.Is == "liste" {
			sonEkle(&c, h.m.SonKullanim())
		}
		if i.Is == "iptv" {
			yayinEkle(&c, h.m.Yayinlar())
		}
		return c
	}
	d := h.m.Durum()
	c := iletisim.Cevap{Tamam: err == nil, Satirlar: d.Ozet(), Durum: &d}
	if err != nil {
		c.Hata = err.Error()
	}
	return c
}

// tani tanı dosyasının bilgilerini toplar.
func (h *hizmet) tani(adlar bool) tani {
	h.ayrinti.Bekle()
	b := h.m.Beyin()
	an, test := h.m.SonHatTesti()
	return tani{
		durum: h.m.Durum(), sistem: sistemBilgisi(), hat: hatBilgisi(), sayac: h.m.Sayaclar(),
		testAn: an, test: test, siteler: b.D.SitelerHepsi(b.Ag()), yayinlar: b.D.Yayinlar(),
		klasor: filepath.Dir(h.g.yol), adlar: adlar,
	}
}
