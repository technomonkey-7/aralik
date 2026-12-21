package vekil

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"aralik/internal/beyin"
	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
)

type ortam struct {
	adres string
	d     *hafiza.Depo
	kok   *x509.CertPool
	done  chan error
	iptal context.CancelFunc
}

func (o *ortam) kapat(t *testing.T) {
	t.Helper()
	o.iptal()
	select {
	case err := <-o.done:
		if err != nil {
			t.Errorf("Calistir hatası: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ctx iptalinden sonra 2 sn içinde kapanmadı")
	}
}

// kur sahte sansürcülü bir beyinle vekili 127.0.0.1'in boş bir portunda başlatır.
func kur(t *testing.T, liste ...string) *ortam {
	t.Helper()
	s := sansurcu.Yeni(t, sansurcu.Kural{Yasak: []string{"yasak.test"}, Tepki: "sessiz", Yakala: sansurcu.Superonline()})
	d, err := hafiza.Ac(filepath.Join(t.TempDir(), "hafiza.json"))
	if err != nil {
		t.Fatal(err)
	}
	b := &beyin.Beyin{
		T:     &teshis.Teshisci{Cevir: s.Cevir, Sifreli: s, Kok: s.Kok(), ZararsizAd: "zararsiz.test", Sure: 300 * time.Millisecond},
		D:     d,
		Ag:    func() string { return "ev" },
		Bekle: 50 * time.Millisecond,
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	adres := l.Addr().String()
	ctx, iptal := context.WithCancel(context.Background())
	o := &ortam{adres: adres, d: d, kok: s.Kok(), done: make(chan error, 1), iptal: iptal}
	go func() { o.done <- sun(ctx, l, adres, b, func() []string { return liste }, nil) }()
	t.Cleanup(func() { iptal() })
	return o
}

func (o *ortam) istek(t *testing.T, yontem, yol string, baslik map[string]string, host string) *http.Response {
	t.Helper()
	c, err := net.Dial("tcp", o.adres)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if host == "" {
		host = o.adres
	}
	fmt.Fprintf(c, "%s %s HTTP/1.1\r\nHost: %s\r\n", yontem, yol, host)
	for k, v := range baslik {
		fmt.Fprintf(c, "%s: %s\r\n", k, v)
	}
	fmt.Fprint(c, "\r\n")
	r, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: yontem})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestYalnizLoopback(t *testing.T) {
	for _, a := range []string{"0.0.0.0:1090", "192.168.1.5:1090", ":1090", "localhost:1090", "gecersiz"} {
		if err := Calistir(context.Background(), a, &beyin.Beyin{}, func() []string { return nil }, Kancalar{}); err == nil {
			t.Errorf("%q için hata beklenirdi", a)
		}
	}
}

func TestListeDisi(t *testing.T) {
	o := kur(t, "yasak.test")
	defer o.kapat(t)
	for _, hedef := range []string{"serbest.test:443", "yasak.test:80", "yasak.test"} {
		c, err := net.Dial("tcp", o.adres)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", hedef, hedef)
		r, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: "CONNECT"})
		c.Close()
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != 403 {
			t.Errorf("%s: kod %d, 403 beklenirdi", hedef, r.StatusCode)
		}
	}
}

func TestPac(t *testing.T) {
	o := kur(t, "yasak.test", "b.test")
	defer o.kapat(t)
	r := o.istek(t, "GET", "/liste.pac", nil, "")
	govde, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "application/x-ns-proxy-autoconfig" {
		t.Fatalf("kod %d, tür %q", r.StatusCode, r.Header.Get("Content-Type"))
	}
	for _, s := range []string{`"yasak.test"`, `"b.test"`, "PROXY " + o.adres + "; DIRECT", `"https:"`, `"wss:"`} {
		if !strings.Contains(string(govde), s) {
			t.Errorf("PAC %q içermeli: %s", s, govde)
		}
	}
}

func TestPacWebSayfasi(t *testing.T) {
	o := kur(t, "yasak.test")
	defer o.kapat(t)
	for _, h := range []string{"Sec-Fetch-Site", "Origin", "Referer"} {
		r := o.istek(t, "GET", "/liste.pac", map[string]string{h: "x"}, "")
		if r.StatusCode != 403 {
			t.Errorf("%s ile kod %d, 403 beklenirdi", h, r.StatusCode)
		}
	}
}

