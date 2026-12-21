package dns

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/publicsuffix"

	"aralik/internal/cozucu"
)

// Bekci motorun kendi DNS'ini yokladığı addır; cevabı kimseye sorulmaz.
const Bekci = "bekci.aralik.internal"

const (
	sahteTTL = 5 // sn; karar değişince eski sahte IP çabuk unutulsun
	// gercekTTL gerçek adreslerin en uzun ömrüdür (sn): ad engelli çıkarsa
	// program eski gerçek adreste takılı kalmasın.
	gercekTTL = 60
	// sifreliBekle şifreli DNS'in beklendiği süredir; sonra ağın cevabı kullanılır.
	sifreliBekle = 1500 * time.Millisecond

	baslikBoyu = 12
)

var (
	// aginKokleri yalnız ağın DNS'inin bildiği ya da Windows'un ağı denetlemek
	// için sorduğu adlardır (alt adlarıyla).
	aginKokleri = []string{"local", "lan", "home.arpa", "internal", "msftconnecttest.com", "msftncsi.com"}
	// tarayiciYedegi "yok" cevabı alınca tarayıcının sistem DNS'inde kaldığı adlardır.
	tarayiciYedegi = []string{"brave.cloudflare-dns.com", "doh-brave.quad9.net", "use-application-dns.net"}

	errIleticiYok = errors.New("DNS iletici tanımlı değil")
	errUymuyor    = errors.New("DNS cevabı soruyla eşleşmiyor")
	errYarim      = errors.New("DNS cevabı yarım")
)

// Cevaplayici her DNS sorusuna ne cevap verileceğine karar verir. Alanlar
// kurulduktan sonra değiştirilmemelidir; Cevapla eşzamanlı çağrılabilir.
type Cevaplayici struct {
	Tablo    *Tablo
	Ag       cozucu.Iletici // ağın kendi DNS'i
	Gizli    cozucu.Iletici // şifreli DNS, her kayıt türü
	GizliDNS func() bool    // gizlilik ayarı; nil = açık
	// Sifreli adın adreslerini şifreli DNS'ten verir (beyin.Adresler).
	Sifreli func(ctx context.Context, ad string) ([]netip.Addr, error)
	// Engelli, Temiz ve Haric adın hangi listede olduğunu söyler; ad küçük
	// harfli ve sonda noktasızdır.
	Engelli, Temiz, Haric func(ad string) bool
	// GercekIster sahte IP'yi reddeden programların adıdır: engelli olsa da
	// gerçek adresi verilir, bağlantıyı rota yakalar. nil = yok.
	GercekIster func(ad string) bool
	// DNSEngelli yalnız DNS'i engelli, doğru adresle doğrudan açılan adlardır:
	// şifreli DNS'in adresi verilir, trafikleri karttan geçmez. nil = yok.
	DNSEngelli func(ad string) bool
	TemizSil   func(ad string) // ağ, temiz sayılan ada engel adresi verdi
	SonEk      func() string   // ağın verdiği DNS son eki; boş olabilir

	Say func(ne string) // verilen cevapların türlerini sayar; nil olabilir

	// Yoklama, Bekci gibi sabit cevaplanan ikinci addır: her açılışta rastgele,
	// Windows'un DNS'ine bu sordurulur.
	Yoklama string

	kesinti kesinti
}

// soru çözülmüş bir DNS sorgusudur.
type soru struct {
	ham []byte
	bas dnsmessage.Header
	q   dnsmessage.Question
	son int    // ham içinde soru bölümünün sonu
	ad  string // küçük harfli, sonda noktasız
}

