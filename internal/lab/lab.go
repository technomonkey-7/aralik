// Package lab, bilinen yöntemler yetmeyince yeni ilk paket yöntemleri üretir:
// bölme noktalarını, tabanı, gecikmeyi ve kayıt bölmeyi değiştirip birleştirir,
// işe yarayanları çoğaltır (evrimsel arama). Denemeyi çağıran yapar (yalnız
// el sıkışması); bu paket ağa çıkmaz.
package lab

import (
	"context"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"aralik/internal/yontem"
)

// Aday bulunan bir yöntem ve puanıdır.
type Aday struct {
	Yontem yontem.Yontem
	Puan   float64
}

// Dene bir yöntemi (ör. kanarya sitelerde) dener: kaç denemenin geçtiğini,
// toplam deneme sayısını ve ortalama süreyi verir. toplam 0 ise deneme
// yapılamamıştır (izin yok ya da bağlam bitti): arama durur.
type Dene func(ctx context.Context, y yontem.Yontem) (gecen, toplam int, sure time.Duration)

// Ayar aramanın sınırlarıdır.
type Ayar struct {
	Butce    int        // en çok Dene çağrısı; 0 = 60
	Nufus    int        // nesil büyüklüğü; 0 = 12
	Rastgele *rand.Rand // nil = zamana bağlı tohum
}

const (
	elitSayisi   = 4
	durgunlukSon = 3 // bu kadar nesil iyileşme olmazsa durulur
	enCokKesim   = 5 // en çok 6 parça
	enBuyukKesim = 16000
	kucukKesim   = 600 // yeni kesimler çoğunlukla bu aralıktan
)

var gecikmeler = []time.Duration{0, 10 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond}

// puanla bir yöntemin puanıdır: geçme oranı, eksi parça ve süre cezası.
func puanla(y yontem.Yontem, gecen, toplam int, sure time.Duration) float64 {
	return float64(gecen)/float64(toplam) - 0.02*float64(len(y.Bolme)+1) - sure.Seconds()/2
}

type degerli struct {
	Aday
	sira int // değerlendirme sırası (eşitlikte belirlenimli sıralama için)
}

// Ara tohumdan başlayıp yeni yöntemler üretir ve dener; puanı 0'dan büyük
// olanları iyiden kötüye döner. Her nesilde en iyi 4 korunur, aynı kimlik iki
// kez denenmez. Bir başarı bulunduktan sonra 3 nesil iyileşme olmazsa durur;
// hiçbir şey geçmezken bütçe bitene dek arar (ebeveynler bütün nesilden
// seçilir: başarı yokken puan yalnız cezadır, en iyiler aramayı az parçaya kilitlerdi).
func Ara(ctx context.Context, tohum []yontem.Yontem, d Dene, a Ayar) []Aday {
	if a.Butce <= 0 {
		a.Butce = 60
	}
	if a.Nufus <= elitSayisi {
		a.Nufus = 12
	}
	r := a.Rastgele
	if r == nil {
		t := uint64(time.Now().UnixNano())
		r = rand.New(rand.NewPCG(t, t>>17|1))
	}

	denenen := map[string]bool{}
	var arsiv []*degerli
	kalan, durdu := a.Butce, false
	degerlendir := func(y yontem.Yontem) *degerli {
		if durdu || kalan <= 0 || ctx.Err() != nil {
			durdu = true
			return nil
		}
		if y.Gecerli() != nil || denenen[y.Kimlik()] {
			return nil
		}
		kalan--
		gecen, toplam, sure := d(ctx, y)
		if toplam <= 0 {
			durdu = true // izin yok: bu yöntem denenmemiş sayılır
			return nil
		}
		denenen[y.Kimlik()] = true
		k := &degerli{Aday{y, puanla(y, gecen, toplam, sure)}, len(arsiv)}
		arsiv = append(arsiv, k)
		return k
	}
	sirala := func(l []*degerli) {
		slices.SortFunc(l, func(x, y *degerli) int {
			switch {
			case x.Puan > y.Puan:
				return -1
			case x.Puan < y.Puan:
				return 1
			}
			return x.sira - y.sira
		})
	}
	enIyiPuan := func() float64 {
		en := -1e18
		for _, k := range arsiv {
			en = max(en, k.Puan)
		}
		return en
	}

	var nufus []*degerli
	for _, y := range tohum {
		if k := degerlendir(y); k != nil {
			nufus = append(nufus, k)
		}
	}
	if len(nufus) == 0 && !durdu {
		if k := degerlendir(yontem.Dogrudan()); k != nil {
			nufus = append(nufus, k)
		}
	}

	enIyi, durgun := enIyiPuan(), 0
	for !durdu && kalan > 0 && ctx.Err() == nil && len(nufus) > 0 {
		sirala(nufus)
		elit := nufus[:min(elitSayisi, len(nufus))]
		ebeveyn := elit
		if enIyi <= 0 {
			ebeveyn = nufus // başarı yok: çeşitlilik için bütün nesil
		}
		yeni := slices.Clone(elit)
		for deneme := 0; len(yeni) < a.Nufus && !durdu && kalan > 0 && deneme < 50*a.Nufus; deneme++ {
			p := ebeveyn[r.IntN(len(ebeveyn))].Yontem
			var c yontem.Yontem
			if len(ebeveyn) > 1 && r.Float64() < 0.3 {
				q := ebeveyn[r.IntN(len(ebeveyn))].Yontem
				c = Caprazla(p, q, r)
				if r.Float64() < 0.5 || denenen[c.Kimlik()] {
					c = Degistir(c, r)
				}
			} else {
				c = Degistir(p, r)
			}
			if k := degerlendir(c); k != nil {
				yeni = append(yeni, k)
			}
		}
		if len(yeni) == len(elit) {
			break // yeni yöntem üretilemedi
		}
		nufus = yeni
		if e := enIyiPuan(); e > enIyi+1e-9 {
			enIyi, durgun = e, 0
		} else if enIyi > 0 {
			if durgun++; durgun >= durgunlukSon {
				break
			}
		}
	}

	var out []*degerli
	for _, k := range arsiv {
		if k.Puan > 0 {
			out = append(out, k)
		}
	}
	sirala(out)
	sonuc := make([]Aday, len(out))
	for i, k := range out {
		sonuc[i] = k.Aday
	}
	return sonuc
}

