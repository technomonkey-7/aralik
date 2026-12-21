package beyin

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync/atomic"
	"time"

	"aralik/internal/teshis"
	"aralik/internal/yollar"
	"aralik/internal/yontem"
)

// Yarış hataları; metinleri kullanıcıya olduğu gibi gösterilir.
var (
	ErrTunelYok  = errors.New("hiçbir yol açmadı; tünel kurulu değil")
	ErrYolYok    = errors.New("hiçbir yol açmadı; tünel de açmadı")
	errTunelYok  = errors.New("tünel kurulu değil")
	errTLSCevabi = errors.New("sunucunun ilk cevabı TLS el sıkışması değil")
)

// girdi yarış planındaki tek bir yöntemdir.
type girdi struct {
	y       yontem.Yontem
	gecikme time.Duration // yarışın başından itibaren
	// tcpYoksa: başlama anına kadar adın kendi adreslerinden birine TCP
	// kurulduysa başlamaz (engel IP'de değildir; kardeş gereksiz ve risklidir).
	tcpYoksa bool
	// sabir: TCP kurulduktan sonra ilk cevabın beklendiği süre; 0 ise bağlanma
	// ve cevap birlikte T.Sure içindedir.
	sabir time.Duration
}

// istek yarışan denemelerin ortak girdisidir.
type istek struct {
	ag, ad  string
	port    uint16
	kayit   []byte // istemcinin ClientHello'su
	ipler   []netip.Addr
	hedefli bool // ipler[0] istemcinin gittiği adrestir (bkz. BaglaHedef)
}

const (
	// kardesBekle IP engelinde kardeş sunucuya geçmeden önce beklenen süredir:
	// çoklu adres denemesi bu sürede 4 adresi de dener.
	kardesBekle = time.Second
	// adresAraligi bir adrese bağlanılamazsa sıradakine geçmeden önce beklenen
	// süredir (RFC 8305'teki gibi); cokluIPEnCok bir denemede en çok kaç adres.
	adresAraligi = 250 * time.Millisecond
	cokluIPEnCok = 4
)

// deneme tek bir yarış denemesinin sonucudur.
type deneme struct {
	y       yontem.Yontem
	c       net.Conn
	ilk     []byte // sunucudan okunan ilk baytlar (ilk bayt 0x16)
	err     error
	sure    time.Duration
	denendi bool // bağlantı kurulmaya çalışıldı (tünel yok gibi ön koşul hatası değil)
	sabirli bool // girdinin kendi sabrı vardı
}

// Bagla ad:port'a, ilk paketi kayit (istemcinin ClientHello'su) olan bir
// bağlantı kurar. Sunucudan ilk baytı 0x16 gelen ilk deneme kazanır; o
// baytlar dönen bağlantının başında okunur, diğer denemeler hemen kapatılır.
// Bilinen sitede kayıtlı yöntem hemen, ikinci aday Bekle, doğrudan Bekle+150 ms
// sonra başlar; bilinmeyen sitede doğrudan hemen, adaylar Bekle, Bekle+150,
// Bekle+300 ms'de. Çalışan deneme kalmazsa sıradaki beklemeden başlar. Ad
// kardeş tablosundaysa ve 1 sn'de adın hiçbir adresine TCP kurulamadıysa
// kardeş yolları da girer. Hepsi başarısız olursa tünel denenir. Her deneme
// adın birkaç adresine aralıklı bağlanır. Adresler şifreli DNS'ten gelir. Hafızaya
// site yazılmaz; bilinen sitenin sonucu izleyiciye bildirilir (kayıtlı yöntem
// kazandıysa başarılı) ve bir yol açıldıysa denemelerin sonuçları hat
// bilgisine işlenir (hiçbir yol açılmadıysa internet kopuk olabilir: işlenmez).
// kayit kopyalanır: Bagla döndükten sonra çağıran onu yeniden kullanabilir.
// Kayıtlı yöntem tutmadıysa site arka planda onarıma alınır (bkz. onar.go).
func (b *Beyin) Bagla(ctx context.Context, ad string, port uint16, kayit []byte) (net.Conn, Karar, error) {
	return b.BaglaHedef(ctx, ad, netip.AddrPortFrom(netip.Addr{}, port), kayit)
}

