package dns

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

const (
	tA     = dnsmessage.TypeA
	tAAAA  = dnsmessage.TypeAAAA
	tHTTPS = dnsmessage.TypeHTTPS
	tSVCB  = dnsmessage.TypeSVCB
	tTXT   = dnsmessage.TypeTXT
	tPTR   = dnsmessage.TypePTR

	yokKodu  = dnsmessage.RCodeNameError
	hataKodu = dnsmessage.RCodeServerFailure
)

var errKapali = errors.New("kapalı")

type ileticiIslevi func(context.Context, []byte) ([]byte, error)

func (f ileticiIslevi) Ilet(ctx context.Context, q []byte) ([]byte, error) { return f(ctx, q) }

func soruKur(t testing.TB, ad string, tur dnsmessage.Type) []byte {
	t.Helper()
	m := dnsmessage.Message{
		Header:    dnsmessage.Header{ID: 0xBEEF, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName(ad + "."), Type: tur, Class: dnsmessage.ClassINET}},
	}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func coz(b []byte) dnsmessage.Message {
	var m dnsmessage.Message
	if err := m.Unpack(b); err != nil {
		panic(err)
	}
	return m
}

func paketle(m dnsmessage.Message) []byte {
	b, err := m.Pack()
	if err != nil {
		panic(err)
	}
	return b
}

// cevapKur sorguya verilen kodla ve kayıtlarla cevap paketler.
func cevapKur(sorgu []byte, kod dnsmessage.RCode, k ...dnsmessage.Resource) []byte {
	m := coz(sorgu)
	m.Response, m.RecursionAvailable, m.RCode, m.Answers = true, true, kod, k
	return paketle(m)
}

func kayitBasi(ad string, ttl uint32) dnsmessage.ResourceHeader {
	return dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName(ad + "."), Class: dnsmessage.ClassINET, TTL: ttl}
}

func adresKaydi(ad, ip string, ttl uint32) dnsmessage.Resource {
	a := netip.MustParseAddr(ip)
	if a.Is4() {
		return dnsmessage.Resource{Header: kayitBasi(ad, ttl), Body: &dnsmessage.AResource{A: a.As4()}}
	}
	return dnsmessage.Resource{Header: kayitBasi(ad, ttl), Body: &dnsmessage.AAAAResource{AAAA: a.As16()}}
}

// dnsSunucu sahte bir ileticidir: kendisine sorulanları tutar.
type dnsSunucu struct {
	mu      sync.Mutex
	sorulan []string
	cevap   ileticiIslevi
}

func (s *dnsSunucu) Ilet(ctx context.Context, sorgu []byte) ([]byte, error) {
	q := coz(sorgu).Questions[0]
	s.mu.Lock()
	s.sorulan = append(s.sorulan, q.Type.String()+" "+q.Name.String())
	s.mu.Unlock()
	return s.cevap(ctx, sorgu)
}

func (s *dnsSunucu) sayi() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sorulan)
}

func sabit(kod dnsmessage.RCode, k ...dnsmessage.Resource) ileticiIslevi {
	return func(_ context.Context, q []byte) ([]byte, error) { return cevapKur(q, kod, k...), nil }
}

func ham(b []byte) ileticiIslevi {
	return func(context.Context, []byte) ([]byte, error) { return slices.Clone(b), nil }
}

func kapali(context.Context, []byte) ([]byte, error) { return nil, errKapali }

// hepAyni her A sorusuna ip'yi verir, öbür türlere boş döner.
func hepAyni(ip string) ileticiIslevi {
	return func(_ context.Context, b []byte) ([]byte, error) {
		q := coz(b).Questions[0]
		if q.Type != tA {
			return cevapKur(b, 0), nil
		}
		return cevapKur(b, 0, adresKaydi(strings.TrimSuffix(q.Name.String(), "."), ip, 3600)), nil
	}
}

const (
	agIP    = "93.184.215.14"
	gizliIP = "151.101.1.1"
)

// duzen sınanan Cevaplayici ve çevresidir. Ağın DNS'i her ada agIP, şifreli
// DNS gizliIP der.
type duzen struct {
	*Cevaplayici
	ag, gizli *dnsSunucu
	acik      bool              // GizliDNS
	sifreli   map[string]string // ad → adres; "" = hata; yoksa gizliIP
	silinen   []string
}

func yeniDuzen() *duzen {
	d := &duzen{ag: &dnsSunucu{cevap: hepAyni(agIP)}, gizli: &dnsSunucu{cevap: hepAyni(gizliIP)}, acik: true, sifreli: map[string]string{}}
	son := func(kok string) func(string) bool {
		return func(ad string) bool { return ad == kok || strings.HasSuffix(ad, "."+kok) }
	}
	d.Cevaplayici = &Cevaplayici{
		Tablo: YeniTablo(aralik, nil), Ag: d.ag, Gizli: d.gizli,
		GizliDNS: func() bool { return d.acik },
		Sifreli: func(_ context.Context, ad string) ([]netip.Addr, error) {
			ip, ok := d.sifreli[ad]
			if !ok {
				ip = gizliIP
			}
			if ip == "" {
				return nil, errKapali
			}
			return []netip.Addr{netip.MustParseAddr(ip)}, nil
		},
		Engelli: son("engelli.test"), Temiz: son("temiz.test"), Haric: son("haric.test"),
		TemizSil: func(ad string) { d.silinen = append(d.silinen, ad) },
		SonEk:    func() string { return "okul.test" },
	}
	return d
}

// sor soruyu sorar, kimliği ve soru bölümünü denetler, çözülmüş cevabı verir.
func (d *duzen) sor(t testing.TB, ad string, tur dnsmessage.Type) dnsmessage.Message {
	t.Helper()
	q := soruKur(t, ad, tur)
	b, err := d.Cevapla(context.Background(), q)
	if err != nil {
		t.Fatalf("%s %v: %v", ad, tur, err)
	}
	if len(b) < len(q) || !bytes.Equal(b[:2], q[:2]) || !bytes.Equal(b[12:len(q)], q[12:]) {
		t.Fatalf("%s %v: kimlik ve soru aynı dönmeli\n%x\n%x", ad, tur, q, b)
	}
	m := coz(b)
	if !m.Response {
		t.Fatalf("%s %v: cevap biti yok: %x", ad, tur, b)
	}
	return m
}

