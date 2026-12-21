package cozucu

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Iletici bir DNS iletisini olduğu gibi taşır: her kayıt türü geçer, cevap
// yorumlanmaz. Dönen cevabın kimliği sorgununkidir.
type Iletici interface {
	Ilet(ctx context.Context, sorgu []byte) ([]byte, error)
}

const (
	baslikBoyu = 12
	enCokIleti = 65535
	// kusurSuresi cevap vermeyen DoH sunucusunun sona bırakıldığı süredir:
	// susan ilk sunucu her soruyu 2 sn bekletmesin.
	kusurSuresi = time.Minute
)

var errKisa = errors.New("DNS iletisi kısa")

// kimlikle iletinin verilen kimliği taşıyan kopyasıdır.
func kimlikle(b []byte, kimlik uint16) []byte {
	b = slices.Clone(b)
	binary.BigEndian.PutUint16(b, kimlik)
	return b
}

// ---- DoH ----

// DoHSunucu bir DoH sunucusudur. Bağlantı hep IP'ye kurulur, sertifika URL'deki
// ada göre doğrulanır. D bağlantıyı açan sokettir; nil = sıradan.
type DoHSunucu struct {
	URL string
	IP  netip.Addr
	D   *net.Dialer
}

type dohIletici struct{ uclar []*dohUcu }

// DoHIletici sunuculara sirayla sorar (RFC 8484, POST): ilki yedekGecikmesi
// içinde cevap vermezse yedek de sorulur. Bağlantılar sorular arasında açık kalır.
func DoHIletici(c ...DoHSunucu) Iletici {
	i := &dohIletici{}
	for _, s := range c {
		i.uclar = append(i.uclar, yeniDohUcu(s.URL, s.IP, s.D))
	}
	return i
}

func (i *dohIletici) Ilet(ctx context.Context, sorgu []byte) ([]byte, error) {
	if len(sorgu) < baslikBoyu {
		return nil, errKisa
	}
	q := kimlikle(sorgu, 0) // RFC 8484: önbellekler aynı soruyu aynı görsün
	an := time.Now().UnixNano()
	var sira, sona []*dohUcu
	for _, u := range i.uclar {
		if u.kusurlu.Load() > an {
			sona = append(sona, u)
		} else {
			sira = append(sira, u)
		}
	}
	uclar := append(sira, sona...)
	b, kim, err := sirayla(ctx, len(uclar), func(ctx context.Context, i int) ([]byte, error) {
		b, err := uclar[i].sor(ctx, q)
		if err == nil && len(b) < baslikBoyu {
			err = errKisa
		}
		return b, err
	})
	// Cevap verenden öncekiler gecikti ya da hata verdi: bir süre sona kalsınlar.
	geciken := uclar
	if err == nil {
		uclar[kim].kusurlu.Store(0)
		geciken = uclar[:kim]
	}
	if !errors.Is(ctx.Err(), context.Canceled) { // soran vazgeçtiyse sunucunun suçu yok
		for _, u := range geciken {
			u.kusurlu.Store(time.Now().Add(kusurSuresi).UnixNano())
		}
	}
	if err != nil {
		return nil, fmt.Errorf("şifreli DNS cevap vermedi: %w", err)
	}
	return kimlikle(b, binary.BigEndian.Uint16(sorgu)), nil
}

// ---- Düz DNS ----

type duzIletici struct {
	sunucular func() []netip.AddrPort
	d         *net.Dialer
}

// DuzIletici soruyu sunuculara sırayla UDP ile yollar, cevap kesilmişse aynı
// sunucuya TCP ile sorar. Liste her soruda yeniden alınır: ağ değişebilir.
func DuzIletici(sunucular func() []netip.AddrPort, d *net.Dialer) Iletici {
	return &duzIletici{sunucular, soket(d)}
}

func (i *duzIletici) Ilet(ctx context.Context, sorgu []byte) ([]byte, error) {
	soru, ok := tekSoru(sorgu)
	if !ok {
		return nil, errors.New("DNS sorgusu çözülemedi")
	}
	liste := i.sunucular()
	if len(liste) == 0 {
		return nil, errors.New("ağın DNS sunucusu bilinmiyor")
	}
	var hatalar []error
	for _, s := range liste {
		if err := ctx.Err(); err != nil {
			hatalar = append(hatalar, err)
			break
		}
		kimlik, err := rastgeleKimlik()
		if err != nil {
			return nil, err
		}
		q := kimlikle(sorgu, kimlik)
		uygun := func(b []byte) bool {
			gelen, ok := tekSoru(b)
			return ok && binary.BigEndian.Uint16(b) == kimlik && b[2]&0x80 != 0 && ayniSoru(gelen, soru)
		}
		b, err := udpSor(ctx, i.d, s, q, uygun)
		if err == nil && b[2]&0x02 != 0 { // TC: cevap UDP'ye sığmadı
			b, err = tcpSor(ctx, i.d, s, q, uygun)
		}
		if err == nil {
			return kimlikle(b, binary.BigEndian.Uint16(sorgu)), nil
		}
		hatalar = append(hatalar, err)
	}
	return nil, errors.Join(hatalar...)
}