// BaglaHedef Bagla gibidir; hedef istemcinin gitmek istediği adres ve kapıdır.
// Adres geçerliyse ilk denenen odur (çalışan son adres öne geçmez), adın
// şifreli DNS'ten gelen adresleri arkasından gelir; DNS cevap vermese de hedef
// yeter. "kardes" yöntemler hedefi kullanmaz, "diger-ip" onu sona bırakır.
// Hedefte kapı yoksa 443'tür.
func (b *Beyin) BaglaHedef(ctx context.Context, ad string, hedef netip.AddrPort, kayit []byte) (net.Conn, Karar, error) {
	if len(kayit) == 0 || kayit[0] != 0x16 {
		return nil, Karar{Sebep: "ilk paket TLS değil"}, yollar.ErrTLSDegil
	}
	// Kaybeden denemeler Bagla döndükten sonra da kayit'i yazıyor olabilir
	// (bölme aralarında); çağıranın tamponu ona geri verilmiş olur.
	kayit = slices.Clone(kayit)
	ad = norm(ad)
	ag := b.ag()

	var (
		kayitli    yontem.Yontem
		kayitliVar bool
		tur        string
		siteAdi    string // kaydın adı (üst alan da olabilir): izleyici siteyi buna göre sayar
	)
	if b.D != nil {
		if s, ok := b.D.Site(ag, ad); ok {
			if y, err := yontem.Coz(s.Yontem); err == nil {
				kayitli, kayitliVar, tur, siteAdi = y, true, s.Tur, s.Ad
			}
		}
	}

	ist := istek{ag: ag, ad: ad, port: kapi(hedef), kayit: kayit, hedefli: hedef.IsValid()}
	if ist.hedefli {
		ist.ipler = b.hedefliIpler(ctx, ag, ad, hedef.Addr().Unmap())
	} else {
		var err error
		if ist.ipler, err = b.ipler(ctx, ag, ad); err != nil {
			if kayitliVar && ctx.Err() == nil {
				b.Izle().Bildir(siteAdi, false, b.simdi())
				b.onarimIste(siteAdi)
			}
			return nil, Karar{Sebep: "adres bulunamadı: " + err.Error()}, err
		}
	}

	bekle := b.bekle()
	var plan []girdi
	if kayitliVar {
		plan = append(plan, girdi{y: kayitli})
		for _, y := range b.Adaylar(ag, ad, ist.ipler[0], tur) {
			if y.Kimlik() != kayitli.Kimlik() {
				plan = append(plan, girdi{y: y, gecikme: bekle})
				break
			}
		}
		if kayitli.Kimlik() != "dogrudan" {
			plan = append(plan, girdi{y: yontem.Dogrudan(), gecikme: bekle + adayAraligi})
		}
	} else {
		plan = append(plan, girdi{y: yontem.Dogrudan(), sabir: b.Sabir})
		for i, y := range b.Adaylar(ag, ad, ist.ipler[0], "") {
			plan = append(plan, girdi{y: y, gecikme: bekle + time.Duration(i)*adayAraligi})
		}
	}
	if _, ok := teshis.KardesAdi(ad); ok {
		for _, y := range yontem.Temel() {
			if y.Hedef == "kardes" && y.Tasima != "tunel" && !slices.ContainsFunc(plan, func(g girdi) bool { return g.y.Kimlik() == y.Kimlik() }) {
				plan = append(plan, girdi{y: y, gecikme: kardesBekle, tcpYoksa: true})
			}
		}
	}
	slices.SortStableFunc(plan, func(x, y girdi) int { return int(x.gecikme - y.gecikme) })

	kazanan, biten := b.yaris(ctx, ist, plan)
	tunelDenendi := false
	for _, g := range plan {
		tunelDenendi = tunelDenendi || g.y.Tasima == "tunel"
	}
	if kazanan == nil && ctx.Err() == nil && !tunelDenendi && b.Tunel != nil {
		// Tünel son çaredir: ancak bütün diğer denemeler başarısız olunca.
		tunel := yontem.Dogrudan()
		tunel.Tasima = "tunel"
		var tb []deneme
		kazanan, tb = b.yaris(ctx, ist, []girdi{{y: tunel}})
		biten = append(biten, tb...)
	}

	if ctx.Err() != nil && kazanan == nil {
		return nil, Karar{Sebep: "bağlantı yarıda bırakıldı"}, ctx.Err()
	}

	if kayitliVar {
		tuttu := kazanan != nil && kazanan.y.Kimlik() == kayitli.Kimlik()
		b.Izle().Bildir(siteAdi, tuttu, b.simdi())
		if !tuttu {
			b.onarimIste(siteAdi) // arka planda: hat değiştiyse laboratuvar, değilse yalnız bu site
		}
	}
	// Bilinen sitede (tür biliniyorsa) ve bir yol açıldıysa sonuçlar hat bilgisine işlenir.
	if kayitliVar && tur != "" && kazanan != nil {
		var kayitlar []hatKaydi
		for _, d := range biten {
			if d.denendi {
				kayitlar = append(kayitlar, hatKaydi{kimlik: d.y.Kimlik(), ok: false})
			}
		}
		kayitlar = append(kayitlar, hatKaydi{kimlik: kazanan.y.Kimlik(), ok: true, sure: kazanan.sure})
		b.hatIsle(ag, tur, ad, kayitlar)
	}

	if kazanan == nil {
		if b.Tunel == nil {
			return nil, Karar{Sebep: ErrTunelYok.Error()}, ErrTunelYok
		}
		return nil, Karar{Sebep: ErrYolYok.Error()}, ErrYolYok
	}

	k := Karar{Yontem: kazanan.y}
	kimlik := kazanan.y.Kimlik()
	switch {
	case kayitliVar && kimlik == kayitli.Kimlik():
		k.Sebep = "kayıtlı yöntem: " + goster(kayitli)
	case kayitliVar:
		k.Sebep = fmt.Sprintf("kayıtlı yöntem (%s) açmadı; %s açtı", goster(kayitli), goster(kazanan.y))
		k.Yeni = true
	case kazanan.y.Tasima == "tunel":
		k.Sebep = "hiçbir yol açmadı; tünelden açıldı"
		k.Yeni = true
	case kimlik == "dogrudan":
		k.Sebep = "doğrudan açıldı"
	default:
		k.Sebep = "bilinmeyen site; " + kimlik + " yarışı kazandı"
		k.Yeni = true
	}
	return &onekliBaglanti{Conn: kazanan.c, onek: kazanan.ilk}, k, nil
}