func TestYanlisHost(t *testing.T) {
	o := kur(t, "yasak.test")
	defer o.kapat(t)
	r := o.istek(t, "GET", "/liste.pac", nil, "evil.example:1090")
	if r.StatusCode != 403 {
		t.Fatalf("kod %d, 403 beklenirdi", r.StatusCode)
	}
}

type tamponluBaglanti struct {
	net.Conn
	r io.Reader
}

func (c tamponluBaglanti) Read(p []byte) (int, error) { return c.r.Read(p) }

// tunel vekile CONNECT atar, 200'ü okur ve tünel bağlantısını döndürür.
func (o *ortam) tunel(t *testing.T, hedef string) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", o.adres)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", hedef, hedef)
	br := bufio.NewReader(c)
	r, err := http.ReadResponse(br, &http.Request{Method: "CONNECT"})
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("CONNECT cevabı: %v %v", r, err)
	}
	return tamponluBaglanti{c, br}
}

func TestCONNECT(t *testing.T) {
	o := kur(t, "yasak.test")
	defer o.kapat(t)
	tc := tls.Client(o.tunel(t, "yasak.test:443"), &tls.Config{ServerName: "yasak.test", RootCAs: o.kok, NextProtos: []string{"http/1.1"}})
	ctx, iptal := context.WithTimeout(context.Background(), 5*time.Second)
	defer iptal()
	if err := tc.HandshakeContext(ctx); err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(tc, "GET / HTTP/1.1\r\nHost: yasak.test\r\nConnection: close\r\n\r\n")
	govde, _ := io.ReadAll(tc)
	if !strings.Contains(string(govde), "tamam") {
		t.Fatalf("beklenmeyen cevap: %q", govde)
	}
}

func TestTLSDegil(t *testing.T) {
	o := kur(t, "yasak.test")
	defer o.kapat(t)
	c := o.tunel(t, "yasak.test:443")
	fmt.Fprint(c, "GET / HTTP/1.1\r\nHost: yasak.test\r\n\r\n")
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if n, err := c.Read(make([]byte, 16)); err == nil || n != 0 {
		t.Fatalf("bağlantı kapanmalıydı: n=%d err=%v", n, err)
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("bağlantı kapanmadı")
	}
}

func TestIptalKapatir(t *testing.T) {
	runtime.GC()
	baslangic := runtime.NumGoroutine()
	o := kur(t, "yasak.test")
	c := o.tunel(t, "yasak.test:443") // tünel açık ve boşta
	bas := time.Now()
	o.kapat(t)
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("açık bağlantı kapatılmalıydı")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("açık bağlantı kapatılmadı")
	}
	if time.Since(bas) > 2*time.Second {
		t.Fatal("2 sn içinde kapanmalıydı")
	}
	if _, err := net.DialTimeout("tcp", o.adres, 500*time.Millisecond); err == nil {
		t.Fatal("dinleyici kapanmalıydı")
	}
	c.Close()
	var son int
	for bitis := time.Now().Add(2 * time.Second); time.Now().Before(bitis); time.Sleep(20 * time.Millisecond) {
		if son = runtime.NumGoroutine(); son <= baslangic+3 {
			return
		}
	}
	buf := make([]byte, 1<<16)
	n := runtime.Stack(buf, true)
	t.Fatalf("goroutine sızıntısı: başta %d, sonda %d\n%s", baslangic, son, buf[:n])
}