// Degistir y'den küçük bir değişiklikle yeni, geçerli bir yöntem üretir:
// kesim ekle/çıkar/kaydır (çoğunlukla 1-600), taban değiştir, gecikme
// {0,10,20,50 ms}, kayıt bölme aç/kapa. Hedef ve taşıma değişmez. Kesimler
// artan, 1-16000 arası ve en çok 5'tir (6 parça).
func Degistir(y yontem.Yontem, r *rand.Rand) yontem.Yontem {
	bas := duzenle(y)
	c := bas
	for deneme := 0; deneme < 20; deneme++ {
		c = kopya(bas)
		adim := 1
		if r.Float64() < 0.3 {
			adim = 2
		}
		for range adim {
			c = tekDegisim(c, r)
		}
		c = duzenle(c)
		if c.Kimlik() != y.Kimlik() {
			return c
		}
	}
	return c
}

func tekDegisim(c yontem.Yontem, r *rand.Rand) yontem.Yontem {
	islem := r.IntN(6)
	if len(c.Bolme) == 0 && (islem == 1 || islem == 2) {
		islem = 0 // çıkarılacak ya da kaydırılacak kesim yok
	}
	if len(c.Bolme) >= enCokKesim && islem == 0 {
		islem = 2
	}
	switch islem {
	case 0: // kesim ekle
		var k int
		if len(c.Bolme) > 0 && r.Float64() < 0.5 {
			k = c.Bolme[r.IntN(len(c.Bolme))] + isaretli(r, 1+r.IntN(16))
		} else if r.Float64() < 0.5 {
			k = 1 + r.IntN(16)
		} else {
			k = 1 + r.IntN(kucukKesim)
		}
		c.Bolme = append(c.Bolme, k)
	case 1: // kesim çıkar
		i := r.IntN(len(c.Bolme))
		c.Bolme = slices.Delete(c.Bolme, i, i+1)
	case 2: // kesim kaydır
		i := r.IntN(len(c.Bolme))
		var fark int
		switch x := r.Float64(); {
		case x < 0.5:
			fark = 1 + r.IntN(4)
		case x < 0.8:
			fark = 5 + r.IntN(28)
		default:
			fark = 33 + r.IntN(224)
		}
		c.Bolme[i] += isaretli(r, fark)
	case 3: // taban değiştir
		if c.Taban == "sni" {
			c.Taban = "bas"
		} else {
			c.Taban = "sni"
		}
	case 4: // gecikme
		var baska []time.Duration
		for _, g := range gecikmeler {
			if g != c.Gecikme {
				baska = append(baska, g)
			}
		}
		c.Gecikme = baska[r.IntN(len(baska))]
	case 5: // kayıt bölme aç/kapa
		if c.KayitBol > 0 {
			c.KayitBol = 0
		} else {
			c.KayitBol = 1 + r.IntN(16)
		}
	}
	return c
}