// ilkIP cevabın ilk adresini verir.
func ilkIP(m dnsmessage.Message) string {
	for _, r := range m.Answers {
		switch b := r.Body.(type) {
		case *dnsmessage.AResource:
			return netip.AddrFrom4(b.A).String()
		case *dnsmessage.AAAAResource:
			return netip.AddrFrom16(b.AAAA).String()
		}
	}
	return ""
}

func bosMu(m dnsmessage.Message) bool { return len(m.Answers) == 0 && m.RCode == 0 }

// sahteMi ad sorulunca sahte IP'sinin 5 sn'lik TTL ile geldiğini denetler.
func (d *duzen) sahteMi(t testing.TB, ad string) {
	t.Helper()
	m := d.sor(t, ad, tA)
	if len(m.Answers) != 1 || ilkIP(m) == "" {
		t.Fatalf("%s: tek adres beklenir: %+v", ad, m)
	}
	if g, ok := d.Tablo.Ad(netip.MustParseAddr(ilkIP(m))); !ok || g != strings.ToLower(ad) {
		t.Fatalf("%s: sahte IP beklenir, gelen %v (%q)", ad, ilkIP(m), g)
	}
	if ttl := m.Answers[0].Header.TTL; ttl != 5 {
		t.Fatalf("%s: TTL 5 beklenir: %d", ad, ttl)
	}
}

func TestBekciAdi(t *testing.T) {
	d := yeniDuzen()
	if a := ilkIP(d.sor(t, "Bekci.Aralik.internal", tA)); a != "127.0.0.1" {
		t.Errorf("bekçi = %q", a)
	}
	if m := d.sor(t, Bekci, tAAAA); !bosMu(m) {
		t.Errorf("bekçinin IPv6'sı olmaz: %+v", m)
	}
	if d.ag.sayi()+d.gizli.sayi() != 0 {
		t.Error("bekçi kimseye sorulmamalı")
	}
}

func TestYerelAdlar(t *testing.T) {
	for _, ad := range []string{
		"yazici", "nas.local", "modem.lan", "x.home.arpa", "y.internal", "okul.test", "ic.OKUL.test",
		"1.1.168.192.in-addr.arpa", "10.in-addr.arpa", "5.4.20.172.in-addr.arpa", "1.0.0.127.in-addr.arpa",
		"9.1.64.100.in-addr.arpa", "3.2.254.169.in-addr.arpa", "b._dns-sd._udp.0.1.168.192.in-addr.arpa",
		"1." + strings.Repeat("0.", 31) + "ip6.arpa", "a.b.8.e.f.ip6.arpa", "d.f.ip6.arpa",
		"msftconnecttest.com", "www.msftconnecttest.com", "dns.msftncsi.com",
	} {
		d := yeniDuzen()
		if m := d.sor(t, ad, tA); ilkIP(m) != agIP || m.Answers[0].Header.TTL != 3600 {
			t.Errorf("%s: ağın cevabı aynen beklenir: %+v", ad, m)
		}
		if d.gizli.sayi() != 0 || d.ag.sayi() != 1 {
			t.Errorf("%s: yalnız ağa sorulmalı (ağ %d, şifreli %d)", ad, d.ag.sayi(), d.gizli.sayi())
		}
	}
	for _, ad := range []string{"xokul.test", "okul.test.com", "local.com", "8.8.8.8.in-addr.arpa",
		"1.1.32.172.in-addr.arpa", "8.b.d.0.1.0.0.2.ip6.arpa", "xmsftconnecttest.com"} {
		d := yeniDuzen()
		d.sor(t, ad, tPTR)
		if d.ag.sayi() != 0 {
			t.Errorf("%s ağa sorulmamalı", ad)
		}
	}
}

// Ağ, son ek olarak herkesin kullandığı bir uzantı verirse her adı kendine çekmemeli.
func TestSonEkGenelUzanti(t *testing.T) {
	for _, ek := range []string{"", ".", "com", "com.tr", "COM.", "github.io"} {
		d := yeniDuzen()
		d.SonEk = func() string { return ek }
		d.sahteMi(t, "site.com")
		d.sahteMi(t, "site.com.tr")
		if d.ag.sayi() != 0 {
			t.Errorf("son ek %q: ağa soruldu", ek)
		}
	}
	for ek, ad := range map[string]string{"home": "modem.home", ".Superonline.net.": "modem.superonline.net"} {
		d := yeniDuzen()
		d.SonEk = func() string { return ek }
		if a := ilkIP(d.sor(t, ad, tA)); a != agIP {
			t.Errorf("son ek %q: ağa sorulmalı: %s", ek, a)
		}
	}
}

// Sahte IP addan hesaplandığı için ters sorusu da dışarı çıkmamalı.
func TestSahteTersSorulmaz(t *testing.T) {
	d := yeniDuzen()
	if m := d.sor(t, "7.6.18.198.in-addr.arpa", tPTR); !bosMu(m) {
		t.Errorf("yok cevabı beklenir: %v", m.RCode)
	}
	if d.ag.sayi()+d.gizli.sayi() != 0 {
		t.Error("kimseye sorulmamalı")
	}
}

func TestHaric(t *testing.T) {
	d := yeniDuzen()
	d.Engelli = func(string) bool { return true }
	if a := ilkIP(d.sor(t, "www.haric.test", tA)); a != gizliIP {
		t.Errorf("hariç ad şifreli DNS'ten gerçek adresini almalı: %s", a)
	}
	d.acik = false
	if a := ilkIP(d.sor(t, "www.haric.test", tA)); a != agIP {
		t.Errorf("gizlilik kapalıyken ağın cevabı: %s", a)
	}
	d.ag.cevap = sabit(0, adresKaydi("www.haric.test", "127.0.0.1", 60))
	if a := ilkIP(d.sor(t, "www.haric.test", tA)); a != "127.0.0.1" || len(d.silinen) != 0 {
		t.Errorf("hariç ada hiçbir koşulda sahte IP verilmez: %s", a)
	}
}