// Cevapla sorguya verilecek cevabı üretir. Cevabın kimliği ve soru bölümü
// sorgununkiyle bayt bayt aynıdır. Hata yalnız cevap verilemeyecek girdide
// döner (başlığı yarım ya da sorgu olmayan ileti).
func (c *Cevaplayici) Cevapla(ctx context.Context, sorgu []byte) ([]byte, error) {
	var p dnsmessage.Parser
	bas, err := p.Start(sorgu)
	if err != nil {
		return nil, err
	}
	if bas.Response {
		return nil, errors.New("DNS sorgusu değil")
	}
	s := &soru{ham: sorgu, bas: bas}
	if bas.OpCode != 0 {
		return s.cevap(dnsmessage.RCodeNotImplemented)
	}
	son, ok := adSonu(sorgu, baslikBoyu, false)
	if !ok || binary.BigEndian.Uint16(sorgu[4:]) != 1 {
		return s.cevap(dnsmessage.RCodeFormatError)
	}
	q, err := p.Question()
	if err != nil {
		return s.cevap(dnsmessage.RCodeFormatError)
	}
	s.q, s.son, s.ad = q, son+4, kucult(q.Name.String())
	if q.Class != dnsmessage.ClassINET {
		return s.cevap(dnsmessage.RCodeNotImplemented)
	}
	b, err := c.karar(ctx, s)
	if err != nil {
		c.say("DNS cevaplanamayan")
		return s.cevap(dnsmessage.RCodeServerFailure)
	}
	if rkod(b) == dnsmessage.RCodeNameError && !yereldeAranir(s.ad) && !slices.Contains(tarayiciYedegi, s.ad) {
		// "Ad yok" yerine "adın kaydı yok". Windows "ad yok" deyince öbür
		// kartların DNS'ini de bekler; kart açıkken onlar engelli olduğu için
		// sıradan programlar 11-13 sn takılırdı (ölçüldü, 18.12.2026).
		b[3] &^= 0xF
	}
	return b, nil
}

func (c *Cevaplayici) say(ne string) {
	if c.Say != nil {
		c.Say(ne)
	}
}

// yereldeAranir Windows'un adı DNS dışında yerel ağda da (LLMNR, mDNS) aradığını
// söyler: kesin bir cevap o aramayı durdurabilir.
func yereldeAranir(ad string) bool {
	return !strings.Contains(ad, ".") || strings.HasSuffix(ad, ".local")
}

