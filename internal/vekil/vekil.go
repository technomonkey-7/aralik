// Package vekil yalnız bu bilgisayardan erişilen bir HTTP CONNECT vekili ve
// PAC betiği sunar. Şifreli trafiği açmaz; yalnız listedeki adlar için, TLS
// açılışını beyne bağlatır. Listede olmayan hiçbir adrese bağlanmaz.
package vekil

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"aralik/internal/aktar"
	"aralik/internal/beyin"
	"aralik/internal/yollar"
)

const ilkKayitSuresi = 15 * time.Second

// Calistir adres'te vekili başlatır ve ctx bitene kadar çalışır. adres
// loopback bir IP:port olmalıdır (ör. 127.0.0.1:1090). liste, vekilin
// açabileceği adların (son ek eşleşmesi) güncel halini verir. ctx bitince
// dinleyici ve açık bağlantılar kapatılır, b.Durdur() çağrılır (süren onarım beklenmez).
//
// Kancalar vekilin ömrüne bağlı işlerdir; ikisi de nil olabilir.
type Kancalar struct {
	Hazir      func() // kapı dinlenmeye başlayınca bir kez; dinlenemezse hiç çağrılmaz
	Kapanirken func() // Hazir çağrıldıysa, kapı bırakılmadan hemen önce bir kez
}

// k.Hazir kapı dinlenmeye başladıktan sonra, k.Kapanirken kapı bırakılmadan
// önce çağrılır (bkz. Kancalar).
func Calistir(ctx context.Context, adres string, b *beyin.Beyin, liste func() []string, k Kancalar) error {
	host, _, err := net.SplitHostPort(adres)
	if err != nil {
		return fmt.Errorf("geçersiz adres %q: %w", adres, err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("vekil yalnız loopback adreste dinler (127.0.0.1:...), verilen: %q", adres)
	}
	l, err := net.Listen("tcp", adres)
	if err != nil {
		return fmt.Errorf("dinlenemedi: %w", err)
	}
	if k.Hazir != nil {
		k.Hazir()
	}
	return sun(ctx, l, adres, b, liste, k.Kapanirken)
}

type sunucu struct {
	adres string
	b     *beyin.Beyin
	liste func() []string
	ctx   context.Context

	mu     sync.Mutex
	acik   map[net.Conn]struct{}
	kapali bool
	wg     sync.WaitGroup
}

// sun l üzerinde hizmet verir; adres, PAC isteğinde Host başlığının ve PAC
// içindeki vekil adresinin değeridir.
//
// kapanirken (nil olabilir) dinleyici kapanmadan hemen önce çağrılır.
func sun(ctx context.Context, l net.Listener, adres string, b *beyin.Beyin, liste func() []string, kapanirken func()) error {
	s := &sunucu{adres: adres, b: b, liste: liste, ctx: ctx, acik: map[net.Conn]struct{}{}}
	hs := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    16 << 10,
		Handler:           http.HandlerFunc(s.isle),
	}
	hizmet := make(chan error, 1)
	go func() { hizmet <- hs.Serve(l) }()

	var sonuc error
	select {
	case <-ctx.Done():
	case sonuc = <-hizmet:
	}
	if kapanirken != nil {
		kapanirken() // kapı hâlâ bizimken: başkası araya giremesin
	}
	_ = hs.Close()
	s.mu.Lock()
	s.kapali = true
	for c := range s.acik {
		_ = c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
	b.Durdur()
	if errors.Is(sonuc, http.ErrServerClosed) || ctx.Err() != nil {
		return nil
	}
	return sonuc
}

// kaydet bağlantıyı izler; vekil kapanmışsa false döner.
func (s *sunucu) kaydet(c net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kapali {
		return false
	}
	s.acik[c] = struct{}{}
	return true
}

func (s *sunucu) birak(c net.Conn) {
	s.mu.Lock()
	delete(s.acik, c)
	s.mu.Unlock()
	_ = c.Close()
}

func (s *sunucu) isle(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodConnect:
		s.tunel(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/liste.pac":
		s.pac(w, r)
	default:
		http.NotFound(w, r)
	}
}

func listede(host string, liste []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, s := range liste {
		if host == s || strings.HasSuffix(host, "."+s) {
			return true
		}
	}
	return false
}

func (s *sunucu) pac(w http.ResponseWriter, r *http.Request) {
	// Web sayfaları bu listeyi okuyamasın: tarayıcı sayfalarından gelen istekler bu başlıkları taşır.
	if r.Host != s.adres || r.Header.Get("Sec-Fetch-Site") != "" || r.Header.Get("Origin") != "" || r.Header.Get("Referer") != "" {
		http.Error(w, "yasak", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, pacMetni(s.adres, s.liste()))
}

// pacMetni yalnız https/wss ve listedeki adlar için vekili gösteren PAC betiğidir.
func pacMetni(adres string, liste []string) string {
	var ad []string
	for _, a := range liste {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" && !strings.ContainsAny(a, "\"\\\r\n") {
			ad = append(ad, a)
		}
	}
	return `function FindProxyForURL(u,h){if(u.substring(0,6)!="https:"&&u.substring(0,4)!="wss:")return "DIRECT";` +
		`var d=["` + strings.Join(ad, `","`) + `"];for(var i=0;i<d.length;i++)if(h==d[i]||h.slice(-d[i].length-1)=="."+d[i])return "PROXY ` +
		adres + `; DIRECT";return "DIRECT";}`
}

func (s *sunucu) tunel(w http.ResponseWriter, r *http.Request) {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || port != "443" || !listede(host, s.liste()) {
		http.Error(w, "listede yok", http.StatusForbidden)
		return
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	yerel, tampon, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	if !s.kaydet(yerel) {
		_ = yerel.Close()
		return
	}
	s.wg.Add(1)
	defer s.wg.Done()
	defer s.birak(yerel)
	_ = yerel.SetDeadline(time.Time{})
	if _, err := io.WriteString(yerel, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
		return
	}
	_ = yerel.SetReadDeadline(time.Now().Add(ilkKayitSuresi))
	kayit, err := yollar.KayitOku(tampon.Reader)
	_ = yerel.SetReadDeadline(time.Time{})
	if err != nil {
		return // TLS değil ya da istemci vazgeçti
	}
	uzak, karar, err := s.b.Bagla(s.ctx, host, 443, kayit)
	if err != nil {
		return
	}
	if karar.Yeni {
		s.b.OgrenArkada(host) // ör. yeni ağ: sonraki bağlantı yarışı beklemesin
	}
	if !s.kaydet(uzak) {
		_ = uzak.Close()
		return
	}
	defer s.birak(uzak)
	aktar.Iki(s.ctx, yerel, uzak, tampon.Reader)
}