func TestTarayiciYedegi(t *testing.T) {
	for _, ad := range []string{"brave.cloudflare-dns.com", "doh-brave.quad9.net", "use-application-dns.net"} {
		d := yeniDuzen()
		d.Temiz = func(string) bool { return true }
		if m := d.sor(t, ad, tA); m.RCode != yokKodu || d.ag.sayi()+d.gizli.sayi() != 0 {
			t.Errorf("%s: gizlilik açıkken yok denmeli: %v", ad, m.RCode)
		}
		d.acik = false
		if a := ilkIP(d.sor(t, ad, tA)); a != agIP {
			t.Errorf("%s: gizlilik kapalıyken engellenmemeli: %s", ad, a)
		}
		d.Temiz = nil
		if a := ilkIP(d.sor(t, ad, tA)); a != agIP {
			t.Errorf("%s: gizlilik kapalıyken listede olmasa da temiz gibi: %s", ad, a)
		}
		d.acik, d.Haric = true, func(string) bool { return true }
		if a := ilkIP(d.sor(t, ad, tA)); a != gizliIP {
			t.Errorf("%s: hariç tutulmuşsa engellenmemeli: %s", ad, a)
		}
	}
}

func TestEngelliAd(t *testing.T) {
	d := yeniDuzen()
	d.sahteMi(t, "WwW.Engelli.TEST")
	if m := d.sor(t, "www.engelli.test", tAAAA); !bosMu(m) {
		t.Errorf("AAAA boş dönmeli: %+v", m)
	}
	if d.ag.sayi()+d.gizli.sayi() != 0 {
		t.Error("engelli adın adresi kimseye sorulmamalı")
	}
	d.gizli.cevap = sabit(0, dnsmessage.Resource{Header: kayitBasi("engelli.test", 3600), Body: &dnsmessage.TXTResource{TXT: []string{"v=spf1"}}})
	if m := d.sor(t, "engelli.test", tTXT); len(m.Answers) != 1 || m.Answers[0].Header.TTL != 60 || d.ag.sayi() != 0 {
		t.Errorf("öbür türler temiz gibi geçmeli: %+v", m)
	}
}

func TestDNSEngelliAd(t *testing.T) {
	// Yalnız DNS'i engelli sitenin doğru adresi verilir: trafiği karttan geçmesin.
	const ad = "www.engelli.test"
	for _, acik := range []bool{true, false} {
		d := yeniDuzen()
		d.acik = acik
		d.DNSEngelli = func(a string) bool { return a == ad }
		if m := d.sor(t, ad, tA); ilkIP(m) != gizliIP || m.Answers[0].Header.TTL != 60 {
			t.Errorf("gizli DNS %v: şifreli DNS'in adresi beklenir: %+v", acik, m)
		}
		d.sahteMi(t, "engelli.test")
		// Ağın cevabı engel adresidir: şifreli DNS susarsa ona düşülmez.
		for _, f := range []ileticiIslevi{kapali, sabit(hataKodu), sabit(yokKodu)} {
			d.gizli.cevap = f
			d.sahteMi(t, ad)
		}
		if n := d.ag.sayi(); n != 0 {
			t.Errorf("gizli DNS %v: ağın DNS'ine %d kez soruldu", acik, n)
		}
	}
}

func TestTemizAd(t *testing.T) {
	const ad = "www.temiz.test"
	d := yeniDuzen()
	if m := d.sor(t, ad, tA); ilkIP(m) != gizliIP || m.Answers[0].Header.TTL != 60 {
		t.Errorf("gerçek adres en çok 60 sn'lik TTL ile dönmeli: %+v", m)
	}
	if d.ag.sayi() != 0 {
		t.Error("gizlilik açıkken ağa sorulmamalı")
	}
	for neden, f := range map[string]ileticiIslevi{"hata": kapali, "hata kodu": sabit(hataKodu), "yok": sabit(yokKodu)} {
		d.gizli.cevap = f
		if m := d.sor(t, ad, tA); ilkIP(m) != agIP || m.Answers[0].Header.TTL != 60 {
			t.Errorf("şifreli DNS'ten %s: ağın cevabı beklenir: %+v", neden, m)
		}
	}
	d.gizli.cevap = sabit(yokKodu)
	for neden, f := range map[string]ileticiIslevi{"hata": kapali, "hata kodu": sabit(hataKodu)} {
		d.ag.cevap = f
		if m := d.sor(t, ad, tA); !bosMu(m) {
			t.Errorf("ağdan %s: şifreli DNS'in yok cevabı beklenir: %v", neden, m.RCode)
		}
	}
	d.gizli.cevap, d.ag.cevap = kapali, kapali
	if m := d.sor(t, ad, tA); m.RCode != hataKodu {
		t.Errorf("ikisi de kapalıysa SERVFAIL: %v", m.RCode)
	}
}

// Paketleyicinin bilmediği kayıtlar (RRSIG) ve adların yazılışı bozulmadan geçmeli.
func TestTemizHamGecer(t *testing.T) {
	q := soruKur(t, "Www.Temiz.test", tA)
	imza := dnsmessage.Resource{Header: kayitBasi("www.temiz.test", 30),
		Body: &dnsmessage.UnknownResource{Type: 46, Data: []byte{0, 1, 13, 3, 0, 0, 0, 30, 0xC0, 0x0C, 9, 9}}}
	asil := cevapKur(q, 0, adresKaydi("www.temiz.test", gizliIP, 30), imza)
	kucukSorulu := slices.Clone(asil)
	copy(kucukSorulu[12:], bytes.ToLower(asil[12:28])) // soruyu küçük harfle yansıtan sunucu
	d := yeniDuzen()
	d.gizli.cevap = ham(kucukSorulu)
	b, err := d.Cevapla(context.Background(), q)
	if err != nil || !bytes.Equal(b, asil) {
		t.Fatalf("cevap bayt bayt aynı, soru asıl yazılışıyla dönmeli: %v\n%x\n%x", err, asil, b)
	}
	// TTL kısaltılırken gerisi ve OPT kaydı (TTL alanı bayrak taşır) değişmez.
	m := coz(cevapKur(q, 0, adresKaydi("www.temiz.test", gizliIP, 0xFFFFFFFF), imza))
	var opt dnsmessage.ResourceHeader
	if err := opt.SetEDNS0(1232, 0, true); err != nil {
		t.Fatal(err)
	}
	m.Additionals = []dnsmessage.Resource{{Header: opt, Body: &dnsmessage.OPTResource{}}}
	asil = paketle(m)
	beklenen := slices.Clone(asil)
	binary.BigEndian.PutUint32(beklenen[bytes.Index(asil, []byte{0xFF, 0xFF, 0xFF, 0xFF}):], 60)
	d.gizli.cevap = ham(asil)
	if b, err = d.Cevapla(context.Background(), q); err != nil || !bytes.Equal(b, beklenen) {
		t.Fatalf("yalnız TTL değişmeli: %v\n%x\n%x", err, beklenen, b)
	}
}

