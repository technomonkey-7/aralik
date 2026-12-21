package cozucu

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func sorgu(t testing.TB, ad string, kimlik uint16) []byte {
	t.Helper()
	q, err := sorguKur(ad, dnsmessage.TypeA, kimlik)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

// sayanSoket kaç soket açıldığını sayar: verilen Dialer'ın kullanıldığını gösterir.
func sayanSoket() (*net.Dialer, *atomic.Int32) {
	n := &atomic.Int32{}
	return &net.Dialer{Control: func(string, string, syscall.RawConn) error { n.Add(1); return nil }}, n
}

// dohSunucu düz http ile cevap veren bir DoH sunucusu kurar: adı çözülemez,
// bağlantı yalnız verilen IP'ye kurulabilir.
func dohSunucu(t *testing.T, f http.HandlerFunc) DoHSunucu {
	t.Helper()
	s := httptest.NewServer(f)
	t.Cleanup(s.Close)
	ap := netip.MustParseAddrPort(strings.TrimPrefix(s.URL, "http://"))
	_, kapi, _ := net.SplitHostPort(ap.String())
	return DoHSunucu{URL: "http://dns.yok.invalid:" + kapi + "/dns-query", IP: ap.Addr()}
}

func dohCevapla(w http.ResponseWriter, r *http.Request) {
	g, _ := io.ReadAll(r.Body)
	b, err := yanit(g, dnsmessage.RCodeSuccess, kayitSeti)
	if err != nil {
		http.Error(w, "sorgu", 400)
		return
	}
	w.Header().Set("Content-Type", "application/dns-message")
	w.Write(b)
}

func TestDoHIletici(t *testing.T) {
	var gelen []byte
	var yontem, tur string
	s := dohSunucu(t, func(w http.ResponseWriter, r *http.Request) {
		yontem, tur = r.Method, r.Header.Get("Content-Type")
		gelen, _ = io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(gelen))
		dohCevapla(w, r)
	})
	var n *atomic.Int32
	s.D, n = sayanSoket()
	q := sorgu(t, "WwW.Ornek.com", 0xBEEF)
	asil := slices.Clone(q)
	it := DoHIletici(s)
	for range 5 {
		b, err := it.Ilet(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		if binary.BigEndian.Uint16(b) != 0xBEEF {
			t.Fatalf("asıl kimlik geri konmalı: %x", b[:2])
		}
		beklenen, _ := yanit(q, dnsmessage.RCodeSuccess, kayitSeti)
		if !bytes.Equal(b, beklenen) {
			t.Fatal("kimlik dışında cevap bayt bayt aynı kalmalı")
		}
	}
	if yontem != http.MethodPost || tur != "application/dns-message" {
		t.Fatalf("RFC 8484 POST beklenir: %s %s", yontem, tur)
	}
	if gelen[0] != 0 || gelen[1] != 0 || !bytes.Equal(gelen[2:], q[2:]) {
		t.Fatalf("sorgu kimliği 0, gerisi aynı gitmeli: %x", gelen)
	}
	if !bytes.Equal(q, asil) {
		t.Fatal("çağıranın sorgusu değişmemeli")
	}
	if n.Load() != 1 {
		t.Fatalf("bağlantı açık tutulmalı ve verilen soketle kurulmalı: %d soket", n.Load())
	}
}

func TestDoHIleticiSirayla(t *testing.T) {
	iyi := dohSunucu(t, dohCevapla)
	hata := func(f http.HandlerFunc) DoHSunucu { return dohSunucu(t, f) }
	for ad, kotu := range map[string]DoHSunucu{
		"500": hata(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "x", 500) }),
		"yönlendirme": hata(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				dohCevapla(w, r)
				return
			}
			http.Redirect(w, r, "/baska", http.StatusTemporaryRedirect)
		}),
		"uzun": hata(func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, 65536)) }),
		"kısa": hata(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }),
	} {
		if _, err := DoHIletici(kotu).Ilet(context.Background(), sorgu(t, "a.com", 7)); err == nil {
			t.Errorf("%s: hata beklenir", ad)
		}
		if b, err := DoHIletici(kotu, iyi).Ilet(context.Background(), sorgu(t, "a.com", 7)); err != nil || b[1] != 7 {
			t.Errorf("%s: sıradaki sunucu kullanılmalı: %v", ad, err)
		}
	}
	if _, err := DoHIletici().Ilet(context.Background(), sorgu(t, "a.com", 7)); err == nil {
		t.Error("sunucu yoksa hata beklenir")
	}
	if _, err := DoHIletici(iyi).Ilet(context.Background(), []byte{1, 2}); err == nil {
		t.Error("kısa sorguda hata beklenir")
	}
}

