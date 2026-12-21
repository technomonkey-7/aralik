package islem

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"strings"
	"time"

	"aralik/internal/beyin"
	"aralik/internal/yollar"
)

// AcSonuc bir adın uçtan uca (sertifikası doğrulanarak) açılıp açılmadığıdır.
type AcSonuc struct {
	Acik      bool   `json:"acik"`
	Sertifika string `json:"sertifika"` // "gecerli" | "bozuk" | ""
	Yontem    string `json:"yontem"`
	Sebep     string `json:"sebep"`
	SureMs    int64  `json:"sure_ms"`
	IP        string `json:"ip,omitempty"`
	Hata      string `json:"hata,omitempty"`
}

func (s *AcSonuc) isle(err error) {
	var sert *tls.CertificateVerificationError
	switch {
	case err == nil:
		s.Acik, s.Sertifika = true, "gecerli"
	case errors.As(err, &sert):
		s.Acik, s.Sertifika = !engelSertifikasi(sert.UnverifiedCertificates), "bozuk"
		s.Hata = "sitenin sertifikası geçersiz"
	default:
		s.Hata = err.Error()
	}
}

func tlsAyari(b *beyin.Beyin, ad string) *tls.Config {
	c := &tls.Config{ServerName: ad, MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}}
	if b != nil && b.T != nil {
		c.RootCAs = b.T.Kok
	}
	return c
}

// AcDene tarayıcının yapacağını yapar: TLS açılışını beyne verir, dönen bağlantıda el sıkışır.
func AcDene(ctx context.Context, b *beyin.Beyin, ad string) AcSonuc {
	ctx, iptal := context.WithTimeout(ctx, 20*time.Second)
	defer iptal()
	bas := time.Now()
	k := &baglayici{ctx: ctx, b: b, ad: ad}
	defer k.Close()
	err := tls.Client(k, tlsAyari(b, ad)).HandshakeContext(ctx)
	if k.err != nil {
		err = k.err
	}
	s := AcSonuc{Yontem: k.karar.Yontem.Kimlik(), Sebep: k.karar.Sebep, SureMs: time.Since(bas).Milliseconds()}
	s.isle(err)
	return s
}

func engelSertifikasi(z []*x509.Certificate) bool {
	return len(z) > 0 && strings.HasSuffix(z[0].Subject.CommonName, "btk.gov.tr")
}

// baglayici ilk yazılan paketi (ClientHello) beyne verip dönen bağlantıyı kullanan net.Conn'dur.
type baglayici struct {
	net.Conn
	ctx   context.Context
	b     *beyin.Beyin
	ad    string
	karar beyin.Karar
	err   error
}

func (k *baglayici) Write(p []byte) (int, error) {
	if k.Conn != nil {
		return k.Conn.Write(p)
	}
	c, karar, err := k.b.Bagla(k.ctx, k.ad, 443, p)
	k.karar, k.err = karar, err
	if err != nil {
		return 0, err
	}
	k.Conn = c
	return len(p), nil
}

func (k *baglayici) Read(p []byte) (int, error) {
	if k.Conn == nil {
		return 0, io.ErrClosedPipe
	}
	return k.Conn.Read(p)
}

func (k *baglayici) Close() error {
	if k.Conn != nil {
		return k.Conn.Close()
	}
	return nil
}

func (k *baglayici) SetDeadline(t time.Time) error {
	if k.Conn != nil {
		return k.Conn.SetDeadline(t)
	}
	return nil
}
func (k *baglayici) SetReadDeadline(t time.Time) error { return k.SetDeadline(t) }
func (k *baglayici) SetWriteDeadline(time.Time) error  { return nil }

// Sistem sıradan bir program gibi bağlanır: adı Windows'a sordurur, beyni
// kullanmaz. Motorun gerçekten işe yarayıp yaramadığını ölçer.
type Sistem struct {
	Coz   func(ctx context.Context, ad string) (ip string, err error)
	Cevir yollar.Cevirici
	Kok   *x509.CertPool
	Sure  time.Duration
}

// SistemYeni Windows'un DNS'ini ve sıradan soketleri kullanır.
func SistemYeni() Sistem {
	return Sistem{
		Coz: func(ctx context.Context, ad string) (string, error) {
			l, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", ad)
			if err != nil {
				return "", err
			}
			return l[0].Unmap().String(), nil
		},
		Cevir: (&net.Dialer{}).DialContext,
		Sure:  20 * time.Second,
	}
}

// Dene ada bağlanıp el sıkışır.
func (s Sistem) Dene(ctx context.Context, ad string) (r AcSonuc) {
	ctx, iptal := context.WithTimeout(ctx, s.Sure)
	defer iptal()
	bas := time.Now()
	r.Yontem = "sistem"
	defer func() { r.SureMs = time.Since(bas).Milliseconds() }()
	ip, err := s.Coz(ctx, ad)
	if err != nil {
		r.Hata = err.Error()
		return r
	}
	r.IP = ip
	c, err := s.Cevir(ctx, "tcp", net.JoinHostPort(ip, "443"))
	if err != nil {
		r.Hata = err.Error()
		return r
	}
	defer c.Close()
	ayar := tlsAyari(nil, ad)
	ayar.RootCAs = s.Kok
	r.isle(tls.Client(c, ayar).HandshakeContext(ctx))
	return r
}