func TestBilinmeyen(t *testing.T) {
	const ad = "www.yeni.test"
	d := yeniDuzen()
	d.sahteMi(t, ad)
	if m := d.sor(t, ad, tAAAA); !bosMu(m) {
		t.Errorf("AAAA engelli gibi boş dönmeli: %+v", m)
	}
	d.gizli.cevap = sabit(0, servisKaydi(ad, tHTTPS))
	if m := d.sor(t, ad, tHTTPS); len(m.Answers) != 1 || !ipucuYok(m) {
		t.Errorf("HTTPS kaydı engelli gibi ayıklanmalı: %+v", m)
	}
	if d.ag.sayi() != 0 {
		t.Error("ağa sorulmamalı")
	}
	d.sifreli["yalniz6.test"] = "2a04:4e42::1"
	d.sahteMi(t, "yalniz6.test")
}

// Kafe ya da okul girişi: şifreli DNS kapalı, ağ her ada kendi sayfasını veriyor.
func TestGirisSayfasi(t *testing.T) {
	for _, acik := range []bool{true, false} {
		d := yeniDuzen()
		d.acik = acik
		d.gizli.cevap, d.ag.cevap = kapali, hepAyni("10.0.0.1")
		d.Sifreli = func(context.Context, string) ([]netip.Addr, error) { return nil, errKapali }
		for _, ad := range []string{"www.yeni.test", "www.temiz.test", "www.haric.test"} {
			if a := ilkIP(d.sor(t, ad, tA)); a != "10.0.0.1" {
				t.Errorf("%s: giriş sayfasının adresi aynen geçmeli: %s", ad, a)
			}
		}
		if len(d.silinen) != 0 {
			t.Errorf("giriş sayfası temiz listesini bozmamalı: %v", d.silinen)
		}
	}
}

func TestOlmayanAd(t *testing.T) {
	q := soruKur(t, "Yok.Boyle.Bir.test", tA)
	m := coz(cevapKur(q, yokKodu))
	m.Authorities = []dnsmessage.Resource{{Header: kayitBasi("test", 900), Body: &dnsmessage.SOAResource{
		NS: dnsmessage.MustNewName("ns.test."), MBox: dnsmessage.MustNewName("a.test."), Serial: 1, MinTTL: 900}}}
	asil := paketle(m)
	d := yeniDuzen()
	d.sifreli["yok.boyle.bir.test"] = ""
	d.ag.cevap = ham(asil)
	b, err := d.Cevapla(context.Background(), q)
	m.RCode = dnsmessage.RCodeSuccess // yalnız kod değişir, SOA (ne kadar hatırlanacağı) kalır
	if err != nil || !bytes.Equal(b, paketle(m)) {
		t.Fatalf("cevap kodu dışında aynen geçmeli: %v\n%x\n%x", err, paketle(m), b)
	}
	if d.ag.sayi() != 1 {
		t.Errorf("ağa bir kez sorulmalı: %d", d.ag.sayi())
	}
}

func TestOlmayanAdBekletmez(t *testing.T) {
	// Windows "ad yok" cevabından sonra öbür kartların DNS'ini de bekler; kart
	// açıkken onlar engelli olduğu için program 12 sn takılır (ölçüldü,
	// 18.12.2026). "Adın kaydı yok" cevabında beklemez.
	d := yeniDuzen()
	d.gizli.cevap, d.ag.cevap = sabit(yokKodu), sabit(yokKodu)
	d.Sifreli = func(context.Context, string) ([]netip.Addr, error) { return nil, nil }
	for _, ad := range []string{"yok.test", "www.temiz.test", "www.haric.test", "nas.lan", "pc.okul.test", "4.3.2.1.in-addr.arpa"} {
		for _, tur := range []dnsmessage.Type{tA, tAAAA, tTXT, tPTR} {
			if m := d.sor(t, ad, tur); !bosMu(m) {
				t.Errorf("%s %v: kayıtsız cevap beklenir: %v %v", ad, tur, m.RCode, m.Answers)
			}
		}
	}
	// Windows bunları yerel ağda da arar: kesin cevap aramayı durdurabilir.
	for _, ad := range []string{"yazici", "yazici.local"} {
		if m := d.sor(t, ad, tA); m.RCode != yokKodu {
			t.Errorf("%s: yok cevabı aynen geçmeli: %v", ad, m.RCode)
		}
	}
}

func TestYoklamaAdi(t *testing.T) {
	d := yeniDuzen()
	d.Yoklama = "3fa9c1d2.internal"
	if a := ilkIP(d.sor(t, "3fa9c1d2.internal", tA)); a != "127.0.0.1" || d.ag.sayi()+d.gizli.sayi() != 0 {
		t.Fatalf("yoklama adı kimseye sorulmadan cevaplanmalı: %q", a)
	}
}

func TestKaraListe(t *testing.T) {
	const ad = "2.0.0.127.zen.karaliste.test"
	d := yeniDuzen()
	d.sifreli[ad] = "127.0.0.2"
	d.ag.cevap = sabit(0, adresKaydi(ad, "127.0.0.2", 300))
	if m := d.sor(t, ad, tA); ilkIP(m) != "127.0.0.2" || m.Answers[0].Header.TTL != 300 {
		t.Errorf("kara liste cevabı aynen geçmeli: %+v", m)
	}
	for _, ip := range []string{"0.0.0.0", "10.1.2.3", "100.64.1.1", "169.254.1.1", "195.175.254.2", "198.18.0.9",
		"224.0.0.1", "::1", "fd00::1", "::ffff:10.0.0.1"} {
		d.sifreli[ad] = ip
		if a := ilkIP(d.sor(t, ad, tA)); a != "127.0.0.2" {
			t.Errorf("%s genel adres değildir: %s", ip, a)
		}
	}
}

// Ağın son eki biliniyor ama okul içi ad onunla bitmiyor: yine ağdan bulunmalı.
func TestOkulIciAd(t *testing.T) {
	const ad = "sunucu.ic-okul.test"
	d := yeniDuzen()
	d.sifreli[ad] = ""
	d.gizli.cevap = sabit(yokKodu)
	d.ag.cevap = sabit(0, adresKaydi(ad, "10.1.2.3", 600))
	if m := d.sor(t, ad, tA); ilkIP(m) != "10.1.2.3" || m.Answers[0].Header.TTL != 600 {
		t.Errorf("okul içi adres aynen geçmeli: %+v", m)
	}
	d.Haric = func(string) bool { return true }
	if a := ilkIP(d.sor(t, ad, tA)); a != "10.1.2.3" {
		t.Errorf("hariç tutulan okul içi ad da ağdan bulunmalı: %s", a)
	}
}

