package beyin

import (
	"context"
	"net/netip"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/teshis"
)

const (
	temizSuresi     = 24 * time.Hour
	temizEnCok      = 8192
	sinaSogumasi    = 10 * time.Minute // ne temiz ne engelli çıkan ad bu sürede yeniden sınanmaz
	sinaSuresi      = 3 * time.Minute  // tek sınamanın gerçek süre sınırı
	sinaAyniAnda    = 4
	sinaKuyrukEnCok = 256
)

// sureli anahtarları bitiş anlarıyla tutar; bir tablonun bütün kayıtları aynı
// süreyle eklenir. Beyin'deki tablolar b.mu ile korunur.
type sureli map[string]time.Time

func (s sureli) gecerli(k string, an time.Time) bool {
	bitis, ok := s[k]
	return ok && an.Before(bitis)
}

// ekle anahtarı sure kadar tutar. Tablo doluysa süresi dolanlar, yetmezse en
// eski kayıt düşer.
func (s *sureli) ekle(k string, an time.Time, sure time.Duration, enCok int) {
	if *s == nil {
		*s = sureli{}
	}
	if _, ok := (*s)[k]; !ok && len(*s) >= enCok {
		var enEski string
		var enEskiBitis time.Time
		for x, bitis := range *s {
			switch {
			case !an.Before(bitis):
				delete(*s, x)
			case enEskiBitis.IsZero() || bitis.Before(enEskiBitis):
				enEski, enEskiBitis = x, bitis
			}
		}
		if len(*s) >= enCok {
			delete(*s, enEski)
		}
	}
	(*s)[k] = an.Add(sure)
}

// sinama SinaArkada'nın kuyruğudur; b.mu ile korunur.
type sinama struct {
	kuyruk  []string
	isteki  map[string]bool // kuyruktaki ve sınanmakta olan adlar
	calisan int
	soguma  sureli // ağ+ad
}

// Temiz adın bu ağda son 24 saatte doğrudan açıldığının görüldüğünü söyler:
// trafiğinin karttan geçmesi gerekmez. Liste yalnız bellektedir.
func (b *Beyin) Temiz(ad string) bool { return b.temizMi(b.ag(), norm(ad)) }

// TemizSayisi temiz listesindeki ad sayısıdır.
func (b *Beyin) TemizSayisi() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.temiz)
}

func (b *Beyin) temizMi(ag, ad string) bool {
	b.mu.Lock()
	ok := b.temiz.gecerli(ag+"\x00"+ad, b.simdi())
	b.mu.Unlock()
	if ok && b.engelliMi(ag, ad) { // kaydı başka bir süreç de yazmış olabilir
		b.temizSil(ag, ad)
		return false
	}
	return ok
}

// engelliMi adın doğrudan yolla açılmadığının kayıtlı olduğunu söyler. Yalnız
// DNS'i engelli site (kaydı "dogrudan") böyle değildir: doğru adres yeter.
func (b *Beyin) engelliMi(ag, ad string) bool {
	if b.D == nil {
		return false
	}
	s, ok := b.D.Site(ag, ad)
	return ok && s.Yontem != "dogrudan"
}

// DNSEngelli adın yalnız DNS'inin engelli olduğunu ve son 24 saatte doğru
// adresle doğrudan açıldığını söyler: programa şifreli DNS'in adresi verilirse
// trafiği karttan geçmeden açılır. Motor yeniden başlayınca ilk bağlantıda
// yeniden sınanır; operatör o arada başka bir engel eklemiş olabilir.
func (b *Beyin) DNSEngelli(ad string) bool {
	if b.D == nil {
		return false
	}
	ag, ad := b.ag(), norm(ad)
	s, ok := b.D.Site(ag, ad)
	return ok && s.Yontem == "dogrudan" && b.temizMi(ag, ad)
}

// TemizSil adı bu ağın temiz listesinden çıkarır; ad yeniden sınanabilir.
func (b *Beyin) TemizSil(ad string) { b.temizSil(b.ag(), norm(ad)) }

func (b *Beyin) temizSil(ag, ad string) {
	b.mu.Lock()
	delete(b.temiz, ag+"\x00"+ad)
	b.mu.Unlock()
}

// TemizBosalt bütün temiz listesini boşaltır: adların bağlantıları yeniden
// karttan geçer ve baştan değerlendirilir.
func (b *Beyin) TemizBosalt() {
	b.mu.Lock()
	b.temiz = nil
	b.mu.Unlock()
}

// TemizEkle adı bu ağda engelsiz sayar.
func (b *Beyin) TemizEkle(ad string) { b.temizEkle(b.ag(), norm(ad)) }

func (b *Beyin) temizEkle(ag, ad string) {
	b.mu.Lock()
	b.temiz.ekle(ag+"\x00"+ad, b.simdi(), temizSuresi, temizEnCok)
	b.mu.Unlock()
}

// hamCalisti adın 443 dışındaki bir kapısına bağlanıldığını hatırlar. Bu ilk
// kez görülüyorsa adın soğuması kalkar: "443'e bağlanılamıyor" artık engel
// şüphesi değildir (bkz. sina).
func (b *Beyin) hamCalisti(ag, ad string) {
	anahtar, an := ag+"\x00"+ad, b.simdi()
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.baskaKapi.gecerli(anahtar, an) {
		delete(b.sin.soguma, anahtar)
	}
	b.baskaKapi.ekle(anahtar, an, temizSuresi, onbellekEnCok)
}

