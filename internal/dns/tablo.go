// Package dns bilgisayarın DNS sorularına ne cevap verileceğine karar verir:
// engelli ve bilinmeyen adlara sahte IP, gerisine gerçek cevap. Sahte IP'ye
// gelen bağlantının hangi ada ait olduğu buradaki tablodan bulunur.
package dns

import (
	"container/list"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const (
	// enCok tablodaki en çok addır; dolunca en uzun süredir sorulmayan düşer.
	enCok = 100_000
	// dusenBekler düşen adın IP'sinin başka ada verilmeden önce beklediği
	// süredir: bir program onu hâlâ kullanıyor olabilir.
	dusenBekler = 10 * time.Minute
)

// Tablo ad ile sahte IP'yi eşler. Yalnız bellektedir; bütün yöntemleri
// eşzamanlı çağrılabilir. Aynı ad hep aynı IP'yi alır (çakışma dışında): motor
// yeniden başlayınca programların elindeki sahte IP'ler geçerli kalır.
type Tablo struct {
	aralik      netip.Prefix
	tuz         []byte
	boy         uint32 // verilebilecek adres sayısı
	sinir       int    // tablodaki en çok ad
	saat        func() time.Time
	yeriSabitle func(ad string) uint32 // yalnız testler: özetin yerine

	mu       sync.Mutex
	adlar    map[string]*kayit
	konumlar map[uint32]*kayit
	// sira ve engelliSira'da en son sorulan öndedir. Tablo dolunca önce
	// engelsiz adlar düşer; onlar bitince engelliler (bir sitenin sonsuz
	// sayıda alt adı sorulabilir).
	sira, engelliSira *list.List
	// dusen boşalan ama henüz bekleyen konumlardır; önde en eski.
	dusen  *list.List
	dusenY map[uint32]*list.Element
}

type kayit struct {
	ad    string
	konum uint32
	liste *list.List // hangi sırada olduğu
	yer   *list.Element
}

type dusenKonum struct {
	konum uint32
	ad    string // aynı ad geri gelirse IP'sini geri alır
	an    time.Time
}

// YeniTablo aralıktan IP veren boş bir tablo kurar. Aralığın ilk iki ve son
// adresi verilmez. Kullanılabilir IPv4 adresi yoksa Al hep geçersiz adres döner.
// tuz bu kuruluma özel gizli değerdir: IP yalnız addan hesaplanabilseydi bir web
// sayfası o IP'ye bağlanıp siteye girilip girilmediğini anlayabilirdi.
func YeniTablo(aralik netip.Prefix, tuz []byte) *Tablo {
	t := &Tablo{
		aralik: aralik.Masked(), tuz: tuz, saat: time.Now,
		adlar: map[string]*kayit{}, konumlar: map[uint32]*kayit{},
		sira: list.New(), engelliSira: list.New(),
		dusen: list.New(), dusenY: map[uint32]*list.Element{},
	}
	if aralik.IsValid() && aralik.Addr().Is4() {
		if n := uint64(1) << (32 - aralik.Bits()); n > 3 {
			t.boy = uint32(n - 3)
		}
	}
	t.sinir = min(enCok, int(t.boy))
	return t
}

// kucult yalnız ASCII harfleri küçültür (RFC 4343) ve sondaki noktayı atar.
func kucult(ad string) string {
	b := []byte(strings.TrimSuffix(ad, "."))
	for i, x := range b {
		if 'A' <= x && x <= 'Z' {
			b[i] = x + 'a' - 'A'
		}
	}
	return string(b)
}

// yer adın ilk denenecek konumudur.
func (t *Tablo) yer(ad string) uint32 {
	if t.yeriSabitle != nil {
		return t.yeriSabitle(ad)
	}
	h := hmac.New(sha256.New, t.tuz)
	h.Write([]byte(ad))
	return uint32(binary.BigEndian.Uint64(h.Sum(nil)) % uint64(t.boy))
}

func (t *Tablo) adres(konum uint32) netip.Addr {
	b := t.aralik.Addr().As4()
	binary.BigEndian.PutUint32(b[:], binary.BigEndian.Uint32(b[:])+2+konum)
	return netip.AddrFrom4(b)
}

// konum, adres'in tersidir; ip sahte aralıkta ve IPv4 olmalıdır.
func (t *Tablo) konum(ip netip.Addr) uint32 {
	b, ilk := ip.As4(), t.adres(0).As4()
	return binary.BigEndian.Uint32(b[:]) - binary.BigEndian.Uint32(ilk[:])
}

// Al adın sahte IP'sini verir, yoksa ayırır: konum adın özetinden gelir,
// doluysa sıradaki boş konum alınır. Geçersiz adres ancak aralıkta
// verilebilecek adres yoksa döner.
func (t *Tablo) Al(ad string) netip.Addr {
	ad = kucult(ad)
	t.mu.Lock()
	defer t.mu.Unlock()
	k := t.adlar[ad]
	return t.ayir(ad, k != nil && k.liste == t.engelliSira)
}

// al, Al gibidir; ayrıca adın engelli olup olmadığını işler.
func (t *Tablo) al(ad string, engelli bool) netip.Addr {
	ad = kucult(ad)
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ayir(ad, engelli)
}

// ayir t.mu tutulurken çağrılır.
func (t *Tablo) ayir(ad string, engelli bool) netip.Addr {
	if t.boy == 0 {
		return netip.Addr{}
	}
	liste := t.sira
	if engelli {
		liste = t.engelliSira
	}
	k := t.adlar[ad]
	if k == nil {
		if len(t.adlar) >= t.sinir {
			t.eskiyiDusur()
		}
		k = &kayit{ad: ad, konum: t.bosKonum(ad)}
		t.adlar[ad], t.konumlar[k.konum] = k, k
	}
	if k.liste != liste {
		if k.liste != nil {
			k.liste.Remove(k.yer)
		}
		k.liste, k.yer = liste, liste.PushFront(k)
	} else {
		liste.MoveToFront(k.yer)
	}
	return t.adres(k.konum)
}

// bosKonum ada en yakın kullanılabilir konumu bulur. Tabloda sinir'dan az ad
// varken çağrılır; aramayı kısa tutmak için bekleyenler onda biri geçince en
// eskileri bırakılır.
func (t *Tablo) bosKonum(ad string) uint32 {
	an := t.saat()
	for e := t.dusen.Front(); e != nil; e = t.dusen.Front() {
		d := e.Value.(dusenKonum)
		if an.Sub(d.an) < dusenBekler && len(t.adlar)+t.dusen.Len() < int(t.boy)-int(t.boy)/10 {
			break
		}
		t.dusenSil(e)
	}
	n := t.yer(ad)
	for {
		e := t.dusenY[n]
		if t.konumlar[n] == nil && (e == nil || e.Value.(dusenKonum).ad == ad) {
			if e != nil {
				t.dusenSil(e)
			}
			return n
		}
		n = (n + 1) % t.boy
	}
}

func (t *Tablo) dusenSil(e *list.Element) {
	delete(t.dusenY, t.dusen.Remove(e).(dusenKonum).konum)
}

// eskiyiDusur en uzun süredir sorulmayan adı siler ve konumunu bekletir.
func (t *Tablo) eskiyiDusur() {
	e := t.sira.Back()
	if e == nil {
		e = t.engelliSira.Back()
	}
	k := e.Value.(*kayit)
	k.liste.Remove(e)
	delete(t.adlar, k.ad)
	delete(t.konumlar, k.konum)
	t.dusenY[k.konum] = t.dusen.PushBack(dusenKonum{k.konum, k.ad, t.saat()})
}

// BekciAdresi motorun bekçisinin bağlandığı sahte IP'dir: aralığın ikinci
// adresi hiçbir ada verilmez (adres konumu 2'den başlatır), Ad onu Bekci'ye
// çevirir. Bağlantısı böylece engelli bir sitenin bağlantısıyla aynı yoldan
// (sahte IP → ad → çıkış → Yakalayici) geçer. Aralıkta ad verilemiyorsa
// geçersizdir.
func (t *Tablo) BekciAdresi() netip.Addr {
	if t.boy == 0 {
		return netip.Addr{}
	}
	return t.aralik.Addr().Next()
}

// Ad sahte IP'nin verildiği adı bulur ve adı "kullanılıyor" sayar.
func (t *Tablo) Ad(ip netip.Addr) (string, bool) {
	ip = ip.Unmap()
	if !ip.Is4() || !t.Icinde(ip) {
		return "", false
	}
	if ip == t.BekciAdresi() {
		return Bekci, true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	k := t.konumlar[t.konum(ip)]
	if k == nil {
		return "", false
	}
	k.liste.MoveToFront(k.yer)
	return k.ad, true
}

// Icinde IP'nin sahte aralıkta olup olmadığını söyler.
func (t *Tablo) Icinde(ip netip.Addr) bool { return t.aralik.Contains(ip.Unmap()) }