func kapi(hedef netip.AddrPort) uint16 {
	if p := hedef.Port(); p != 0 {
		return p
	}
	return 443
}

// Ham hedefe yöntemsiz, düz bir TCP bağlantısı kurar (TLS olmayan akışlar
// için). Hedefin adresi geçersizse adın şifreli DNS'ten gelen adreslerine
// aralıklı bağlanır; kapı yine hedefinkidir (yoksa 443). Geçerli adres
// açılmazsa başkası denenmez: program kendi seçtiği adresin sonucunu görür.
func (b *Beyin) Ham(ctx context.Context, ad string, hedef netip.AddrPort) (net.Conn, error) {
	if b.T == nil {
		return nil, errCeviriciYok
	}
	return b.HamIle(ctx, ad, hedef, b.T.Cevir)
}

var errCeviriciYok = errors.New("bağlantı kurucu tanımlı değil")

// HamIle Ham gibidir; bağlantıyı cevir kurar.
func (b *Beyin) HamIle(ctx context.Context, ad string, hedef netip.AddrPort, cevir yollar.Cevirici) (net.Conn, error) {
	if b.T == nil || cevir == nil {
		return nil, errCeviriciYok
	}
	ad = norm(ad)
	ag := b.ag()
	liste := []netip.Addr{hedef.Addr().Unmap()}
	if !hedef.IsValid() {
		ipler, err := b.ipler(ctx, ag, ad)
		if err != nil {
			return nil, err
		}
		if liste, _, err = b.hedefler(ctx, istek{ag: ag, ad: ad, ipler: ipler}, yontem.Dogrudan()); err != nil {
			return nil, err
		}
	}
	cctx, iptal := context.WithTimeout(ctx, b.sure())
	defer iptal()
	port := kapi(hedef)
	c, _, err := b.baglan(cctx, cevir, liste, port)
	if err != nil {
		return nil, err
	}
	if port != 443 && ad != "" {
		b.hamCalisti(ag, ad)
	}
	return c, nil
}

