package beyin

import (
	"context"
	"net/netip"
	"slices"
	"sync"
	"time"

	"aralik/internal/lab"
	"aralik/internal/teshis"
	"aralik/internal/yontem"
)

const (
	onarimSogumasi = 10 * time.Minute // aynı site en çok bu aralıkla yeniden teşhis edilir
	labSogumasi    = 10 * time.Minute // laboratuvar en çok bu aralıkla koşar (yarım kalmadıysa)
	onarimSuresi   = 3 * time.Minute  // tek onarım turunun gerçek süre sınırı
	kanaryaSayisi  = 3
	labButcesi     = 60 // bir laboratuvar koşusunda en çok aday değerlendirmesi
	ayniAndaOgren  = 4
)

// onarim canlı yolda bozulan kayıtlı sitelerin arka planda onarılmasının durumudur.
type onarim struct {
	calisiyor bool
	bekleyen  map[string]bool
	sonTeshis map[string]time.Time // site → son yeniden teşhis
	sonLab    time.Time
	labYarim  bool // son koşu deneme sınırına takıldı ve bir şey bulamadı
	baglam    context.Context
	durdur    context.CancelFunc
}

// arkaBaglam arka plan işlerinin bağlamıdır; Durdur onu iptal eder.
func (b *Beyin) arkaBaglam() context.Context {
	if b.on.baglam == nil {
		b.on.baglam, b.on.durdur = context.WithCancel(context.Background())
	}
	return b.on.baglam
}

// Durdur arka plandaki onarımı, sınamaları ve laboratuvarı keser, sonra Bitir gibi bekler.
// Kapanışta Bitir yerine çağrılırsa süren bir onarım beklenmez.
func (b *Beyin) Durdur() {
	b.mu.Lock()
	b.arkaBaglam()
	b.on.durdur()
	b.mu.Unlock()
	b.Bitir()
}

// onarimIste kayıtlı yöntemi canlı yolda tutmayan siteyi onarım kuyruğuna
// ekler; onarıcı çalışmıyorsa başlatır. Çağırmadan önce site izleyiciye
// bildirilmiş olmalıdır (onarıcı eşiği buna göre değerlendirir).
func (b *Beyin) onarimIste(ad string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.arkaBaglam().Err() != nil {
		return
	}
	if b.on.bekleyen == nil {
		b.on.bekleyen = map[string]bool{}
	}
	b.on.bekleyen[norm(ad)] = true
	if b.on.calisiyor {
		return
	}
	b.on.calisiyor = true
	b.arka.Add(1)
	go b.onarici(b.on.baglam)
}

// OgrenArkada adı arka planda öğrenir (onarım kuyruğu ve soğumasıyla). Vekil,
// listesindeki bir site bu ağda kayıtsızken doğrudan dışı bir yolla açılınca
// çağırır; temiz çıkan site yazılmaz (bkz. Ogren).
func (b *Beyin) OgrenArkada(ad string) { b.onarimIste(ad) }

func (b *Beyin) onarici(arka context.Context) {
	defer b.arka.Done()
	for {
		b.mu.Lock()
		if len(b.on.bekleyen) == 0 || arka.Err() != nil {
			b.on.calisiyor = false
			clear(b.on.bekleyen)
			b.mu.Unlock()
			return
		}
		var adlar []string
		for ad := range b.on.bekleyen {
			adlar = append(adlar, ad)
		}
		clear(b.on.bekleyen)
		b.mu.Unlock()
		slices.Sort(adlar)
		ctx, iptal := context.WithTimeout(arka, onarimSuresi)
		b.onar(ctx, adlar)
		iptal()
	}
}

// onar bir onarım turudur: hat değiştiyse laboratuvar koşar ve son 10
// dakikada bozulan bütün kayıtlı siteler yeniden öğrenilir; değişmediyse
// yalnız bildirilen siteler yeniden teşhis edilir.
func (b *Beyin) onar(ctx context.Context, adlar []string) {
	b.mu.Lock()
	labYarim := b.on.labYarim
	b.mu.Unlock()
	if b.HatDegisti(ctx) || labYarim {
		bozuk := b.Izle().basarisizlar(b.simdi())
		b.laboratuvar(ctx, bozuk)
		for _, ad := range bozuk {
			if !slices.Contains(adlar, ad) {
				adlar = append(adlar, ad)
			}
		}
	}

	an := b.simdi()
	var secilen []string
	b.mu.Lock()
	if b.on.sonTeshis == nil {
		b.on.sonTeshis = map[string]time.Time{}
	}
	for _, ad := range adlar {
		if son, ok := b.on.sonTeshis[ad]; ok && !an.Before(son) && an.Sub(son) < onarimSogumasi {
			continue
		}
		b.on.sonTeshis[ad] = an
		secilen = append(secilen, ad)
	}
	for ad, son := range b.on.sonTeshis {
		if an.Sub(son) >= onarimSogumasi {
			delete(b.on.sonTeshis, ad)
		}
	}
	b.mu.Unlock()

	sira := make(chan struct{}, ayniAndaOgren)
	var wg sync.WaitGroup
	for _, ad := range secilen {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sira <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sira }()
			_, _, _ = b.Ogren(ctx, ad)
		}()
	}
	wg.Wait()
}

