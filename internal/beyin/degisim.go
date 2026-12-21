package beyin

import (
	"context"
	"slices"
	"sync"
	"time"

	"aralik/internal/teshis"
	"aralik/internal/yontem"
)

const (
	degisimPenceresi = 10 * time.Minute
	degisimEsigi     = 3 // pencerede kayıtlı yöntemi tutmayan farklı site sayısı
	izlemeEnCok      = 4096
)

// kontrolAdlari internetin genel durumuna bakmak için el sıkışılan adlardır.
var kontrolAdlari = []string{"www.example.com", "www.google.com"}

// Izleyici kayıtlı sitelerin canlı sonuçlarını toplar ve hattaki engelin
// değişip değişmediğini söyler. Sıfır değeri kullanıma hazırdır; eşzamanlı
// çağrılabilir. Bellekte, site başına yalnız son bildirim tutulur.
type Izleyici struct {
	mu  sync.Mutex
	son map[string]bildirim
}

type bildirim struct {
	ok bool
	an time.Time
}

// Bildir bir kayıtlı sitenin canlı sonucunu işler: ok, kayıtlı yöntemin hâlâ
// açtığını söyler. Sitenin daha yeni bir bildirimi varsa eskisi yok sayılır.
func (i *Izleyici) Bildir(ad string, ok bool, an time.Time) {
	ad = norm(ad)
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.son == nil {
		i.son = map[string]bildirim{}
	}
	if eski, eskiVar := i.son[ad]; eskiVar && an.Before(eski.an) {
		return
	}
	i.son[ad] = bildirim{ok: ok, an: an}
	if len(i.son) > izlemeEnCok {
		for k, v := range i.son {
			if an.Sub(v.an) > degisimPenceresi {
				delete(i.son, k)
			}
		}
	}
}

// Degisti son 10 dakikada en az 3 farklı sitede kayıtlı yöntem tutmadıysa
// (sitenin son bildirimi başarısızsa) ve kontrolAcik true dönerse true verir.
// kontrolAcik yalnız eşik dolunca çağrılır; internet tümden kopuksa false
// dönmesi "hat değişti" denmesini önler.
func (i *Izleyici) Degisti(an time.Time, kontrolAcik func() bool) bool {
	i.mu.Lock()
	n := 0
	for _, v := range i.son {
		if !v.ok && !v.an.After(an) && an.Sub(v.an) <= degisimPenceresi {
			n++
		}
	}
	i.mu.Unlock()
	if n < degisimEsigi {
		return false
	}
	return kontrolAcik()
}

// basarisizlar son 10 dakikada son bildirimi başarısız olan siteleri sıralı verir.
func (i *Izleyici) basarisizlar(an time.Time) []string {
	i.mu.Lock()
	defer i.mu.Unlock()
	var out []string
	for ad, v := range i.son {
		if !v.ok && !v.an.After(an) && an.Sub(v.an) <= degisimPenceresi {
			out = append(out, ad)
		}
	}
	slices.Sort(out)
	return out
}

// HatDegisti canlı yoldan gelen bildirimlere göre hattaki engelin değişip
// değişmediğini söyler (bkz. Izleyici.Degisti); kontrol için Kontrol kullanılır.
func (b *Beyin) HatDegisti(ctx context.Context) bool {
	return b.Izle().Degisti(b.simdi(), func() bool { return b.kontrolAcik(ctx) })
}

// kontrolAcik internetin genel olarak çalışıp çalışmadığına bakar.
func (b *Beyin) kontrolAcik(ctx context.Context) bool {
	if b.Kontrol != nil {
		return b.Kontrol(ctx)
	}
	if b.T == nil || b.T.Sifreli == nil {
		return false
	}
	sonuc := make(chan bool, len(kontrolAdlari))
	for _, ad := range kontrolAdlari {
		go func() {
			cctx, iptal := context.WithTimeout(ctx, b.sure())
			defer iptal()
			ipler, err := b.T.Sifreli.Coz(cctx, ad) // önbellek değil: ağın şimdiki hâli
			if err != nil || len(ipler) == 0 {
				sonuc <- false
				return
			}
			sonuc <- b.T.Dene(ctx, ad, ipler[0], yontem.Dogrudan()).Durum == teshis.DurumAcik
		}()
	}
	acik := false
	for range kontrolAdlari {
		acik = <-sonuc || acik
	}
	return acik
}