func goster(y yontem.Yontem) string {
	switch k := y.Kimlik(); k {
	case "dogrudan":
		return "doğrudan"
	case "tunel":
		return "tünel"
	default:
		return k
	}
}

// yaris plandaki denemeleri zamanında başlatır ve ilk kazananı döner.
// biten, kazanan belli olmadan önce başarısız olan denemelerdir. Kazanan
// belli olunca (ya da ctx bitince) kalanlar iptal edilir; onların
// bağlantıları arka planda kapatılır. Öbür denemeler tükenip yalnız sabırlı
// olan kaldıysa onun cevabı beklenir; tünel varsa en çok T.Sure, çünkü o da açabilir.
func (b *Beyin) yaris(ctx context.Context, ist istek, plan []girdi) (*deneme, []deneme) {
	yctx, iptal := context.WithCancel(ctx)
	sonuclar := make(chan deneme, len(plan)) // hiçbir deneme göndermede takılmaz
	basla := time.Now()
	baslayan, calisan, sabirli := 0, 0, 0
	var sabirSonu <-chan time.Time
	var kazanan *deneme
	var biten []deneme
	var tcp atomic.Bool // adın kendi adreslerinden birine TCP kuruldu

	for {
		for baslayan < len(plan) && (calisan == 0 || time.Since(basla) >= plan[baslayan].gecikme) {
			g := plan[baslayan]
			baslayan++
			if g.tcpYoksa && tcp.Load() {
				continue
			}
			go func() { sonuclar <- b.tekDene(yctx, ist, g, &tcp) }()
			calisan++
			if g.sabir > 0 {
				sabirli++
			}
		}
		if calisan == 0 {
			break // hepsi denendi, kazanan yok
		}
		if sabirSonu == nil && b.Tunel != nil && baslayan == len(plan) && calisan == sabirli {
			z := time.NewTimer(b.sure())
			defer z.Stop()
			sabirSonu = z.C
		}
		var zaman *time.Timer
		var tik <-chan time.Time
		if baslayan < len(plan) {
			zaman = time.NewTimer(plan[baslayan].gecikme - time.Since(basla))
			tik = zaman.C
		}
		var d deneme
		geldi, bitti := false, false
		select {
		case d = <-sonuclar:
			geldi = true
		case <-tik:
		case <-sabirSonu:
			bitti = true
		case <-ctx.Done():
			bitti = true
		}
		if zaman != nil {
			zaman.Stop()
		}
		if bitti {
			break
		}
		if geldi {
			calisan--
			if d.sabirli {
				sabirli--
			}
			if d.err == nil {
				kazanan = &d
				break
			}
			biten = append(biten, d)
		}
	}
	iptal() // kaybedenleri kes
	if calisan > 0 {
		b.arka.Add(1)
		go func() {
			defer b.arka.Done()
			for range calisan {
				if d := <-sonuclar; d.c != nil {
					d.c.Close() // kazanandan sonra gelen başarılı deneme
				}
			}
		}()
	}
	return kazanan, biten
}