// karar ilk uyan kuralı uygular.
func (c *Cevaplayici) karar(ctx context.Context, s *soru) ([]byte, error) {
	gizli := c.GizliDNS == nil || c.GizliDNS()
	ters, tersMi := tersAdres(s.ad)
	switch {
	case s.ad == Bekci, c.Yoklama != "" && s.ad == c.Yoklama:
		if s.q.Type == dnsmessage.TypeA {
			return s.cevap(0, s.adres(netip.AddrFrom4([4]byte{127, 0, 0, 1})))
		}
		return s.cevap(0)
	case tersMi && c.Tablo != nil && c.Tablo.Icinde(ters):
		// Sahte IP addan hesaplanır: sorulursa hangi siteye girildiği anlaşılabilir.
		return s.cevap(dnsmessage.RCodeNameError)
	case tersMi && yerelAdres(ters), c.aginAdi(s.ad):
		return s.ilet(ctx, c.Ag)
	case listede(c.Haric, s.ad):
		b, err := c.gercek(ctx, s, gizli)
		if err == nil && gizli && s.q.Type == dnsmessage.TypeA && binary.BigEndian.Uint16(b[6:]) == 0 {
			return s.ilet(ctx, c.Ag) // ad var, adresi yok: yalnız okul içinde adresi olabilir
		}
		return b, err
	case slices.Contains(tarayiciYedegi, s.ad):
		if gizli {
			return s.cevap(dnsmessage.RCodeNameError)
		}
		return c.temiz(ctx, s, gizli)
	case listede(c.GercekIster, s.ad):
		if s.q.Type == dnsmessage.TypeA {
			// Yalnız şifreli DNS: ağınki adı görürdü ve engel adresi verebilirdi.
			ipler, _ := c.sifreliAdresler(ctx, s.ad)
			var k []dnsmessage.Resource
			for _, ip := range ipler {
				if ip = ip.Unmap(); ip.Is4() && c.genel(ip) {
					k = append(k, s.adres(ip))
				}
			}
			if len(k) > 0 {
				return s.cevap(0, k...)
			}
		}
		return c.sahte(ctx, s, gizli, true) // AAAA boş: IPv6 adresi karta yönlenmez
	case listede(c.DNSEngelli, s.ad):
		// Ağın cevabı engel adresidir; şifreli DNS susarsa ona düşülmez.
		if b, err := c.gizliSor(ctx, s); err == nil && rkod(b) == dnsmessage.RCodeSuccess {
			c.say("DNS engelli siteye doğru adres")
			return b, nil
		}
		return c.sahte(ctx, s, gizli, true)
	case listede(c.Engelli, s.ad):
		return c.sahte(ctx, s, gizli, true)
	case listede(c.Temiz, s.ad):
		return c.temiz(ctx, s, gizli)
	}
	switch s.q.Type {
	case dnsmessage.TypeA, dnsmessage.TypeAAAA, dnsmessage.TypeHTTPS, dnsmessage.TypeSVCB:
		ipler, err := c.sifreliAdresler(ctx, s.ad)
		if slices.ContainsFunc(ipler, c.genel) {
			return c.sahte(ctx, s, gizli, false)
		}
		if err != nil {
			b, err := s.ilet(ctx, c.Ag)
			if err == nil && slices.ContainsFunc(adresleri(b), func(a netip.Addr) bool { return !a.IsPrivate() }) {
				err = kisalt(b, sahteTTL) // denetlenemedi, yanlış olabilir: çabuk unutulsun
			}
			return b, err
		}
		// Ad yok, yalnız yerel adresi var ya da şifreli DNS kapalı (giriş
		// sayfası): okul içi adı ve giriş sayfasını yalnız ağ bilir.
		return s.ilet(ctx, c.Ag)
	}
	return c.gercek(ctx, s, gizli) // adres taşımayan türde sahte IP'ye gerek yok
}

// sahte engelli (ya da engelli olabilecek) adın cevabıdır: programın gerçek
// adresi öğrenmediği, bağlantının karttan geçtiği hâl.
func (c *Cevaplayici) sahte(ctx context.Context, s *soru, gizli, engelli bool) ([]byte, error) {
	switch s.q.Type {
	case dnsmessage.TypeA, dnsmessage.TypeAAAA:
		var ip netip.Addr
		if c.Tablo != nil {
			ip = c.Tablo.al(s.ad, engelli)
		}
		if !ip.IsValid() {
			return c.gercek(ctx, s, gizli) // tablo dolu
		}
		if s.q.Type == dnsmessage.TypeAAAA {
			return s.cevap(0)
		}
		c.say("DNS karta yönlendirilen")
		return s.cevap(0, s.adres(ip))
	case dnsmessage.TypeHTTPS, dnsmessage.TypeSVCB:
		kaynak := c.Ag
		if gizli {
			kaynak = c.Gizli
			if !c.sifreliVar() {
				return s.cevap(0)
			}
		}
		// Bu kayıt olmadan da site açılır: alınamazsa ad ağa açık sorulmaz.
		cx, iptal := context.WithTimeout(ctx, sifreliBekle)
		defer iptal()
		b, err := s.ilet(cx, kaynak)
		if err == nil {
			if k, err := ipucsuz(b); err == nil {
				return s.cevap(0, k...)
			}
		} else if gizli && cx.Err() != nil && ctx.Err() == nil {
			c.sifreliGecikti()
		}
		return s.cevap(0)
	}
	return c.gercek(ctx, s, gizli)
}