func TestDoHIleticiSusan(t *testing.T) {
	birak := make(chan struct{})
	var susanaGelen atomic.Int32
	susan := dohSunucu(t, func(w http.ResponseWriter, r *http.Request) {
		susanaGelen.Add(1)
		<-birak
	})
	defer close(birak)
	it := DoHIletici(susan, dohSunucu(t, dohCevapla))
	basla := time.Now()
	if _, err := it.Ilet(context.Background(), sorgu(t, "a.com", 1)); err != nil {
		t.Fatal(err)
	}
	if g := time.Since(basla); g < yedekGecikmesi-100*time.Millisecond || g > yedekGecikmesi+time.Second {
		t.Fatalf("yedek %v sonra sorulmalı: %v", yedekGecikmesi, g)
	}
	basla = time.Now()
	if _, err := it.Ilet(context.Background(), sorgu(t, "a.com", 1)); err != nil {
		t.Fatal(err)
	}
	if g := time.Since(basla); g > time.Second || susanaGelen.Load() != 1 {
		t.Fatalf("susan sunucu bir süre sona kalmalı: %v, %d istek", g, susanaGelen.Load())
	}
}

func TestDoHIleticiKisaSurede(t *testing.T) {
	// Cevaplayıcı bütün şifreli DNS'e 1,5 sn verir: ilk sunucu susarsa yedek o
	// süre içinde sorulmalı, yoksa ad ağın DNS'ine açık sorulur.
	birak := make(chan struct{})
	susan := dohSunucu(t, func(http.ResponseWriter, *http.Request) { <-birak })
	defer close(birak)
	ctx, iptal := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer iptal()
	if _, err := DoHIletici(susan, dohSunucu(t, dohCevapla)).Ilet(ctx, sorgu(t, "a.com", 1)); err != nil {
		t.Fatalf("ilk sunucu susunca yedek yetişmedi: %v", err)
	}
}

// Ağ değişince eski bağlantı sessizce ölür: sonraki sorgu yenisini açmalı.
func TestDoHIleticiOluBaglanti(t *testing.T) {
	s := httptest.NewUnstartedServer(http.HandlerFunc(dohCevapla))
	s.EnableHTTP2 = true
	s.StartTLS()
	defer s.Close()
	var tikali sync.Map // kesilmiş bağlantılar
	var acik atomic.Int32
	var son atomic.Pointer[net.Conn]
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			u, err := net.Dial("tcp", s.Listener.Addr().String())
			if err != nil {
				c.Close()
				return
			}
			acik.Add(1)
			son.Store(&c)
			tasi := func(nereye, nereden net.Conn) {
				buf := make([]byte, 4096)
				for {
					n, err := nereden.Read(buf)
					if err != nil {
						nereye.Close()
						return
					}
					if _, olu := tikali.Load(c); !olu {
						nereye.Write(buf[:n])
					}
				}
			}
			go tasi(u, c)
			go tasi(c, u)
		}
	}()
	ap := netip.MustParseAddrPort(l.Addr().String())
	it := DoHIletici(DoHSunucu{URL: "https://example.com:" + strings.Split(l.Addr().String(), ":")[1] + "/", IP: ap.Addr()}).(*dohIletici)
	u := it.uclar[0]
	kur := u.kur
	u.kur = func() *http.Client {
		c := kur()
		c.Transport.(*http.Transport).TLSClientConfig.RootCAs = s.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		return c
	}
	u.istemci.Store(u.kur())
	q := sorgu(t, "a.com", 1)
	if _, err := it.Ilet(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	tikali.Store(*son.Load(), true)
	if _, err := it.Ilet(context.Background(), q); err == nil {
		t.Fatal("ölü bağlantıdan cevap gelmez")
	}
	if _, err := it.Ilet(context.Background(), q); err != nil || acik.Load() != 2 {
		t.Fatalf("yeni bağlantı açılmalı: %v, %d bağlantı", err, acik.Load())
	}
}

// udpSunucu her sorguya f'nin verdiği paketleri yollar; gelen sorgunun kaynağını da bildirir.
func udpSunucu(t *testing.T, f func(sorgu []byte, kaynak netip.AddrPort) [][]byte) netip.AddrPort {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 65535)
		for {
			n, a, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			for _, b := range f(slices.Clone(buf[:n]), netip.MustParseAddrPort(a.String())) {
				pc.WriteTo(b, a)
			}
		}
	}()
	return netip.MustParseAddrPort(pc.LocalAddr().String())
}

