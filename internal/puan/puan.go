// Package puan, bir yöntemin başarısını zamanla solan bir istatistik olarak
// tutar ve yöntemleri sıralamak için güvenli bir alt sınır ile Thompson
// örneklemesi için Beta örneği verir.
package puan

import (
	"math"
	"math/rand/v2"
	"time"

	"aralik/internal/yontem"
)

// yarimOmur başarı sayılarının yarıya indiği süredir.
const yarimOmur = 72 * time.Hour

// Sayac bir yöntemin bir sitedeki (ya da hattaki) sonuçlarını sayar.
type Sayac struct {
	Basari    float64   `json:"basari"`
	Deneme    float64   `json:"deneme"`
	Son       time.Time `json:"son"`
	GecikmeMs float64   `json:"gecikme_ms"`
}

func solmaCarpani(son, an time.Time) float64 {
	if son.IsZero() || !an.After(son) {
		return 1
	}
	return math.Pow(0.5, float64(an.Sub(son))/float64(yarimOmur))
}

// Solmus sayacın an anındaki solmuş kopyasını verir; sayacın kendisi değişmez.
func (s Sayac) Solmus(an time.Time) Sayac {
	k := solmaCarpani(s.Son, an)
	s.Basari *= k
	s.Deneme *= k
	return s
}

// Ekle bir deneme sonucunu işler. Önce eskiyi soldurur, sonra ekler.
func (s *Sayac) Ekle(ok bool, sure time.Duration, an time.Time) {
	f := s.Solmus(an)
	if ok {
		f.Basari++
		ms := float64(sure) / float64(time.Millisecond)
		if f.GecikmeMs <= 0 {
			f.GecikmeMs = ms
		} else {
			f.GecikmeMs = 0.7*f.GecikmeMs + 0.3*ms
		}
	}
	f.Deneme++
	f.Son = an
	*s = f
}

// beta Beta dağılımının parametrelerini verir: a=1+B, b=1+D-B.
func (s Sayac) beta(an time.Time) (a, b float64) {
	f := s.Solmus(an)
	basari := math.Max(f.Basari, 0)
	basarisiz := math.Max(f.Deneme-f.Basari, 0)
	return 1 + basari, 1 + basarisiz
}

// Alt Beta dağılımının ortalamasından bir standart sapma çıkarılmış değeridir.
func (s Sayac) Alt(an time.Time) float64 {
	a, b := s.beta(an)
	t := a + b
	return a/t - math.Sqrt(a*b/(t*t*(t+1)))
}

// Ornek Beta(a, b) dağılımından bir örnek verir.
func (s Sayac) Ornek(an time.Time, r *rand.Rand) float64 {
	a, b := s.beta(an)
	x := gama(a, r)
	y := gama(b, r)
	if x+y == 0 {
		return a / (a + b)
	}
	return x / (x + y)
}

// gama Gamma(k, 1) örneği verir (Marsaglia-Tsang); k >= 1 beklenir, küçükse
// k+1 ile örnekleyip u^(1/k) ile düzeltir.
func gama(k float64, r *rand.Rand) float64 {
	if k < 1 {
		u := r.Float64()
		for u == 0 {
			u = r.Float64()
		}
		return gama(k+1, r) * math.Pow(u, 1/k)
	}
	d := k - 1.0/3
	c := 1 / math.Sqrt(9*d)
	for {
		x := r.NormFloat64()
		v := 1 + c*x
		if v <= 0 {
			continue
		}
		v = v * v * v
		u := r.Float64()
		if u == 0 {
			continue
		}
		if math.Log(u) < 0.5*x*x+d-d*v+d*math.Log(v) {
			return d * v
		}
	}
}

// Canli yöntemin an anındaki sıralama puanıdır: alt sınır, gecikme ve tünel
// cezası düşülmüş hali.
func Canli(s Sayac, y yontem.Yontem, an time.Time) float64 {
	p := s.Alt(an) - 0.05*(s.GecikmeMs/1000)
	if y.Tasima == "tunel" {
		p -= 0.5
	}
	return p
}