// temiz engelsiz olduğu bilinen adın cevabıdır. Ağ artık engel adresi
// veriyorsa ad listeden düşer ve sahte IP verilir.
func (c *Cevaplayici) temiz(ctx context.Context, s *soru, gizli bool) ([]byte, error) {
	b, err := c.gercek(ctx, s, gizli)
	if err != nil || !c.zehirli(ctx, s.ad, b) {
		c.say("DNS engelsiz siteye gerçek adres")
		return b, err
	}
	c.say("DNS ağdan engel adresi geldi")
	if c.TemizSil != nil {
		c.TemizSil(s.ad)
	}
	return c.sahte(ctx, s, gizli, false)
}

// gercek adın asıl cevabını verir: gizlilik açıkken şifreli DNS'ten, o "yok"
// ya da hata derse ağdan.
func (c *Cevaplayici) gercek(ctx context.Context, s *soru, gizli bool) ([]byte, error) {
	if !gizli {
		return s.iletKisa(ctx, c.Ag, gercekTTL)
	}
	b, err := c.gizliSor(ctx, s)
	if err == nil && rkod(b) == dnsmessage.RCodeSuccess {
		return b, nil
	}
	a, agErr := s.iletKisa(ctx, c.Ag, gercekTTL)
	if err != nil {
		return a, agErr
	}
	if agErr != nil || rkod(a) != dnsmessage.RCodeSuccess && rkod(a) != dnsmessage.RCodeNameError {
		return b, nil
	}
	return a, nil
}

// gizliSor soruyu yalnız şifreli DNS'e sorar.
func (c *Cevaplayici) gizliSor(ctx context.Context, s *soru) ([]byte, error) {
	if !c.sifreliVar() {
		return nil, errSifreliKesik
	}
	cx, iptal := context.WithTimeout(ctx, sifreliBekle)
	defer iptal()
	b, err := s.iletKisa(cx, c.Gizli, gercekTTL)
	if err != nil && cx.Err() != nil && ctx.Err() == nil {
		c.sifreliGecikti()
	}
	return b, err
}

// zehirli temiz sayılan adın cevabında engel adresi olup olmadığını söyler.
// Loopback, 0.0.0.0 ve BTK adresi yeter. Özel adres ancak şifreli DNS başka bir
// adres verebiliyorsa engeldir: giriş sayfası da özel adres döner.
func (c *Cevaplayici) zehirli(ctx context.Context, ad string, b []byte) bool {
	ipler := adresleri(b)
	supheli := false
	for _, a := range ipler {
		if a.IsLoopback() || a.IsUnspecified() || cozucu.Zehirli([]netip.Addr{a}, nil) {
			return true
		}
		supheli = supheli || cozucu.EngelMi(a)
	}
	if !supheli {
		return false
	}
	dogru, _ := c.sifreliAdresler(ctx, ad)
	return cozucu.Zehirli(ipler, dogru)
}

// sifreliAdresler adın şifreli DNS'teki adresleridir.
func (c *Cevaplayici) sifreliAdresler(ctx context.Context, ad string) ([]netip.Addr, error) {
	if c.Sifreli == nil {
		return nil, errIleticiYok
	}
	if !c.sifreliVar() {
		return nil, errSifreliKesik
	}
	cx, iptal := context.WithTimeout(ctx, sifreliBekle)
	defer iptal()
	l, err := c.Sifreli(cx, ad)
	if err != nil && cx.Err() != nil && ctx.Err() == nil {
		c.sifreliGecikti()
	}
	return l, err
}

// genel adresin internette erişilebilir olup olmadığını söyler.
func (c *Cevaplayici) genel(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !cozucu.EngelMi(a) && (c.Tablo == nil || !c.Tablo.Icinde(a))
}

