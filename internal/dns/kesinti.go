package dns

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	// kesintiAraligi kesik şifreli DNS'in yeniden denenme aralığıdır: dönünce
	// adlar en çok bu kadar daha ağın DNS'ine açık sorulur.
	kesintiAraligi = 10 * time.Second
	kesintiSuresi  = 2 * time.Second // bir denemenin süresi
)

var errSifreliKesik = errors.New("şifreli DNS'e ulaşılamıyor")

// kokSorusu ". NS" sorusudur: şifreli DNS'in ayakta olduğunu hiçbir site adı
// söylemeden sınar.
var kokSorusu = []byte{0, 0, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0, 1}

// kesinti şifreli DNS'in bu ağda cevap vermediğini hatırlar: her ad sifreliBekle
// kadar boşuna beklemesin. Kararı yalnız kök sorusu verir; tek bir adın geç
// cevabı öbür adları açık DNS'e düşürmez.
type kesinti struct {
	aralik time.Duration // 0 = kesintiAraligi
	mu     sync.Mutex
	kapali bool
	suren  bool      // bir deneme sürüyor
	son    time.Time // son denemenin bitişi
	nesil  int       // ağ değişince eski denemenin sonucu yazılmasın
}

func (k *kesinti) kesik() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.kapali
}

func (k *kesinti) kapat() {
	k.mu.Lock()
	k.kapali, k.son = true, time.Now()
	k.mu.Unlock()
}

// sifreliVar şifreli DNS'in sorulup sorulmayacağını söyler; kesikse arada bir
// arka planda yeniden denetir.
func (c *Cevaplayici) sifreliVar() bool {
	k := &c.kesinti
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.kapali {
		return true
	}
	aralik := k.aralik
	if aralik == 0 {
		aralik = kesintiAraligi
	}
	if time.Since(k.son) >= aralik {
		c.kokuDene()
	}
	return false
}

// sifreliGecikti bir sorunun sifreliBekle içinde cevap almadığını bildirir.
func (c *Cevaplayici) sifreliGecikti() {
	c.say("DNS şifreli cevap gecikti")
	c.kesinti.mu.Lock()
	defer c.kesinti.mu.Unlock()
	c.kokuDene()
}

// kokuDene arka planda kök sorusunu sorar; kesinti.mu tutulurken çağrılır.
func (c *Cevaplayici) kokuDene() {
	k := &c.kesinti
	if k.suren || c.Gizli == nil {
		return
	}
	k.suren = true
	nesil := k.nesil
	go func() {
		ctx, iptal := context.WithTimeout(context.Background(), kesintiSuresi)
		defer iptal()
		_, err := c.Gizli.Ilet(ctx, kokSorusu)
		k.mu.Lock()
		defer k.mu.Unlock()
		if nesil == k.nesil {
			k.suren, k.kapali, k.son = false, err != nil, time.Now()
		}
	}()
}

// AgDegisti yeni ağda şifreli DNS'in hemen denenmesini sağlar.
func (c *Cevaplayici) AgDegisti() {
	k := &c.kesinti
	k.mu.Lock()
	k.kapali, k.suren = false, false
	k.nesil++
	k.mu.Unlock()
}

// AgCevapVeriyor ağın kendi DNS'inin şu an cevap verdiğini söyler; site adı
// sormaz.
func (c *Cevaplayici) AgCevapVeriyor(ctx context.Context) bool {
	if c.Ag == nil {
		return false
	}
	ctx, iptal := context.WithTimeout(ctx, kesintiSuresi)
	defer iptal()
	_, err := c.Ag.Ilet(ctx, kokSorusu)
	return err == nil
}