func dogruYanit(t testing.TB, q []byte) []byte {
	b, err := yanit(q, dnsmessage.RCodeSuccess, kayitSeti)
	if err != nil {
		t.Error(err)
	}
	return b
}

func tek(s ...netip.AddrPort) func() []netip.AddrPort { return func() []netip.AddrPort { return s } }

func TestDuzIletici(t *testing.T) {
	var mu sync.Mutex
	var kimlikler, kapilar []int
	s := udpSunucu(t, func(q []byte, k netip.AddrPort) [][]byte {
		mu.Lock()
		kimlikler = append(kimlikler, int(binary.BigEndian.Uint16(q)))
		kapilar = append(kapilar, int(k.Port()))
		mu.Unlock()
		dogru := dogruYanit(t, q)
		yanlisKimlik := slices.Clone(dogru)
		yanlisKimlik[0] ^= 0xFF
		baskaSoru := sorgu(t, "baska.com", binary.BigEndian.Uint16(q))
		return [][]byte{{1}, q, yanlisKimlik, dogruYanit(t, baskaSoru), dogru}
	})
	d, n := sayanSoket()
	it := DuzIletici(tek(s), d)
	const kez = 8
	for range kez {
		q := sorgu(t, "WwW.Ornek.com", 0xBEEF)
		b, err := it.Ilet(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b, dogruYanit(t, q)) {
			t.Fatal("kimliği ve sorusu eşleşen cevap, asıl kimlikle dönmeli")
		}
	}
	if n.Load() != kez {
		t.Fatalf("verilen soket kullanılmalı: %d", n.Load())
	}
	// Ardışık ya da sabit değerler yoldaki birinin cevabı uydurmasını kolaylaştırır.
	ardisik := func(l []int) (n int) {
		for i := range l[1:] {
			if f := l[i+1] - l[i]; f >= 0 && f <= 2 {
				n++
			}
		}
		return n
	}
	if ardisik(kimlikler) > 1 {
		t.Errorf("kimlikler rastgele olmalı: %v", kimlikler)
	}
	if runtime.GOOS == "windows" && ardisik(kapilar) > 2 {
		t.Errorf("kaynak kapıları rastgele olmalı: %v", kapilar)
	}
}

func TestDuzIleticiListe(t *testing.T) {
	olu, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer olu.Close()
	iyi := udpSunucu(t, func(q []byte, _ netip.AddrPort) [][]byte { return [][]byte{dogruYanit(t, q)} })
	var liste []netip.AddrPort
	it := DuzIletici(func() []netip.AddrPort { return liste }, nil)
	if _, err := it.Ilet(context.Background(), sorgu(t, "a.com", 1)); err == nil {
		t.Fatal("liste boşken hata beklenir")
	}
	liste = []netip.AddrPort{iyi}
	if _, err := it.Ilet(context.Background(), sorgu(t, "a.com", 1)); err != nil {
		t.Fatalf("liste her soruda yeniden alınmalı: %v", err)
	}
	liste = []netip.AddrPort{netip.MustParseAddrPort(olu.LocalAddr().String()), iyi}
	basla := time.Now()
	if _, err := it.Ilet(context.Background(), sorgu(t, "a.com", 1)); err != nil || time.Since(basla) > zamanAsimi+time.Second {
		t.Fatalf("susan sunucudan sonra sıradaki denenmeli: %v", err)
	}
	if _, err := it.Ilet(context.Background(), nil); err == nil {
		t.Fatal("boş sorguda hata beklenir")
	}
	liste = liste[:1]
	ctx, iptal := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, iptal)
	basla = time.Now()
	if _, err := it.Ilet(ctx, sorgu(t, "a.com", 1)); err == nil || time.Since(basla) > time.Second {
		t.Fatalf("iptal hemen dönmeli: %v, %v", err, time.Since(basla))
	}
}