// aginAdi adın yalnız ağın DNS'ine sorulacak türden olup olmadığını söyler.
func (c *Cevaplayici) aginAdi(ad string) bool {
	if !strings.Contains(ad, ".") {
		return true
	}
	if slices.ContainsFunc(aginKokleri, func(kok string) bool { return altinda(ad, kok) }) {
		return true
	}
	if c.SonEk == nil {
		return false
	}
	ek := strings.Trim(kucult(c.SonEk()), ".")
	if ek == "" || !altinda(ad, ek) {
		return false
	}
	// Son eki ağ seçer: "com" derse bütün .com adları ona açık sorulurdu.
	uzanti, resmi := publicsuffix.PublicSuffix(ek)
	return uzanti != ek || !resmi && !strings.Contains(ek, ".")
}

func listede(f func(string) bool, ad string) bool { return f != nil && f(ad) }

// altinda ad, kökün kendisi ya da alt adı mı (tam etiket).
func altinda(ad, kok string) bool {
	on, ok := strings.CutSuffix(ad, kok)
	return ok && (on == "" || strings.HasSuffix(on, "."))
}

// yerelAdres adresin yalnız bu ağda ya da bu bilgisayarda anlamlı olduğunu söyler.
func yerelAdres(a netip.Addr) bool {
	return a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || cozucu.EngelMi(a)
}

// tersAdres ters kayıt adının (in-addr.arpa, ip6.arpa) gösterdiği adrestir;
// eksik etiketler sıfır sayılır (10.in-addr.arpa → 10.0.0.0).
func tersAdres(ad string) (netip.Addr, bool) {
	sondan := func(on string, taban, bit, enCok int) (l []byte) {
		e := strings.Split(on, ".")
		for i := len(e) - 1; i >= 0 && len(l) < enCok; i-- {
			n, err := strconv.ParseUint(e[i], taban, bit)
			if err != nil {
				break
			}
			l = append(l, byte(n))
		}
		return l
	}
	if on, ok := strings.CutSuffix(ad, ".in-addr.arpa"); ok {
		l := sondan(on, 10, 8, 4)
		var b [4]byte
		copy(b[:], l)
		return netip.AddrFrom4(b), len(l) > 0
	}
	if on, ok := strings.CutSuffix(ad, ".ip6.arpa"); ok {
		l := sondan(on, 16, 4, 32)
		var b [16]byte
		for i, n := range l {
			b[i/2] |= n << (4 * (1 - i%2))
		}
		return netip.AddrFrom16(b), len(l) > 0
	}
	return netip.Addr{}, false
}

// ---- ileti ----

// cevap sorunun verilen kod ve kayıtlarla cevabını paketler.
func (s *soru) cevap(kod dnsmessage.RCode, k ...dnsmessage.Resource) ([]byte, error) {
	m := dnsmessage.Message{
		Header: dnsmessage.Header{
			ID: s.bas.ID, Response: true, OpCode: s.bas.OpCode, RCode: kod,
			RecursionDesired: s.bas.RecursionDesired, RecursionAvailable: true, CheckingDisabled: s.bas.CheckingDisabled,
		},
		Answers: k,
	}
	if s.son > 0 {
		m.Questions = []dnsmessage.Question{s.q}
	}
	return m.Pack()
}

// adres sorulan adın sahteTTL'li A kaydıdır.
func (s *soru) adres(ip netip.Addr) dnsmessage.Resource {
	return dnsmessage.Resource{
		Header: dnsmessage.ResourceHeader{Name: s.q.Name, Class: dnsmessage.ClassINET, TTL: sahteTTL},
		Body:   &dnsmessage.AResource{A: ip.As4()},
	}
}

// ilet soruyu olduğu gibi yollar. Cevap soruyla eşleşmiyorsa hatadır; eşleşiyorsa
// kimliği ve sorusu (adın yazılışı dahil) sorgununkiyle değiştirilip aynen döner.
func (s *soru) ilet(ctx context.Context, i cozucu.Iletici) ([]byte, error) {
	if i == nil {
		return nil, errIleticiYok
	}
	b, err := i.Ilet(ctx, s.ham)
	if err != nil {
		return nil, err
	}
	son, ok := adSonu(b, baslikBoyu, false)
	if !ok || son+4 != s.son || b[2]&0x80 == 0 || binary.BigEndian.Uint16(b[4:]) != 1 ||
		!bytes.Equal(b[son:son+4], s.ham[son:son+4]) ||
		kucult(string(b[baslikBoyu:son])) != kucult(string(s.ham[baslikBoyu:son])) {
		return nil, errUymuyor
	}
	b = slices.Clone(b)
	copy(b, s.ham[:2])
	copy(b[baslikBoyu:], s.ham[baslikBoyu:s.son])
	return b, nil
}