// BaskaKapiCalisti adın 443 dışında (ör. UDP) cevap verdiğini bildirir: 443'ü
// kapalı olan ad da böylece temiz sayılabilir (bkz. SinaArkada).
func (b *Beyin) BaskaKapiCalisti(ad string) { b.hamCalisti(b.ag(), norm(ad)) }

// sinanmali ad bu ağda engelli, temiz ya da soğumada değilse true verir.
func (b *Beyin) sinanmali(ag, ad string) bool {
	b.mu.Lock()
	soguyor := b.sin.soguma.gecerli(ag+"\x00"+ad, b.simdi())
	b.mu.Unlock()
	return !soguyor && !b.temizMi(ag, ad) && !b.engelliMi(ag, ad)
}

// SinaArkada adı canlı yoldan ayrı bağlantıyla arka planda teşhis eder: cevap
// veriyorsa temiz listesine alır, engelliyse öğrenir (bkz. Ogren). Cevap
// vermeyen ama engel kanıtı da olmayan ad 10 dk yeniden sınanmaz. Ad başına
// bir iş olur, aynı anda 4 ad sınanır; kuyruk (256) doluysa istek düşer ve
// adın sonraki bağlantısı yeniden ister. Durdur süren işleri keser.
func (b *Beyin) SinaArkada(ad string) {
	ad = norm(ad)
	if _, err := netip.ParseAddr(ad); err == nil || ad == "" || b.D == nil || b.T == nil {
		return
	}
	if !b.sinanmali(b.ag(), ad) {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	arka := b.arkaBaglam()
	if arka.Err() != nil || b.sin.isteki[ad] || len(b.sin.kuyruk) >= sinaKuyrukEnCok {
		return
	}
	if b.sin.isteki == nil {
		b.sin.isteki = map[string]bool{}
	}
	b.sin.isteki[ad] = true
	if b.sin.calisan == sinaAyniAnda {
		b.sin.kuyruk = append(b.sin.kuyruk, ad)
		return
	}
	b.sin.calisan++
	b.arka.Add(1)
	go b.sinaci(arka, ad)
}

// sinaci ad'ı, sonra kuyruktakileri sırayla sınar; kuyruk boşalınca biter.
func (b *Beyin) sinaci(arka context.Context, ad string) {
	defer b.arka.Done()
	for {
		b.sina(arka, ad)
		b.mu.Lock()
		delete(b.sin.isteki, ad)
		if arka.Err() != nil || len(b.sin.kuyruk) == 0 {
			b.sin.calisan--
			b.mu.Unlock()
			return
		}
		ad = b.sin.kuyruk[0]
		b.sin.kuyruk = b.sin.kuyruk[1:]
		b.mu.Unlock()
	}
}

func (b *Beyin) sina(arka context.Context, ad string) {
	ag := b.ag()
	if !b.sinanmali(ag, ad) {
		return // kuyruktayken başka yoldan sonuçlandı
	}
	ctx, iptal := context.WithTimeout(arka, sinaSuresi)
	defer iptal()
	son := b.T.Bak(ctx, ad)
	if arka.Err() != nil {
		return // yarım kaldı
	}
	if b.ag() != ag {
		b.sinandi(son, nil, errAgDegisti) // sonuç iki ağın karışımı
		return
	}
	var site *hafiza.Site
	var err error
	switch son.Tur {
	case teshis.SiteKapali:
	case teshis.Bilinmiyor:
		if (b.HTTPBekle == nil || !b.HTTPBekle()) && b.yalnizBaskaKapi(ctx, ag, ad, son.IPler) {
			b.temizEkle(ag, ad)
		}
	default:
		// Yazılamazsa ya da açan yöntem bulunmazsa ad soğumaya girer.
		site, err = b.ogren(ctx, ad, son)
	}
	b.sinandi(son, site, err)
	if b.sinanmali(ag, ad) {
		b.mu.Lock()
		b.sin.soguma.ekle(ag+"\x00"+ad, b.simdi(), sinaSogumasi, onbellekEnCok)
		b.mu.Unlock()
	}
}

// yalnizBaskaKapi adın 443'üne TCP kurulamadığını ama başka bir kapısının
// çalıştığını söyler (ör. posta sunucusu): site engelli değil, 443'ü yok.
func (b *Beyin) yalnizBaskaKapi(ctx context.Context, ag, ad string, ipler []netip.Addr) bool {
	b.mu.Lock()
	ok := b.baskaKapi.gecerli(ag+"\x00"+ad, b.simdi())
	b.mu.Unlock()
	if !ok || len(ipler) == 0 || b.T.Cevir == nil {
		return false
	}
	cctx, iptal := context.WithTimeout(ctx, b.sure())
	defer iptal()
	c, _, err := b.baglan(cctx, b.T.Cevir, ipler[:min(len(ipler), cokluIPEnCok)], 443)
	if err == nil {
		c.Close()
		return false
	}
	return ctx.Err() == nil
}
