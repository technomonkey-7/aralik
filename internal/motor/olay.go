package motor

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"aralik/internal/anlat"
	"aralik/internal/hafiza"
	"aralik/internal/teshis"
	"aralik/internal/yakala"
)

const (
	olayTekrari  = 10 * time.Minute // aynı satır bu sürede bir kez yazılır
	olayEnCok    = 4096
	buyukAktarim = 20e6 // bayt; hızı yazılan en küçük aktarım
	kapiEnCok    = 32   // verisi ayrı sayılan kapı
	mb           = 1e6
)

// olaylar sorun bildirirken gereken ayrıntıyı toplar: sayaçlar bellekte durur,
// satırlar Ayar.Ayrinti'ya gider. Yalnız alan adı yazılır; adresin yolu,
// sorgusu ve HTTP başlıkları buraya hiç gelmez (IPTV adresinde şifre vardır).
type olaylar struct {
	mu    sync.Mutex
	son   map[string]time.Time // satırın anahtarı → son yazıldığı an
	sayac map[string]int64
	bayt  map[string]int64
	test  []teshis.Sonuc // son hat testi
	testi time.Time
}

func (m *Motor) say(ad string) {
	m.olay.mu.Lock()
	defer m.olay.mu.Unlock()
	if m.olay.sayac == nil {
		m.olay.sayac = map[string]int64{}
	}
	m.olay.sayac[ad]++
}

// ayrinti satırı yazar; aynı anahtarla olayTekrari içinde bir kez.
func (m *Motor) ayrinti(anahtar, satir string) {
	an := m.a.Saat()
	m.olay.mu.Lock()
	son, var_ := m.olay.son[anahtar]
	yaz := !var_ || an.Sub(son) >= olayTekrari
	if yaz {
		if m.olay.son == nil {
			m.olay.son = map[string]time.Time{}
		}
		if len(m.olay.son) >= olayEnCok {
			maps.DeleteFunc(m.olay.son, func(_ string, z time.Time) bool { return an.Sub(z) >= olayTekrari })
			if len(m.olay.son) >= olayEnCok {
				clear(m.olay.son)
			}
		}
		m.olay.son[anahtar] = an
	}
	m.olay.mu.Unlock()
	if yaz {
		m.a.Ayrinti(satir)
	}
}

func adYaz(ad string, kapi uint16) string {
	if ad == "" {
		ad = "(adsız)"
	}
	return fmt.Sprintf("%s:%d", ad, kapi)
}

func (m *Motor) sinandi(s teshis.Sonuc, site *hafiza.Site, err error) {
	m.say("teşhis " + string(s.Tur))
	satir := "teşhis " + s.Ad + ": " + anlat.Tur(s.Tur)
	if site != nil {
		satir += "; öğrenildi: " + site.Yontem
	}
	if err != nil {
		satir += "; öğrenilemedi: " + err.Error()
	}
	if len(s.Kanit) > 0 {
		satir += " [" + strings.Join(s.Kanit, " | ") + "]"
	}
	m.ayrinti("teşhis "+s.Ad+string(s.Tur), satir)
}

func (m *Motor) acildi(e yakala.Olay) {
	yol := e.Yol
	if e.Hata != nil {
		yol = "açılmadı"
	}
	m.say("yol " + yol)
	if e.ECH {
		m.say("ECH")
	}
	ad := adYaz(e.Ad, e.Kapi)
	satir := fmt.Sprintf("bağlantı %s %s %d ms", ad, yol, e.Sure.Milliseconds())
	if e.ECH {
		satir += " (ECH)"
	}
	if e.Hata != nil {
		satir += ": " + e.Hata.Error()
	}
	m.ayrinti("bağlantı "+ad+" "+yol, satir)
}

func (m *Motor) aktarildi(ad string, kapi uint16, gelen, giden int64, sure time.Duration) {
	m.olay.mu.Lock()
	if m.olay.bayt == nil {
		m.olay.bayt = map[string]int64{}
	}
	k := fmt.Sprintf("kapı %d", kapi)
	if _, var_ := m.olay.bayt[k]; !var_ && len(m.olay.bayt) >= kapiEnCok {
		k = "öbür kapılar"
	}
	m.olay.bayt[k] += gelen + giden
	m.olay.bayt["karttan gelen"] += gelen
	m.olay.bayt["karttan giden"] += giden
	m.olay.mu.Unlock()
	if n := gelen + giden; n >= buyukAktarim && sure > 0 {
		m.a.Ayrinti(fmt.Sprintf("aktarım %s karttan %d MB indi, %d MB çıktı, %.1f sn, ortalama %.0f Mbit/sn",
			adYaz(ad, kapi), gelen/mb, giden/mb, sure.Seconds(), float64(n)*8/1e6/sure.Seconds()))
	}
}

// Sayaclar motorun bu çalışmasında olanların sayılarıdır; site adı içermez.
func (m *Motor) Sayaclar() []string {
	m.olay.mu.Lock()
	defer m.olay.mu.Unlock()
	l := []string{fmt.Sprintf("engelsiz sayılan ad: %d", m.b.TemizSayisi())}
	for _, k := range slices.Sorted(maps.Keys(m.olay.sayac)) {
		l = append(l, fmt.Sprintf("%s: %d", k, m.olay.sayac[k]))
	}
	for _, k := range slices.Sorted(maps.Keys(m.olay.bayt)) {
		l = append(l, fmt.Sprintf("%s: %d MB", k, m.olay.bayt[k]/mb))
	}
	return l
}

// hatTestiAdlari Türkiye'de engelli olduğu bilinen 8 site ve engelsiz bir sitedir.
var hatTestiAdlari = []string{"discord.com", "updates.discord.com", "gateway.discord.gg", "www.roblox.com",
	"www.wattpad.com", "pastebin.com", "www.mediafire.com", "s.pinimg.com", "www.wikipedia.org"}

// HatTesti bilinen siteleri teşhis eder ve sonucu tanı dosyası için saklar.
// Yalnız kullanıcı isteyince çağrılır; hiçbir şey öğrenilmez.
func (m *Motor) HatTesti(ctx context.Context) []teshis.Sonuc {
	l := make([]teshis.Sonuc, len(hatTestiAdlari))
	var wg sync.WaitGroup
	for i, ad := range hatTestiAdlari {
		wg.Go(func() { l[i] = m.b.T.Bak(ctx, ad) })
	}
	wg.Wait()
	m.olay.mu.Lock()
	m.olay.test, m.olay.testi = l, m.a.Saat()
	m.olay.mu.Unlock()
	for _, s := range l {
		m.a.Ayrinti("hat testi " + s.Ad + ": " + anlat.Tur(s.Tur) + " [" + strings.Join(s.Kanit, " | ") + "]")
	}
	return l
}

// SonHatTesti bu çalışmadaki son hat testidir; yapılmadıysa boştur.
func (m *Motor) SonHatTesti() (time.Time, []teshis.Sonuc) {
	m.olay.mu.Lock()
	defer m.olay.mu.Unlock()
	return m.olay.testi, slices.Clone(m.olay.test)
}