// iletKisa, ilet gibidir; kayıtların ömrünü enCok saniyeyle sınırlar.
func (s *soru) iletKisa(ctx context.Context, i cozucu.Iletici, enCok uint32) ([]byte, error) {
	b, err := s.ilet(ctx, i)
	if err != nil {
		return nil, err
	}
	if err := kisalt(b, enCok); err != nil {
		return nil, err
	}
	return b, nil
}

// kisalt iletideki kayıtların ömrünü yerinde enCok saniyeye indirir.
func kisalt(b []byte, enCok uint32) error {
	return kayitlar(b, func(_ bool, tur dnsmessage.Type, ttl, _ []byte) {
		// OPT kaydının TTL alanı süre değil, bayraktır.
		if tur != dnsmessage.TypeOPT && binary.BigEndian.Uint32(ttl) > enCok {
			binary.BigEndian.PutUint32(ttl, enCok)
		}
	})
}

// adresleri cevap bölümündeki A ve AAAA adresleridir.
func adresleri(b []byte) (ipler []netip.Addr) {
	_ = kayitlar(b, func(cevapta bool, tur dnsmessage.Type, _, veri []byte) {
		if a, ok := netip.AddrFromSlice(veri); ok && cevapta && (tur == dnsmessage.TypeA || tur == dnsmessage.TypeAAAA) {
			ipler = append(ipler, a.Unmap())
		}
	})
	return ipler
}

func rkod(b []byte) dnsmessage.RCode { return dnsmessage.RCode(b[3] & 0xF) }

// adSonu i'de başlayan adın bittiği yeri verir; ardında tür ve sınıf için 4
// bayt olmalıdır. Sıkıştırma işaretçisi yalnız izin varsa kabul edilir.
func adSonu(b []byte, i int, isaretci bool) (int, bool) {
	for i < len(b) {
		switch n := int(b[i]); {
		case n == 0:
			return i + 1, i+1+4 <= len(b)
		case n < 64:
			i += 1 + n
		case n >= 0xC0 && isaretci:
			return i + 2, i+2+4 <= len(b)
		default:
			return 0, false
		}
	}
	return 0, false
}

// kayitlar iletideki her kaydı, yeniden paketlemeden, yerinde gezer: ttl ve
// veri b'nin içini gösterir. cevapta kaydın cevap bölümünde olduğunu söyler.
func kayitlar(b []byte, f func(cevapta bool, tur dnsmessage.Type, ttl, veri []byte)) error {
	i, ok := adSonu(b, baslikBoyu, false)
	if !ok {
		return errYarim
	}
	i += 4
	cevap := int(binary.BigEndian.Uint16(b[6:]))
	hepsi := cevap + int(binary.BigEndian.Uint16(b[8:])) + int(binary.BigEndian.Uint16(b[10:]))
	for n := range hepsi {
		if i, ok = adSonu(b, i, true); !ok || i+10 > len(b) {
			return errYarim
		}
		veri := i + 10
		son := veri + int(binary.BigEndian.Uint16(b[i+8:]))
		if son > len(b) {
			return errYarim
		}
		f(n < cevap, dnsmessage.Type(binary.BigEndian.Uint16(b[i:])), b[i+4:i+8], b[veri:son])
		i = son
	}
	return nil
}

// ---- HTTPS ve SVCB ----