// tekSoru iletinin sorusunu verir; soru sayısı bir değilse ya da okunamıyorsa false.
func tekSoru(b []byte) (dnsmessage.Question, bool) {
	var p dnsmessage.Parser
	if _, err := p.Start(b); err != nil {
		return dnsmessage.Question{}, false
	}
	q, err := p.AllQuestions()
	if err != nil || len(q) != 1 {
		return dnsmessage.Question{}, false
	}
	return q[0], true
}

func ayniSoru(a, b dnsmessage.Question) bool {
	return a.Type == b.Type && a.Class == b.Class && strings.EqualFold(a.Name.String(), b.Name.String())
}

func rastgeleKimlik() (uint16, error) {
	var b [2]byte
	_, err := rand.Read(b[:])
	return binary.BigEndian.Uint16(b[:]), err
}

// soket d'nin süre sınırı olan kopyasıdır; nil ise sıradan soket açar.
func soket(d *net.Dialer) *net.Dialer {
	k := net.Dialer{}
	if d != nil {
		k = *d
	}
	if k.Timeout == 0 {
		k.Timeout = zamanAsimi
	}
	return &k
}

// rastgeleKapi d'nin, kaynak kapısını rastgele seçen kopyasıdır. Windows
// kapıları sırayla verir; tahmin edilen kapıya uydurma cevap yollanabilir.
func rastgeleKapi(d *net.Dialer) *net.Dialer {
	k := *d
	k.Control = nil
	k.ControlContext = func(ctx context.Context, ag, adres string, c syscall.RawConn) error {
		_ = c.Control(kapiyiKaristir) // olmazsa soru yine sorulur: kimlik de rastgeledir
		if d.ControlContext != nil {
			return d.ControlContext(ctx, ag, adres, c)
		}
		if d.Control != nil {
			return d.Control(ag, adres, c)
		}
		return nil
	}
	return &k
}

// baglan sunucuya bağlanır; bağlantı en geç 2 sn sonra ya da ctx bitince okumayı bırakır.
func baglan(ctx context.Context, d *net.Dialer, ag string, sunucu netip.AddrPort) (c net.Conn, birak func(), err error) {
	son := time.Now().Add(zamanAsimi)
	cx, iptal := context.WithDeadline(ctx, son)
	defer iptal()
	if c, err = d.DialContext(cx, ag, sunucu.String()); err != nil {
		return nil, nil, fmt.Errorf("düz DNS %s: %w", sunucu, err)
	}
	if t, ok := ctx.Deadline(); ok && t.Before(son) {
		son = t
	}
	c.SetDeadline(son)
	durdur := context.AfterFunc(ctx, func() { c.SetDeadline(time.Unix(1, 0)) })
	return c, func() { durdur(); c.Close() }, nil
}

// udpSor soruyu UDP ile yollar ve uygun ilk cevabı verir; uymayan paket
// sahte ya da geç kalmış sayılır, beklemeye devam edilir.
func udpSor(ctx context.Context, d *net.Dialer, sunucu netip.AddrPort, q []byte, uygun func([]byte) bool) ([]byte, error) {
	c, birak, err := baglan(ctx, rastgeleKapi(d), "udp", sunucu)
	if err != nil {
		return nil, err
	}
	defer birak()
	if _, err := c.Write(q); err != nil {
		return nil, fmt.Errorf("düz DNS %s: %w", sunucu, err)
	}
	buf := make([]byte, enCokIleti)
	for {
		n, err := c.Read(buf)
		if err != nil {
			return nil, fmt.Errorf("düz DNS %s: %w", sunucu, err)
		}
		if uygun(buf[:n]) {
			return buf[:n], nil
		}
	}
}

func tcpSor(ctx context.Context, d *net.Dialer, sunucu netip.AddrPort, q []byte, uygun func([]byte) bool) ([]byte, error) {
	c, birak, err := baglan(ctx, d, "tcp", sunucu)
	if err != nil {
		return nil, err
	}
	defer birak()
	if _, err := c.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(q))), q...)); err != nil {
		return nil, fmt.Errorf("düz DNS %s: %w", sunucu, err)
	}
	var boy [2]byte
	if _, err := io.ReadFull(c, boy[:]); err != nil {
		return nil, fmt.Errorf("düz DNS %s: %w", sunucu, err)
	}
	b := make([]byte, binary.BigEndian.Uint16(boy[:]))
	if _, err := io.ReadFull(c, b); err != nil {
		return nil, fmt.Errorf("düz DNS %s: %w", sunucu, err)
	}
	if !uygun(b) {
		return nil, fmt.Errorf("düz DNS %s: TCP cevabı soruyla eşleşmiyor", sunucu)
	}
	return b, nil
}