// Windows vekil ayarı, kapı gerçekten bizim olduktan sonra yapılmalı: yoksa 1090'ı tutan
// başka bir program bütün tarayıcılara kendi vekil betiğini verebilir.
func TestHazirYalnizDinlerken(t *testing.T) {
	dolu, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer dolu.Close()
	liste := func() []string { return nil }
	cagrildi := false
	if err := Calistir(context.Background(), dolu.Addr().String(), &beyin.Beyin{}, liste, Kancalar{Hazir: func() { cagrildi = true }, Kapanirken: func() { cagrildi = true }}); err == nil {
		t.Fatal("dolu kapıda hata beklenirdi")
	}
	if cagrildi {
		t.Fatal("dinlenemeyen kapı için kanca çağrıldı")
	}

	bos, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	adres := bos.Addr().String()
	bos.Close()
	ctx, iptal := context.WithCancel(context.Background())
	d, err := hafiza.Ac(filepath.Join(t.TempDir(), "h.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Kapat()
	hata := make(chan error, 1)
	bitti := make(chan error, 1)
	go func() {
		bitti <- Calistir(ctx, adres, &beyin.Beyin{D: d, Ag: func() string { return "ag" }}, liste, Kancalar{Hazir: func() {
			c, err := net.DialTimeout("tcp", adres, time.Second)
			if err == nil {
				c.Close()
			}
			hata <- err
		}})
	}()
	select {
	case err := <-hata:
		if err != nil {
			t.Fatalf("hazir çağrıldığında kapı açık değildi: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("hazir çağrılmadı")
	}
	iptal()
	<-bitti
}

// Windows ayarı kapı bırakılmadan önce kaldırılmalı: arada kapıyı kapan başka
// bir program tarayıcılara kendi vekil betiğini veremesin.
func TestKapanirkenKapiHalaBizim(t *testing.T) {
	bos, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	adres := bos.Addr().String()
	bos.Close()
	d, err := hafiza.Ac(filepath.Join(t.TempDir(), "h.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Kapat()
	ctx, iptal := context.WithCancel(context.Background())
	hazir := make(chan struct{})
	kapanirken := make(chan error, 2)
	bitti := make(chan error, 1)
	go func() {
		bitti <- Calistir(ctx, adres, &beyin.Beyin{D: d, Ag: func() string { return "ag" }}, func() []string { return nil }, Kancalar{
			Hazir: func() { close(hazir) },
			Kapanirken: func() {
				// Kapı hâlâ bizimse başkası dinleyemez.
				l, err := net.Listen("tcp", adres)
				if err == nil {
					l.Close()
					kapanirken <- fmt.Errorf("kapanış kancasında kapı çoktan bırakılmıştı")
					return
				}
				kapanirken <- nil
			},
		})
	}()
	select {
	case <-hazir:
	case <-time.After(3 * time.Second):
		t.Fatal("hazir çağrılmadı")
	}
	iptal()
	select {
	case err := <-bitti:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("kapanmadı")
	}
	select {
	case err := <-kapanirken:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("kapanış kancası çağrılmadı")
	}
	if len(kapanirken) != 0 {
		t.Fatal("kapanış kancası birden çok kez çağrıldı")
	}
}

// Listedeki site bu ağda henüz öğrenilmemişse (laptop başka ağa geçti) yarışla
// açılır ve bu ağ için arka planda öğrenilir; doğrudan açılan site yazılmaz.
func TestYeniAgdaOgrenir(t *testing.T) {
	o := kur(t, "yasak.test", "serbest.test")
	defer o.kapat(t)
	ac := func(ad string) {
		t.Helper()
		c, err := net.Dial("tcp", o.adres)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprintf(c, "CONNECT %s:443 HTTP/1.1\r\nHost: %s:443\r\n\r\n", ad, ad)
		r, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: "CONNECT"})
		if err != nil || r.StatusCode != 200 {
			t.Fatalf("%s: CONNECT %v %v", ad, r, err)
		}
		if err := tls.Client(c, &tls.Config{ServerName: ad, RootCAs: o.kok}).Handshake(); err != nil {
			t.Fatalf("%s: %v", ad, err)
		}
	}
	ac("serbest.test")
	ac("yasak.test")
	son := time.Now().Add(10 * time.Second)
	for {
		if s, ok := o.d.Site("ev", "yasak.test"); ok {
			if s.Yontem != "bol:2" {
				t.Fatalf("kayıt = %+v", s)
			}
			break
		}
		if time.Now().After(son) {
			t.Fatal("site bu ağ için öğrenilmedi")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if s, ok := o.d.Site("ev", "serbest.test"); ok {
		t.Fatalf("temiz site yazılmamalı: %+v", s)
	}
}