func TestTemizZehirlendi(t *testing.T) {
	const ad = "www.temiz.test"
	zehirli := func(ip string) *duzen {
		d := yeniDuzen()
		d.acik = false
		d.ag.cevap = sabit(0, adresKaydi(ad, ip, 300))
		return d
	}
	for _, ip := range []string{"127.0.0.1", "0.0.0.0", "195.175.254.2", "193.192.98.41", "10.9.9.9"} {
		d := zehirli(ip)
		d.sahteMi(t, ad)
		if !slices.Equal(d.silinen, []string{ad}) {
			t.Errorf("%s: ad temiz listesinden çıkmalı: %v", ip, d.silinen)
		}
	}
	d := zehirli("::")
	if m := d.sor(t, ad, tAAAA); !bosMu(m) || len(d.silinen) != 1 {
		t.Errorf("zehirli AAAA boş dönmeli: %+v %v", m, d.silinen)
	}
	// Şifreli DNS de aynı özel adresi veriyorsa engel değildir.
	d = zehirli("10.9.9.9")
	d.sifreli[ad] = "10.9.9.9"
	if a := ilkIP(d.sor(t, ad, tA)); a != "10.9.9.9" || len(d.silinen) != 0 {
		t.Errorf("gerçek özel adres geçmeli: %s %v", a, d.silinen)
	}
}

func TestSifreliYavas(t *testing.T) {
	d := yeniDuzen()
	d.Sifreli = func(ctx context.Context, _ string) ([]netip.Addr, error) { <-ctx.Done(); return nil, ctx.Err() }
	d.gizli.cevap = func(ctx context.Context, _ []byte) ([]byte, error) { <-ctx.Done(); return nil, ctx.Err() }
	for _, ad := range []string{"www.yeni.test", "www.temiz.test"} {
		basla := time.Now()
		if a := ilkIP(d.sor(t, ad, tA)); a != agIP {
			t.Errorf("%s: ağın cevabı beklenir: %s", ad, a)
		}
		if g := time.Since(basla); g < 1400*time.Millisecond || g > 2500*time.Millisecond {
			t.Errorf("%s: 1,5 sn beklenmeli: %v", ad, g)
		}
	}
}

