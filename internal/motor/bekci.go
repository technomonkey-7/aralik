package motor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime/pprof"
	"time"

	"aralik/internal/ag"
	"aralik/internal/dns"
	"aralik/internal/yakala"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	bekciAraligi = 5 * time.Second
	bekciSuresi  = 2 * time.Second
	bekciEsigi   = 3
	// yolKapatir bağlantı yolu hatalarının motoru kapatıp kapatmayacağıdır.
	// Gerçek kartta uyku, uyanma ve ağ değişiminde gözlenene kadar kapalı.
	yolKapatir = false
)

// bekciKarari cevapsız kalan bir yoklamanın ne anlama geldiğidir.
type bekciKarari int

const (
	motorSusuyor bekciKarari = iota // kart yerinde, soru gidiyor, cevap yok: motor takılmış
	agYok                           // ağın kendisi de yok (uyku, ağ değişimi): yapılacak bir şey yok
	kartKesik                       // ağ çalışıyor ama Windows motorun kartını kesmiş
)

// bekci kartın DNS'ini düzenli sorar. Kart açıkken konan kural DNS'i yalnız
// karttan geçirir; motor takılırsa ya da kart kesilirse hiçbir program ad
// çözemez. Art arda bekciEsigi kez motorSusuyor: cik, süreç bitince kart kalkar
// ve internet normale döner. Art arda bekciEsigi kez kartKesik: yenile.
func bekci(ctx context.Context, aralik time.Duration, sor func(context.Context) error, karar func(context.Context, error) bekciKarari, cik, yenile func()) {
	kacan, son := 0, agYok
	zaman := time.NewTicker(aralik)
	defer zaman.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-zaman.C:
		}
		err := sor(ctx)
		if ctx.Err() != nil {
			return
		}
		k := motorSusuyor
		if err == nil {
			k = agYok
		} else if karar != nil {
			k = karar(ctx, err)
		}
		if k != son {
			kacan, son = 0, k
		}
		if k == agYok {
			continue
		}
		if kacan++; kacan == bekciEsigi {
			if k == kartKesik {
				yenile()
			} else {
				cik()
			}
			return
		}
	}
}

// kartiSor kartın DNS'ine, sıradan bir program gibi (karta bağlanmamış
// soketle) kimseye iletilmeyen bekçi adını sorar.
func kartiSor(ctx context.Context, adres string) error {
	ctx, iptal := context.WithTimeout(ctx, bekciSuresi)
	defer iptal()
	c, err := (&net.Dialer{}).DialContext(ctx, "udp", adres)
	if err != nil {
		return err
	}
	defer c.Close()
	son, _ := ctx.Deadline()
	_ = c.SetDeadline(son)
	q, err := (&dnsmessage.Message{
		Header:    dnsmessage.Header{ID: uint16(time.Now().UnixNano()), RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(dns.Bekci + "."), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}},
	}).Pack()
	if err != nil {
		return err
	}
	if _, err := c.Write(q); err != nil {
		return err
	}
	b := make([]byte, 512)
	n, err := c.Read(b)
	if err != nil {
		return err
	}
	if n < 3 || b[0] != q[0] || b[1] != q[1] || b[2]&0x80 == 0 {
		return errors.New("beklenmeyen cevap")
	}
	return nil
}

// yoluSor sahte aralıktaki bekçi adresine bağlanır ve bekçi cevabını bekler:
// bağlantı engelli bir sitenin bağlantısıyla aynı yoldan geçer. Bağlantılar
// takılmışsa DNS cevap verse bile hata döner.
func yoluSor(ctx context.Context, adres string) error {
	ctx, iptal := context.WithTimeout(ctx, bekciSuresi)
	defer iptal()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", adres)
	if err != nil {
		return err
	}
	defer c.Close()
	son, _ := ctx.Deadline()
	_ = c.SetDeadline(son)
	b := make([]byte, len(yakala.BekciCevabi))
	if _, err := io.ReadFull(c, b); err != nil {
		return err
	}
	if string(b) != yakala.BekciCevabi {
		return errors.New("beklenmeyen cevap")
	}
	return nil
}