func TestDuzIleticiTCP(t *testing.T) {
	var l net.Listener
	s := udpSunucu(t, func(q []byte, _ netip.AddrPort) [][]byte {
		b, _ := yanit(q, dnsmessage.RCodeSuccess, func(dnsmessage.Question) []dnsmessage.Resource { return nil })
		b[2] |= 0x02 // TC
		return [][]byte{b}
	})
	l, err := net.Listen("tcp", s.String())
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			var boy [2]byte
			io.ReadFull(c, boy[:])
			q := make([]byte, binary.BigEndian.Uint16(boy[:]))
			io.ReadFull(c, q)
			b := dogruYanit(t, q)
			b = append(binary.BigEndian.AppendUint16(nil, uint16(len(b))), b...)
			c.Write(b[:5]) // parçalı gelen cevap da bütün okunmalı
			time.Sleep(20 * time.Millisecond)
			c.Write(b[5:])
			c.Close()
		}
	}()
	q := sorgu(t, "www.ornek.com", 0xBEEF)
	b, err := DuzIletici(tek(s), nil).Ilet(context.Background(), q)
	if err != nil || !bytes.Equal(b, dogruYanit(t, q)) {
		t.Fatalf("kesilen cevap TCP'den tam alınmalı: %v %x", err, b)
	}
}

func TestBagliCozuculer(t *testing.T) {
	h := dohSunucu(t, dohCevapla)
	u := udpSunucu(t, func(q []byte, _ netip.AddrPort) [][]byte { return [][]byte{dogruYanit(t, q)} })
	d1, n1 := sayanSoket()
	d2, n2 := sayanSoket()
	for c, n := range map[Cozucu]*atomic.Int32{DoHBagli("doh", h.URL, h.IP, d1): n1, DuzBagli(u, d2): n2} {
		r, err := c.Coz(context.Background(), "www.ornek.com")
		if err != nil || len(r) != 2 {
			t.Errorf("%s: %v %v", c.Ad(), r, err)
		}
		if n.Load() == 0 {
			t.Errorf("%s verilen soketi kullanmalı", c.Ad())
		}
	}
}

func TestDuzAg(t *testing.T) {
	// Liste her soruda yeniden alınır; cevap kaydı olmayan ad hatasız boş döner.
	sunucu := udpSunucu(t, func(q []byte, _ netip.AddrPort) [][]byte {
		var m dnsmessage.Message
		if m.Unpack(q) != nil {
			return nil
		}
		m.Response = true
		if ad := m.Questions[0]; ad.Type == dnsmessage.TypeA && ad.Name.String() == "engelli.test." {
			m.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: ad.Name, Class: dnsmessage.ClassINET},
				Body: &dnsmessage.AResource{A: [4]byte{195, 175, 254, 2}}}}
		}
		b, _ := m.Pack()
		return [][]byte{b}
	})
	var liste []netip.AddrPort
	c := DuzAg(func() []netip.AddrPort { return liste }, nil)
	if _, err := c.Coz(context.Background(), "engelli.test"); err == nil {
		t.Fatal("DNS sunucusu yokken hata beklenirdi")
	}
	liste = []netip.AddrPort{sunucu}
	if l, err := c.Coz(context.Background(), "engelli.test"); err != nil || len(l) != 1 || l[0].String() != "195.175.254.2" {
		t.Fatalf("%v, %v", l, err)
	}
	if l, err := c.Coz(context.Background(), "bos.test"); err != nil || len(l) != 0 {
		t.Fatalf("%v, %v", l, err)
	}
}

// Yarım cevap "kayıt yok" sayılmamalı: teşhis boş cevabı engel sayar.
func TestDuzAgYarimCevap(t *testing.T) {
	for _, h := range []struct {
		ad    string
		susan dnsmessage.Type
		hata  bool
	}{
		{"A geç kaldı, AAAA yok", dnsmessage.TypeA, true},
		{"A geldi, AAAA geç kaldı", dnsmessage.TypeAAAA, false},
	} {
		t.Run(h.ad, func(t *testing.T) {
			t.Parallel()
			sunucu := udpSunucu(t, func(q []byte, _ netip.AddrPort) [][]byte {
				var m dnsmessage.Message
				if m.Unpack(q) != nil || m.Questions[0].Type == h.susan {
					return nil
				}
				m.Response = true
				if s := m.Questions[0]; s.Type == dnsmessage.TypeA {
					m.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: s.Name, Class: dnsmessage.ClassINET},
						Body: &dnsmessage.AResource{A: [4]byte{93, 184, 215, 14}}}}
				}
				b, _ := m.Pack()
				return [][]byte{b}
			})
			l, err := DuzAg(func() []netip.AddrPort { return []netip.AddrPort{sunucu} }, nil).Coz(context.Background(), "site.test")
			if (err != nil) != h.hata || !h.hata && len(l) != 1 {
				t.Fatalf("%v, %v", l, err)
			}
		})
	}
}