// susanDuzen şifreli DNS'i susturulabilen bir düzendir.
func susanDuzen() (d *duzen, sus *atomic.Bool) {
	d, sus = yeniDuzen(), &atomic.Bool{}
	d.kesinti.aralik = 50 * time.Millisecond
	sifreli, gizli := d.Sifreli, d.gizli.cevap
	d.Sifreli = func(ctx context.Context, ad string) ([]netip.Addr, error) {
		if sus.Load() {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return sifreli(ctx, ad)
	}
	d.gizli.cevap = func(ctx context.Context, q []byte) ([]byte, error) {
		if sus.Load() {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return gizli(ctx, q)
	}
	return d, sus
}

func TestSifreliKesikseBekletmez(t *testing.T) {
	// Şifreli DNS'i tümüyle yutan ağda her yeni ad 1,5 sn beklememeli; okul.example
	// (hariç) da yavaşlamamalı. Şifreli DNS dönünce yine o kullanılmalı.
	d, sus := susanDuzen()
	sus.Store(true)
	for i := 0; !d.kesinti.kesik(); i++ {
		if i == 4 {
			t.Fatal("4 sorudan sonra hâlâ şifreli DNS bekleniyor")
		}
		d.sor(t, fmt.Sprintf("www%d.yeni.test", i), tA)
		time.Sleep(200 * time.Millisecond)
	}
	for _, ad := range []string{"www.baska.test", "www.temiz.test", "www.haric.test"} {
		basla := time.Now()
		if a := ilkIP(d.sor(t, ad, tA)); a != agIP {
			t.Errorf("%s: ağın cevabı beklenir: %s", ad, a)
		}
		if g := time.Since(basla); g > 300*time.Millisecond {
			t.Errorf("%s: kesik şifreli DNS beklendi: %v", ad, g)
		}
	}
	once := d.ag.sayi()
	if m := d.sor(t, "www.engelli.test", tHTTPS); !bosMu(m) || d.ag.sayi() != once {
		t.Error("engelli ad kesintide ağa açık sorulmamalı")
	}
	sus.Store(false)
	for son := time.Now().Add(5 * time.Second); ilkIP(d.sor(t, "www.temiz.test", tA)) != gizliIP; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(son) {
			t.Fatal("şifreli DNS dönünce yeniden kullanılmadı")
		}
	}
}

func TestSifreliKesikAgDegisince(t *testing.T) {
	d, sus := susanDuzen()
	d.kesinti.aralik = time.Hour
	sus.Store(true)
	d.kesinti.kapat()
	sus.Store(false)
	if a := ilkIP(d.sor(t, "www.temiz.test", tA)); a != agIP {
		t.Fatalf("kesintide ağın cevabı beklenir: %s", a)
	}
	d.AgDegisti()
	if a := ilkIP(d.sor(t, "www.temiz.test", tA)); a != gizliIP {
		t.Fatalf("yeni ağda şifreli DNS hemen denenmeli: %s", a)
	}
}

func TestTekYavasAdKesintiSayilmaz(t *testing.T) {
	// Yalnız bir adın cevabı gecikiyorsa öbür adlar açık DNS'e düşmemeli.
	d, _ := susanDuzen()
	asil := d.Sifreli
	d.Sifreli = func(ctx context.Context, ad string) ([]netip.Addr, error) {
		if ad == "www.yavas.test" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return asil(ctx, ad)
	}
	for range 3 {
		d.sor(t, "www.yavas.test", tA)
	}
	time.Sleep(200 * time.Millisecond)
	if a := ilkIP(d.sor(t, "www.temiz.test", tA)); d.kesinti.kesik() || a != gizliIP {
		t.Fatalf("şifreli DNS çalışıyorken kesik sayıldı: %s", a)
	}
}

func TestGizliyeSizmaz(t *testing.T) {
	d := yeniDuzen()
	for _, ad := range []string{"www.yeni.test", "www.temiz.test", "www.haric.test", "www.engelli.test"} {
		for _, tur := range []dnsmessage.Type{tA, tAAAA, tHTTPS, tSVCB, tTXT, tPTR, dnsmessage.TypeMX} {
			d.sor(t, ad, tur)
		}
	}
	if d.ag.sayi() != 0 {
		t.Fatalf("genel adlar ağa soruldu: %v", d.ag.sorulan)
	}
	// HTTPS kaydı alınamasa da site açılır: bunun için ad ağa açık sorulmaz.
	olumsuz := []ileticiIslevi{kapali, sabit(yokKodu)}
	for _, f := range olumsuz {
		d.gizli.cevap = f
		for _, ad := range []string{"www.yeni.test", "www.engelli.test"} {
			if m := d.sor(t, ad, tHTTPS); !bosMu(m) {
				t.Errorf("%s: boş cevap beklenir: %+v", ad, m)
			}
		}
	}
	if d.ag.sayi() != 0 {
		t.Fatalf("HTTPS sorusu ağa sızdı: %v", d.ag.sorulan)
	}
	for i, f := range olumsuz {
		d.gizli.cevap = f
		d.sor(t, "www.temiz.test", tA)
		if d.ag.sayi() != i+1 {
			t.Errorf("yalnız yok ve hatada, bir kez ağa sorulmalı: %v", d.ag.sorulan)
		}
	}
}

func TestGizliKapali(t *testing.T) {
	d := yeniDuzen()
	d.acik = false
	if a := ilkIP(d.sor(t, "www.temiz.test", tA)); a != agIP {
		t.Errorf("temiz ad ağın DNS'inden: %s", a)
	}
	d.sahteMi(t, "www.yeni.test")
	d.sahteMi(t, "www.engelli.test")
	d.ag.cevap = sabit(0, servisKaydi("www.engelli.test", tHTTPS))
	if m := d.sor(t, "www.engelli.test", tHTTPS); len(m.Answers) != 1 || !ipucuYok(m) {
		t.Errorf("HTTPS kaydı ağdan alınıp ayıklanmalı: %+v", m)
	}
	if d.gizli.sayi() != 0 {
		t.Errorf("kapalıyken şifreli iletici kullanılmaz: %v", d.gizli.sorulan)
	}
	d.ag.cevap = kapali
	if m := d.sor(t, "www.temiz.test", tA); m.RCode != hataKodu {
		t.Errorf("SERVFAIL beklenir: %v", m.RCode)
	}
	d.acik = true // ayar hemen geçerli
	if a := ilkIP(d.sor(t, "www.temiz.test", tA)); a != gizliIP {
		t.Errorf("ayar açılınca sonraki soru şifreli gitmeli: %s", a)
	}
}

func alpnDegeri(l ...string) (b []byte) {
	for _, s := range l {
		b = append(append(b, byte(len(s))), s...)
	}
	return b
}

var echDegeri = []byte{0, 4, 0xFE, 0x0D, 1, 2, 0, 0xFF}

func servisKaydi(ad string, tur dnsmessage.Type) dnsmessage.Resource {
	return servis(ad, tur,
		dnsmessage.SVCParam{Key: dnsmessage.SVCParamALPN, Value: alpnDegeri("h3", "h2", "h3-29")},
		dnsmessage.SVCParam{Key: dnsmessage.SVCParamIPv4Hint, Value: []byte{151, 101, 1, 1}},
		dnsmessage.SVCParam{Key: dnsmessage.SVCParamECH, Value: echDegeri},
		dnsmessage.SVCParam{Key: dnsmessage.SVCParamIPv6Hint, Value: make([]byte, 16)},
		dnsmessage.SVCParam{Key: 65280, Value: []byte{7, 0, 7}})
}

func servis(ad string, tur dnsmessage.Type, p ...dnsmessage.SVCParam) dnsmessage.Resource {
	r := dnsmessage.SVCBResource{Priority: 1, Target: dnsmessage.MustNewName("."), Params: p}
	if tur == tHTTPS {
		return dnsmessage.Resource{Header: kayitBasi(ad, 3600), Body: &dnsmessage.HTTPSResource{SVCBResource: r}}
	}
	return dnsmessage.Resource{Header: kayitBasi(ad, 3600), Body: &r}
}

func servisler(m dnsmessage.Message) (l []dnsmessage.SVCBResource) {
	for _, r := range m.Answers {
		switch b := r.Body.(type) {
		case *dnsmessage.HTTPSResource:
			l = append(l, b.SVCBResource)
		case *dnsmessage.SVCBResource:
			l = append(l, *b)
		}
	}
	return l
}

// ipucuYok cevapta gerçek adres, IP ipucu ve h3 kalmadığını söyler.
func ipucuYok(m dnsmessage.Message) bool {
	for _, r := range servisler(m) {
		_, v4 := r.GetParam(dnsmessage.SVCParamIPv4Hint)
		_, v6 := r.GetParam(dnsmessage.SVCParamIPv6Hint)
		a, _ := r.GetParam(dnsmessage.SVCParamALPN)
		if v4 || v6 || bytes.Contains(a, []byte("h3")) {
			return false
		}
	}
	return ilkIP(m) == "" && len(m.Authorities)+len(m.Additionals) == 0
}

func TestECHKorunur(t *testing.T) {
	const ad = "www.engelli.test"
	for _, tur := range []dnsmessage.Type{tHTTPS, tSVCB} {
		m := coz(cevapKur(soruKur(t, ad, tur), 0,
			dnsmessage.Resource{Header: kayitBasi(ad, 3600), Body: &dnsmessage.CNAMEResource{CNAME: dnsmessage.MustNewName("cdn.test.")}},
			servisKaydi("cdn.test", tur)))
		m.Additionals = []dnsmessage.Resource{adresKaydi("cdn.test", gizliIP, 60)} // gerçek adres sızmamalı
		d := yeniDuzen()
		d.gizli.cevap = ham(paketle(m))
		m = d.sor(t, ad, tur)
		l := servisler(m)
		if len(m.Answers) != 2 || len(l) != 1 || !ipucuYok(m) {
			t.Fatalf("%v: CNAME ve ayıklanmış kayıt beklenir: %+v", tur, m)
		}
		if m.Answers[1].Header.TTL != 60 || m.Answers[1].Header.Type != tur {
			t.Errorf("kayıt başlığı = %+v", m.Answers[1].Header)
		}
		if e, _ := l[0].GetParam(dnsmessage.SVCParamECH); !bytes.Equal(e, echDegeri) {
			t.Errorf("ECH bayt bayt kalmalı: %x", e)
		}
		if e, _ := l[0].GetParam(65280); !bytes.Equal(e, []byte{7, 0, 7}) {
			t.Errorf("bilinmeyen anahtar bayt bayt kalmalı: %x", e)
		}
		if a, _ := l[0].GetParam(dnsmessage.SVCParamALPN); !bytes.Equal(a, alpnDegeri("h2")) {
			t.Errorf("alpn = %q", a)
		}
	}
}

func TestServisKaydiAyikla(t *testing.T) {
	const ad = "www.engelli.test"
	type dizi = []dnsmessage.SVCParam
	p := func(k dnsmessage.SVCParamKey, v ...byte) dnsmessage.SVCParam {
		return dnsmessage.SVCParam{Key: k, Value: v}
	}
	for _, c := range []struct {
		ad              string
		gelen, beklenen dizi
		duser           bool
	}{
		// Zorunlu sayılan ama çıkarılan anahtar listede kalırsa tarayıcı kaydı atar.
		{"mandatory", dizi{p(0, 0, 4, 0, 5), p(4, 1, 2, 3, 4), p(5, 9)}, dizi{p(0, 0, 5), p(5, 9)}, false},
		{"mandatory boşalır", dizi{p(0, 0, 1, 0, 6), p(1, alpnDegeri("h3")...), p(6, make([]byte, 16)...)}, nil, false},
		{"mandatory bozuk", dizi{p(0, 0), p(5, 9)}, nil, true},
		{"yalnız h3", dizi{p(1, alpnDegeri("h3")...), p(2)}, nil, true},
		{"alpn bozuk", dizi{p(1, 9, 'h', '2')}, nil, true},
		{"değişmez", dizi{p(1, alpnDegeri("http/1.1", "h2")...), p(3, 1, 0xBB)}, dizi{p(1, alpnDegeri("http/1.1", "h2")...), p(3, 1, 0xBB)}, false},
	} {
		d := yeniDuzen()
		d.gizli.cevap = sabit(0, servis(ad, tHTTPS, c.gelen...))
		l := servisler(d.sor(t, ad, tHTTPS))
		if c.duser {
			if len(l) != 0 {
				t.Errorf("%s: kayıt düşmeli: %+v", c.ad, l)
			}
			continue
		}
		if len(l) != 1 || !slices.EqualFunc(l[0].Params, c.beklenen, func(a, b dnsmessage.SVCParam) bool {
			return a.Key == b.Key && bytes.Equal(a.Value, b.Value)
		}) {
			t.Errorf("%s: %+v", c.ad, l)
		}
	}
	d := yeniDuzen()
	d.gizli.cevap = sabit(0, dnsmessage.Resource{Header: kayitBasi(ad, 60), Body: &dnsmessage.UnknownResource{Type: tHTTPS,
		Data: []byte{0, 1, 0, 0, 5, 0, 1, 9, 0, 4, 0, 4, 1, 2, 3, 4}}}) // anahtarlar sırasız
	if m := d.sor(t, ad, tHTTPS); !bosMu(m) {
		t.Errorf("ayrıştırılamayan cevap boş dönmeli: %+v", m)
	}
}

func TestDoluTablodaTemizGibi(t *testing.T) {
	d := yeniDuzen()
	d.Tablo = YeniTablo(netip.MustParsePrefix("198.18.0.0/31"), nil) // verilebilecek adres yok
	for _, ad := range []string{"iki.engelli.test", "www.yeni.test"} {
		if a := ilkIP(d.sor(t, ad, tA)); a != gizliIP {
			t.Errorf("%s: gerçek adres beklenir: %s", ad, a)
		}
	}
	d.acik = false
	d.ag.cevap = sabit(0, adresKaydi("www.temiz.test", "127.0.0.1", 300))
	if a := ilkIP(d.sor(t, "www.temiz.test", tA)); a != "127.0.0.1" {
		t.Errorf("zehirli ama verilecek sahte IP yok: %s", a)
	}
}

func TestBozukSorgu(t *testing.T) {
	d := yeniDuzen()
	q := soruKur(t, "a.test", tA)
	for _, b := range [][]byte{nil, {1, 2, 3}, cevapKur(q, 0)} {
		if c, err := d.Cevapla(context.Background(), b); err == nil {
			t.Errorf("%x cevaplanamaz: %x", b, c)
		}
	}
	degis := func(i int, v byte) []byte { b := slices.Clone(q); b[i] = v; return b }
	for _, c := range []struct {
		ad    string
		sorgu []byte
		kod   dnsmessage.RCode
	}{
		{"soru yok", degis(5, 0), dnsmessage.RCodeFormatError},
		{"iki soru", degis(5, 2), dnsmessage.RCodeFormatError},
		{"yarım", q[:15], dnsmessage.RCodeFormatError},
		{"işaretçi", append(slices.Clone(q[:12]), 0xC0, 0, 0, 1, 0, 1), dnsmessage.RCodeFormatError},
		{"noktalı etiket", degis(13, '.'), dnsmessage.RCodeFormatError},
		{"güncelleme iletisi", degis(2, 0x28), dnsmessage.RCodeNotImplemented},
		{"başka sınıf", degis(len(q)-1, 3), dnsmessage.RCodeNotImplemented},
	} {
		b, err := d.Cevapla(context.Background(), c.sorgu)
		if err != nil || len(b) < 12 || !bytes.Equal(b[:2], q[:2]) || b[2]&0x80 == 0 || dnsmessage.RCode(b[3]&0xF) != c.kod {
			t.Errorf("%s: %v beklenir: %x %v", c.ad, c.kod, b, err)
		}
	}
	if d.ag.sayi()+d.gizli.sayi() != 0 {
		t.Error("bozuk sorgu iletilmemeli")
	}
}

// Soruyla eşleşmeyen ya da yarım cevap programa verilmez.
func TestBozukCevap(t *testing.T) {
	const ad = "www.temiz.test"
	q := soruKur(t, ad, tA)
	iyi := cevapKur(q, 0, adresKaydi(ad, gizliIP, 300))
	sorusuz := slices.Clone(iyi)
	sorusuz[5] = 0
	for neden, b := range map[string][]byte{
		"boş": nil, "yarım": iyi[:len(iyi)-2], "sorgu": q, "sorusuz": sorusuz,
		"başka ad": cevapKur(soruKur(t, "www.temiz.tesu", tA), 0), "başka tür": cevapKur(soruKur(t, ad, tAAAA), 0),
	} {
		d := yeniDuzen()
		d.gizli.cevap = ham(b)
		if a := ilkIP(d.sor(t, ad, tA)); a != agIP {
			t.Errorf("%s: şifreli cevap bozuksa ağ: %s", neden, a)
		}
		d.ag.cevap = ham(b)
		if m := d.sor(t, ad, tA); m.RCode != hataKodu {
			t.Errorf("%s: SERVFAIL beklenir: %v", neden, m.RCode)
		}
	}
	// Eksik kurulmuş Cevaplayici de panik yapmaz.
	if b, err := (&Cevaplayici{}).Cevapla(context.Background(), q); err != nil || dnsmessage.RCode(b[3]&0xF) != hataKodu {
		t.Errorf("%x %v", b, err)
	}
}

func FuzzCevapla(f *testing.F) {
	q := soruKur(f, "www.engelli.test", tHTTPS)
	f.Add(q, cevapKur(q, 0, servisKaydi("www.engelli.test", tHTTPS)), byte(1), true)
	q = soruKur(f, "www.temiz.test", tA)
	f.Add(q, cevapKur(q, 0, adresKaydi("www.temiz.test", "127.0.0.1", 300)), byte(2), true)
	f.Add(soruKur(f, "1.0.18.198.in-addr.arpa", tPTR), []byte{}, byte(0), false)
	f.Add(soruKur(f, "a.b.8.e.f.ip6.arpa", tSVCB), []byte{0xC0, 0x0C}, byte(5), true)
	f.Fuzz(func(t *testing.T, sorgu, cevap []byte, durum byte, uyar bool) {
		d := yeniDuzen()
		biti := func(n int) func(string) bool { return func(string) bool { return durum>>n&1 == 1 } }
		d.Engelli, d.Temiz, d.Haric, d.acik = biti(0), biti(1), biti(2), durum>>3&1 == 0
		if durum>>4&1 == 1 {
			d.Sifreli = func(context.Context, string) ([]netip.Addr, error) { return nil, errKapali }
		}
		il := ileticiIslevi(func(_ context.Context, q []byte) ([]byte, error) {
			b := slices.Clone(cevap)
			if uyar && len(b) >= 12 { // soruyla eşleşen cevap daha derine iner
				son, _ := adSonu(q, 12, false)
				b = append(append(b[:12:12], q[12:son+4]...), cevap[min(len(cevap), son+4):]...)
				b[2] |= 0x80
				b[4], b[5] = 0, 1
			}
			return b, nil
		})
		d.Ag, d.Gizli = il, il
		asil := slices.Clone(sorgu)
		c, err := d.Cevapla(context.Background(), sorgu)
		if !bytes.Equal(sorgu, asil) {
			t.Fatal("sorgu değişmemeli")
		}
		if err != nil {
			return
		}
		if len(c) < 12 || !bytes.Equal(c[:2], sorgu[:2]) || c[2]&0x80 == 0 {
			t.Fatalf("cevap başlığı bozuk: %x → %x", sorgu, c)
		}
		if c[5] == 1 {
			son, ok := adSonu(sorgu, 12, false)
			if !ok || len(c) < son+4 || !bytes.Equal(c[12:son+4], sorgu[12:son+4]) {
				t.Fatalf("soru aynı dönmeli: %x → %x", sorgu, c)
			}
		}
	})
}

func TestHaricYalnizOkuldaAdresli(t *testing.T) {
	// Ad dışarıda kayıtlı ama adresi yalnız okulun DNS'inde: okul.example'in iç sunucuları.
	const ad = "ic.haric.test"
	d := yeniDuzen()
	d.gizli.cevap = sabit(0)
	d.ag.cevap = sabit(0, adresKaydi(ad, "10.1.2.3", 600))
	if a := ilkIP(d.sor(t, ad, tA)); a != "10.1.2.3" {
		t.Errorf("okul içi adres bulunamadı: %s", a)
	}
	// IPv6'sı olmayan site çoğunluktur: her biri için ağa açık soru gitmemeli.
	once := d.ag.sayi()
	d.sor(t, ad, tAAAA)
	if d.ag.sayi() != once {
		t.Error("IPv6 adresi olmayan ad ağa açık soruldu")
	}
}

func TestSifreliYokkenKisaOmur(t *testing.T) {
	// Şifreli DNS cevap vermezken verilen ağ cevabı (yanlış olabilir) çabuk unutulmalı.
	const ad = "www.yeni.test"
	d := yeniDuzen()
	d.Sifreli = func(context.Context, string) ([]netip.Addr, error) { return nil, errKapali }
	d.ag.cevap = sabit(0, adresKaydi(ad, "127.0.0.1", 3600))
	if m := d.sor(t, ad, tA); len(m.Answers) != 1 || m.Answers[0].Header.TTL > sahteTTL {
		t.Errorf("%+v", m.Answers)
	}
}

func TestGercekIsteyenAd(t *testing.T) {
	// Proton VPN 198.18.x.x cevabını "genel adres değil" diye atar (20.12.2026):
	// engelli olsa da gerçek adresi almalı, bağlantısını rota yakalar.
	d := yeniDuzen()
	d.GercekIster = func(ad string) bool { return ad == "api.engelli.test" }
	if ip := ilkIP(d.sor(t, "api.engelli.test", tA)); ip != gizliIP {
		t.Errorf("gerçek adres beklenir, gelen %q", ip)
	}
	if m := d.sor(t, "api.engelli.test", dnsmessage.TypeAAAA); !bosMu(m) {
		t.Errorf("IPv6 rotası yok, AAAA boş olmalı: %v", m)
	}
	d.sahteMi(t, "engelli.test")
	d.Haric = func(string) bool { return true }
	d.GercekIster = func(string) bool { t.Error("hariç ad için soruldu"); return true }
	d.sor(t, "api.engelli.test", tA)
}

func TestGercekIsteyenAgaSorulmaz(t *testing.T) {
	// Şifreli DNS cevap vermezse ad ağa açık sorulmaz, ağın (belki sahte)
	// adresi de verilmez: sahte IP'ye dönülür.
	for _, acik := range []bool{true, false} {
		d := yeniDuzen()
		d.acik = acik
		d.GercekIster = func(ad string) bool { return ad == "api.engelli.test" }
		d.sifreli["api.engelli.test"] = ""
		d.gizli.cevap = kapali
		d.sahteMi(t, "api.engelli.test")
		if n := d.ag.sayi(); n != 0 {
			t.Errorf("gizli DNS %v: ağın DNS'ine %d kez soruldu", acik, n)
		}
	}
}