// takildi bütün işlerin o anki yığınını takilma.log'a yazar, sonra süreci
// bitirir: neyin takıldığı sonradan görülebilsin. Site adı yazılmaz.
func (m *Motor) takildi(neden string) {
	m.a.Gunluk(neden + ", süreç kapatılıyor")
	if f, err := os.OpenFile(filepath.Join(filepath.Dir(m.a.VeriYolu), "takilma.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
		_ = pprof.Lookup("goroutine").WriteTo(f, 2)
		f.Close()
	}
	m.a.Cik()
}

// bekciSorusu DNS'i ve bağlantı yolunu birlikte yoklar. Yol yoklaması bu kart
// açıkken bir kez bile cevap almadıysa sayılmaz, yalnız bir kez kayda geçer:
// bilinmeyen bir sebeple hiç çalışmıyorsa motor kendini boş yere kapatmasın.
// kapatir false iken çalışmış yolun hataları da sayılmaz; düşüşü ve dönüşü
// birer kez kayda geçer.
func bekciSorusu(dnsSor, yolSor func(context.Context) error, gunluk func(string), kapatir bool) func(context.Context) error {
	calisti, yazildi, dustu := false, false, false
	yaz := func(s string) {
		if gunluk != nil {
			gunluk(s)
		}
	}
	return func(ctx context.Context) error {
		if err := dnsSor(ctx); err != nil {
			return fmt.Errorf("DNS: %w", err)
		}
		err := yolSor(ctx)
		switch {
		case err == nil:
			if dustu {
				yaz("bekçinin bağlantı yolu yeniden cevap veriyor")
			}
			calisti, dustu = true, false
		case calisti && kapatir:
			return fmt.Errorf("bağlantı yolu: %w", err)
		case calisti && !dustu:
			dustu = true
			yaz(fmt.Sprintf("bekçinin bağlantı yolu cevap vermiyor (%v); motor kapatılmıyor, yalnız kayda geçiyor", err))
		case !calisti && !yazildi:
			yazildi = true
			yaz("bekçinin bağlantı yolu yoklaması cevap almıyor; yalnız DNS'e bakılıyor")
		}
		return nil
	}
}

// kararVer cevapsız yoklamayı yorumlar; luid motorun kartıdır. Windows pilde
// uykuda Wi-Fi'yi bağlı gösterip motorun kartını keser; bu yüzden ağın çalıştığı
// ancak ağın DNS'i gerçekten cevap verince kabul edilir. Her durum değişince bir
// kez kayda geçer.
func (m *Motor) kararVer(luid uint64) func(context.Context, error) bekciKarari {
	son := ""
	return func(ctx context.Context, err error) bekciKarari {
		kesik := ag.UlasilamazMi(err)
		if !kesik && m.a.KartBagli != nil {
			bagli, e := m.a.KartBagli(luid)
			kesik = e != nil || !bagli
		}
		k, yazi := motorSusuyor, ""
		if _, e := m.a.Fiziksel(luid); e != nil {
			k, yazi = agYok, "internete çıkan bağlı kart yok; bekleniyor"
		} else if kesik && m.cevap.AgCevapVeriyor(ctx) {
			k, yazi = kartKesik, "ağ çalışıyor ama Windows sanal kartı kesmiş"
		} else if kesik {
			k, yazi = agYok, "Windows sanal kartı kesmiş, ağ da cevap vermiyor (uyku); bekleniyor"
		}
		if yazi != son && yazi != "" {
			m.a.Gunluk("bekçi cevap alamadı: " + yazi)
		}
		son = yazi
		return k
	}
}

// windowsSureleri windowsuYokla'nın süreleridir.
type windowsSureleri struct{ aralik, tekrar, sure time.Duration }

// windowsuYokla yoklama adını düzenli olarak Windows'un DNS servisine sordurur.
// Bekçi karta doğrudan sorar ve DNS kuralından muaftır; Windows kartı
// kullanmıyorsa bunu göremez (18.12 01:59: 3 dk hiçbir program ad çözemedi). Ağ
// çalışırken art arda bekciEsigi kez cevap gelmezse kart yenilenir.
//
// Motorun sistem DNS'ine sorduğu tek ad budur (kullanıcı izni, 18.12.2026):
// site adı içermez ve sabit cevaplandığı için döngü olmaz. Kart açıkken DNS
// kuralı yüzünden bilgisayardan çıkamaz; soru sürerken kart kapanırsa modeme
// gidebilir, o yüzden her açılışta rastgeledir ve programı ele vermez.
func (m *Motor) windowsuYokla(ctx context.Context, k *acikKart) {
	if m.a.WindowsSor == nil {
		return
	}
	kacan, bekle := 0, m.windows.tekrar
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(bekle):
		}
		err := m.windowsaSor(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err == nil:
			kacan, bekle = 0, m.windows.aralik
		case !m.cevap.AgCevapVeriyor(ctx):
			kacan, bekle = 0, m.windows.tekrar
		default:
			bekle = m.windows.tekrar
			if kacan++; kacan == bekciEsigi {
				m.yenileIste(k, fmt.Sprintf("Windows'un DNS'i sanal kartı kullanmıyor (%v)", err))
				return
			}
		}
	}
}

// windowsaSor tek bir yoklamadır. Windows çağrısı kesilemez: süresi dolan soru
// arkada kendi biter (en çok ~12 sn), kartın kapanmasını bekletmez.
func (m *Motor) windowsaSor(ctx context.Context) error {
	ctx, iptal := context.WithTimeout(ctx, m.windows.sure)
	defer iptal()
	bitti := make(chan error, 1)
	go func() { bitti <- m.a.WindowsSor(m.cevap.Yoklama) }()
	select {
	case err := <-bitti:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// yenileIste k kartının kapatılıp yeniden açılmasını ister; işi adim yapar:
// kartKapat kartın kendi işlerini bekler, onlardan çağrılamaz.
func (m *Motor) yenileIste(k *acikKart, neden string) {
	if m.a.KartOzeti != nil {
		neden += " [" + m.a.KartOzeti(k.uc.Luid()) + "]"
	}
	m.mu.Lock()
	m.yenilenecek, m.yenilemeNedeni = k, neden
	m.mu.Unlock()
	select {
	case m.uyan <- struct{}{}:
	default:
	}
}

// yenilemeBeklemesi art arda yenilemelerde kartın kapalı kalacağı süredir: ilki
// hemen denenir; düzelmiyorsa arada internet motorsuz ama normal çalışır.
var yenilemeBeklemesi = [...]time.Duration{0, time.Minute, 5 * time.Minute}

const yenilemeUnut = 10 * time.Minute // bu kadar sorunsuz çalışınca sayaç baştan başlar

// yenilendi kartın yeniden açılacağı anı belirler; m.mu tutulurken çağrılır.
func (m *Motor) yenilendi(an time.Time) time.Duration {
	if an.Sub(m.sonYenileme) > yenilemeUnut {
		m.yenileme = 0
	}
	b := yenilemeBeklemesi[min(m.yenileme, len(yenilemeBeklemesi)-1)]
	m.yenileme++
	m.sonYenileme, m.kartSonra = an, an.Add(b)
	return b
}