// tekDene tek bir yöntemle bağlanır, kayit'i yönteme göre yollar ve
// sunucunun ilk cevabını bekler. İlk bayt 0x16 ise bağlantı açık döner. TCP,
// yöntemin hedef adreslerine aralıklı kurulur (bkz. baglan); kayit yalnız
// kurulan bağlantıya yazılır. Adın kendi adresine TCP kurulunca tcp işaretlenir.
func (b *Beyin) tekDene(ctx context.Context, ist istek, g girdi, tcp *atomic.Bool) deneme {
	basla := time.Now()
	y := g.y
	d := deneme{y: y, sabirli: g.sabir > 0}
	cevir := b.T.Cevir
	sure := b.sure()
	if y.Tasima == "tunel" {
		cevir = b.Tunel
		sure *= 2 // tünel ilk kullanımda kurulurken zaman alabilir
	}
	if cevir == nil {
		d.err = errTunelYok
		return d
	}
	actx, iptal := context.WithTimeout(ctx, sure)
	defer iptal()
	adresler, sahip, err := b.hedefler(actx, ist, y)
	if err != nil {
		d.err = err
		return d
	}
	d.denendi = true
	c, ip, err := b.baglan(actx, cevir, adresler, ist.port)
	if err != nil {
		d.err = err
		return d
	}
	if tcp != nil && y.Hedef != "kardes" && y.Tasima != "tunel" {
		tcp.Store(true)
	}
	cevap := actx
	if g.sabir > 0 {
		var iptal context.CancelFunc
		cevap, iptal = context.WithTimeout(ctx, g.sabir)
		defer iptal()
	}
	// Süre dolar ya da yarış biterse bağlantı kapanır; bekleyen Read çözülür.
	dur := context.AfterFunc(cevap, func() { c.Close() })
	if err := yollar.Yolla(c, ist.kayit, y); err != nil {
		dur()
		c.Close()
		d.err = err
		return d
	}
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if !dur() {
		c.Close() // AfterFunc çalıştı: bağlantı kapandı ya da kapanıyor
		d.err = errors.Join(cevap.Err(), err)
		return d
	}
	if err != nil || n == 0 || buf[0] != 0x16 {
		c.Close()
		if err == nil {
			err = errTLSCevabi
		}
		d.err = err
		return d
	}
	d.c, d.ilk, d.sure = c, buf[:n], time.Since(basla)
	b.iyiAdres(ist.ag, sahip, ip)
	return d
}

// baglan adreslere sırayla bağlanır: ilki hemen, bağlantı adresAraligi içinde
// kurulmazsa (ya da hata verirse hemen) sıradaki de başlar. İlk kurulan kalır,
// diğerleri iptal edilip kapatılır. Superonline bazı sunucuları IP'den
// engellediği için tek adrese bağlı kalmak siteyi bir açıp bir kapatır.
func (b *Beyin) baglan(ctx context.Context, cevir yollar.Cevirici, adresler []netip.Addr, port uint16) (net.Conn, netip.Addr, error) {
	if len(adresler) == 0 {
		return nil, netip.Addr{}, errors.New("bağlanacak adres yok")
	}
	if len(adresler) == 1 {
		c, err := cevir(ctx, "tcp", netip.AddrPortFrom(adresler[0], port).String())
		return c, adresler[0], err
	}
	type sonuc struct {
		c   net.Conn
		ip  netip.Addr
		err error
	}
	dctx, iptal := context.WithCancel(ctx)
	defer iptal()
	ch := make(chan sonuc, len(adresler)) // hiçbir deneme göndermede takılmaz
	sonraki, calisan := 0, 0
	baslat := func() {
		ip := adresler[sonraki]
		sonraki++
		calisan++
		go func() {
			c, err := cevir(dctx, "tcp", netip.AddrPortFrom(ip, port).String())
			ch <- sonuc{c, ip, err}
		}()
	}
	baslat()
	zaman := time.NewTimer(adresAraligi)
	defer zaman.Stop()
	var hatalar []error
	for calisan > 0 {
		select {
		case r := <-ch:
			calisan--
			if r.err == nil {
				iptal()
				if calisan > 0 {
					b.arka.Add(1)
					go func(n int) {
						defer b.arka.Done()
						for range n {
							if x := <-ch; x.c != nil {
								x.c.Close()
							}
						}
					}(calisan)
				}
				return r.c, r.ip, nil
			}
			hatalar = append(hatalar, fmt.Errorf("%s: %w", r.ip, r.err))
		case <-zaman.C:
		}
		if sonraki < len(adresler) && dctx.Err() == nil {
			baslat()
			zaman.Reset(adresAraligi)
		}
	}
	return nil, netip.Addr{}, errors.Join(hatalar...)
}

// onekliBaglanti önce yarışta okunmuş baytları, sonra bağlantının kendisini okutur.
type onekliBaglanti struct {
	net.Conn
	onek []byte // yalnız Read'den erişilir
}

func (o *onekliBaglanti) Read(p []byte) (int, error) {
	if len(o.onek) > 0 {
		n := copy(p, o.onek)
		o.onek = o.onek[n:]
		return n, nil
	}
	return o.Conn.Read(p)
}

// CloseWrite, alttaki bağlantı destekliyorsa yazma yönünü kapatır (vekillerin
// yarım kapatması için).
func (o *onekliBaglanti) CloseWrite() error {
	if cw, ok := o.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return errors.ErrUnsupported
}