// ipucsuz cevaptaki HTTPS ve SVCB kayıtlarını IP ipuçları ve h3 olmadan verir.
// CNAME dışındaki öbür kayıtlar alınmaz: ek bölümde gerçek adres gelebilir.
func ipucsuz(b []byte) ([]dnsmessage.Resource, error) {
	var p dnsmessage.Parser
	bas, err := p.Start(b)
	if err != nil {
		return nil, err
	}
	if bas.RCode != dnsmessage.RCodeSuccess {
		return nil, errUymuyor
	}
	if err := p.SkipAllQuestions(); err != nil {
		return nil, err
	}
	var out []dnsmessage.Resource
	for {
		h, err := p.AnswerHeader()
		if errors.Is(err, dnsmessage.ErrSectionDone) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		h.TTL = min(h.TTL, gercekTTL)
		var govde dnsmessage.ResourceBody
		switch h.Type {
		case dnsmessage.TypeCNAME:
			r, e := p.CNAMEResource()
			govde, err = &r, e
		case dnsmessage.TypeHTTPS:
			r, e := p.HTTPSResource()
			if e == nil && !ayikla(&r.SVCBResource) {
				continue
			}
			govde, err = &r, e
		case dnsmessage.TypeSVCB:
			r, e := p.SVCBResource()
			if e == nil && !ayikla(&r) {
				continue
			}
			govde, err = &r, e
		default:
			if err := p.SkipAnswer(); err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, dnsmessage.Resource{Header: h, Body: govde})
	}
}

// ayikla kayıttan IP ipuçlarını ve h3'ü çıkarır; gerisi (ECH dahil) bayt bayt
// kalır. Kayıt bozuksa ya da geriye kullanılabilir protokol kalmıyorsa false.
func ayikla(r *dnsmessage.SVCBResource) bool {
	if v, ok := r.GetParam(dnsmessage.SVCParamALPN); ok {
		kalan, ok := h3suz(v)
		if !ok {
			return false
		}
		if len(kalan) > 0 {
			r.SetParam(dnsmessage.SVCParamALPN, kalan)
		} else {
			if _, ok := r.GetParam(dnsmessage.SVCParamNoDefaultALPN); ok {
				return false // yalnız h3 sunuyor
			}
			r.DeleteParam(dnsmessage.SVCParamALPN)
		}
	}
	r.DeleteParam(dnsmessage.SVCParamIPv4Hint)
	r.DeleteParam(dnsmessage.SVCParamIPv6Hint)
	// Zorunlu listesindeki bir anahtar kayıtta yoksa kayıt geçersiz sayılır (RFC 9460, 8).
	v, ok := r.GetParam(dnsmessage.SVCParamMandatory)
	if !ok {
		return true
	}
	if len(v)%2 != 0 {
		return false
	}
	var kalan []byte
	for i := 0; i < len(v); i += 2 {
		switch k := dnsmessage.SVCParamKey(binary.BigEndian.Uint16(v[i:])); k {
		case dnsmessage.SVCParamALPN, dnsmessage.SVCParamIPv4Hint, dnsmessage.SVCParamIPv6Hint:
			if _, ok := r.GetParam(k); !ok {
				continue
			}
		}
		kalan = append(kalan, v[i:i+2]...)
	}
	if len(kalan) > 0 {
		r.SetParam(dnsmessage.SVCParamMandatory, kalan)
	} else {
		r.DeleteParam(dnsmessage.SVCParamMandatory)
	}
	return true
}

// h3suz alpn değerinden h3 ve taslaklarını (h3-29) çıkarır; değer bozuksa false.
func h3suz(v []byte) ([]byte, bool) {
	var kalan []byte
	for len(v) > 0 {
		n := 1 + int(v[0])
		if n == 1 || n > len(v) {
			return nil, false
		}
		if ad := string(v[1:n]); ad != "h3" && !strings.HasPrefix(ad, "h3-") {
			kalan = append(kalan, v[:n]...)
		}
		v = v[n:]
	}
	return kalan, true
}