type kanarya struct {
	ad  string
	ip  netip.Addr
	tur string
}

// laboratuvar bozulan kayıtlı sitelerden en çok 3 kanaryayla yeni yöntem
// arar (yalnız el sıkışması, saatte en çok 60 deneme). Bulunanlar hat
// bilgisine girer; 3 farklı sitede doğrulanmadan canlı aday olmazlar,
// doğrulamayı yeniden öğrenme yapar.
func (b *Beyin) laboratuvar(ctx context.Context, siteler []string) {
	if b.D == nil || b.T == nil {
		return
	}
	an := b.simdi()
	b.mu.Lock()
	if !b.on.labYarim && !b.on.sonLab.IsZero() && !an.Before(b.on.sonLab) && an.Sub(b.on.sonLab) < labSogumasi {
		b.mu.Unlock()
		return
	}
	b.mu.Unlock()

	ag := b.ag()
	var kanaryalar []kanarya
	for _, ad := range siteler {
		s, ok := b.D.Site(ag, ad)
		if !ok {
			continue // yalnız kullanıcının açtığı, hafızada engelli kayıtlı siteler
		}
		ipler, err := b.ipler(ctx, ag, ad)
		if err != nil {
			continue
		}
		kanaryalar = append(kanaryalar, kanarya{ad: ad, ip: ipler[0], tur: s.Tur})
		if len(kanaryalar) == kanaryaSayisi {
			break
		}
	}
	if len(kanaryalar) == 0 {
		return
	}
	b.labKosu.Add(1)
	tur := kanaryalar[0].tur

	// Tohum: Temel()'in el sıkışmayla denenebilen yöntemleri, hat bilgisi ve kanaryaların kayıtlı yöntemleri.
	var tohum []yontem.Yontem
	ekle := func(y yontem.Yontem) {
		if y.Tasima == "dogrudan" && (y.Hedef == "dns" || y.Hedef == "") {
			tohum = append(tohum, y)
		}
	}
	for _, y := range yontem.Temel() {
		ekle(y)
	}
	for _, y := range b.hatYontemleri(ag, tur) {
		ekle(y)
	}
	for _, k := range kanaryalar {
		if s, ok := b.D.Site(ag, k.ad); ok {
			if y, err := yontem.Coz(s.Yontem); err == nil {
				ekle(y)
			}
		}
	}

	var sifir [32]byte
	dene := func(ctx context.Context, y yontem.Yontem) (gecen, toplam int, sure time.Duration) {
		sonuc := make(chan teshis.Deneme, len(kanaryalar))
		for _, k := range kanaryalar {
			if !b.labSinir.Izin(b.simdi()) {
				break // saatlik sınır doldu: kalan sonraki saatlere
			}
			toplam++
			go func() { sonuc <- b.T.Dene(ctx, k.ad, k.ip, y) }()
		}
		var topSure time.Duration
		for range toplam {
			d := <-sonuc
			if d.Durum == teshis.DurumAcik || (d.Durum == teshis.DurumBozuk && d.Sertifika != sifir) {
				gecen++
				topSure += d.Sure
			}
		}
		if ctx.Err() != nil {
			return 0, 0, 0
		}
		if gecen > 0 {
			sure = topSure / time.Duration(gecen)
		}
		return gecen, toplam, sure
	}
	adaylar := lab.Ara(ctx, tohum, dene, lab.Ayar{Butce: labButcesi})

	an = b.simdi()
	b.mu.Lock()
	b.on.sonLab = an
	b.on.labYarim = len(adaylar) == 0 && b.labSinir.Kalan(an) == 0
	b.mu.Unlock()
	for _, a := range adaylar {
		_ = b.D.HatEkle(ag, tur, a.Yontem.Kimlik(), true, 0, an)
	}
}