func isaretli(r *rand.Rand, n int) int {
	if r.IntN(2) == 0 {
		return -n
	}
	return n
}

// Caprazla iki yöntemden yeni bir yöntem üretir: bir eşikten önceki kesimler
// a'dan, sonrakiler b'den; taban, gecikme ve kayıt bölme ikisinden birinden.
func Caprazla(a, b yontem.Yontem, r *rand.Rand) yontem.Yontem {
	a, b = duzenle(a), duzenle(b)
	esik := 1 + r.IntN(kucukKesim)
	if birlesik := append(slices.Clone(a.Bolme), b.Bolme...); len(birlesik) > 0 {
		esik = birlesik[r.IntN(len(birlesik))]
	}
	c := kopya(a)
	c.Bolme = nil
	for _, k := range a.Bolme {
		if k < esik {
			c.Bolme = append(c.Bolme, k)
		}
	}
	for _, k := range b.Bolme {
		if k >= esik {
			c.Bolme = append(c.Bolme, k)
		}
	}
	sec := func() bool { return r.IntN(2) == 0 }
	if sec() {
		c.Taban = b.Taban
	}
	if sec() {
		c.Gecikme = b.Gecikme
	}
	if sec() {
		c.KayitBol = b.KayitBol
	}
	return duzenle(c)
}

func kopya(y yontem.Yontem) yontem.Yontem {
	y.Bolme = slices.Clone(y.Bolme)
	return y
}

// duzenle yöntemi laboratuvarın sınırlarına getirir: kesimler sıralı, tekil,
// 1-16000 arası, en çok 5; taban "bas" ya da "sni"; gecikme tanımlı
// değerlerden; hedef "dns", taşıma "dogrudan".
func duzenle(y yontem.Yontem) yontem.Yontem {
	y = kopya(y)
	for i, k := range y.Bolme {
		y.Bolme[i] = min(max(k, 1), enBuyukKesim)
	}
	slices.Sort(y.Bolme)
	y.Bolme = slices.Compact(y.Bolme)
	if len(y.Bolme) > enCokKesim {
		y.Bolme = y.Bolme[:enCokKesim]
	}
	if len(y.Bolme) == 0 {
		y.Bolme = nil
	}
	if y.Taban != "sni" {
		y.Taban = "bas"
	}
	if !slices.Contains(gecikmeler, y.Gecikme) {
		y.Gecikme = 0
	}
	if y.KayitBol < 0 {
		y.KayitBol = 0
	}
	y.Hedef, y.Tasima = "dns", "dogrudan"
	return y
}

// Sinirlayici laboratuvar denemelerini kayan bir saatlik pencerede sınırlar.
// Sıfır değeri saatte 60 deneme verir; eşzamanlı çağrılabilir.
type Sinirlayici struct {
	Saatte int // 0 = 60

	mu       sync.Mutex
	zamanlar []time.Time
}

// Izin an anında bir deneme hakkı varsa onu kullanır ve true döner.
func (s *Sinirlayici) Izin(an time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sinir := s.Saatte
	if sinir <= 0 {
		sinir = 60
	}
	esik := an.Add(-time.Hour)
	s.zamanlar = slices.DeleteFunc(s.zamanlar, func(t time.Time) bool { return !t.After(esik) })
	if len(s.zamanlar) >= sinir {
		return false
	}
	s.zamanlar = append(s.zamanlar, an)
	return true
}

// Kalan an anında bu saat içinde kalan deneme hakkıdır.
func (s *Sinirlayici) Kalan(an time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	sinir := s.Saatte
	if sinir <= 0 {
		sinir = 60
	}
	esik := an.Add(-time.Hour)
	n := 0
	for _, t := range s.zamanlar {
		if t.After(esik) {
			n++
		}
	}
	return max(sinir-n, 0)
}
