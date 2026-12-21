// Package yollar bağlantının ilk TLS paketini (ClientHello) seçilen yönteme
// göre parçalara bölüp yollar.
package yollar

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"time"

	"aralik/internal/yontem"
)

// Cevirici ağ ve adresle bağlantı kurar (net.Dialer.DialContext imzası).
type Cevirici func(ctx context.Context, ag, adres string) (net.Conn, error)

// ErrTLSDegil ilk baytların bir TLS el sıkışma kaydı olmadığını bildirir.
var ErrTLSDegil = errors.New("ilk paket bir TLS kaydı değil")

const (
	kayitBaslik  = 5
	kayitEnFazla = 16384
)

// KayitOku r'den ilk TLS kaydını tam okur (en çok 5+16384 bayt). İlk bayt
// 0x16 değilse (ya da kayıt boyu geçersizse) ErrTLSDegil ve o ana kadar
// okunan baytlar döner; böylece veri kaybolmaz. Kayıt eksik kalırsa okunan
// baytlar ve io.ErrUnexpectedEOF döner. Kaydın ötesine okumaz.
func KayitOku(r io.Reader) ([]byte, error) {
	buf := make([]byte, kayitBaslik+kayitEnFazla)
	n, err := io.ReadFull(r, buf[:1])
	if err != nil {
		return buf[:n], err
	}
	if buf[0] != 0x16 {
		// TLS değil: elde olanı da al ki çağıran hepsini aktarabilsin.
		m, _ := r.Read(buf[1:])
		return buf[:1+m], ErrTLSDegil
	}
	n, err = io.ReadFull(r, buf[1:kayitBaslik])
	n++
	if err != nil {
		return buf[:n], unexpected(err)
	}
	uz := int(buf[3])<<8 | int(buf[4])
	if uz > kayitEnFazla {
		return buf[:kayitBaslik], ErrTLSDegil
	}
	m, err := io.ReadFull(r, buf[kayitBaslik:kayitBaslik+uz])
	if err != nil {
		return buf[:kayitBaslik+m], unexpected(err)
	}
	return buf[:kayitBaslik+uz], nil
}

// acilisEnFazla birden çok kayda bölünmüş ClientHello'nun okunacak en çok baytıdır.
const acilisEnFazla = 64 << 10

// AcilisOku, KayitOku gibidir ama ClientHello birden çok TLS kaydına
// bölünmüşse hepsini okur: sunucu ileti tamamlanmadan cevap vermez.
func AcilisOku(r io.Reader) ([]byte, error) {
	tum, err := KayitOku(r)
	if err != nil {
		return tum, err
	}
	ileti := slices.Clone(tum[kayitBaslik:])
	for {
		if len(ileti) > 0 && ileti[0] != 1 {
			return tum, nil // ClientHello değil: ne olduğuna sunucu karar versin
		}
		if len(ileti) >= 4 {
			if gerek := 4 + int(ileti[1])<<16 + int(ileti[2])<<8 + int(ileti[3]); len(ileti) >= gerek {
				return tum, nil
			} else if gerek > acilisEnFazla {
				return tum, errors.New("TLS açılışı çok uzun")
			}
		}
		k, err := KayitOku(r)
		tum = append(tum, k...)
		if err != nil {
			return tum, err
		}
		ileti = append(ileti, k[kayitBaslik:]...)
		if len(tum) > acilisEnFazla {
			return tum, errors.New("TLS açılışı çok uzun")
		}
	}
}

func unexpected(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// enAzAra parçalar arasındaki en kısa bekleme. Hemen arka arkaya yazılan parçalar ağ yığınında ya da
// antivirüsün ağ süzgecinde birleşip hatta tek paket çıkabiliyor; o zaman bölme işe yaramıyor.
// 17.12.2026'da ölçüldü (Superonline, Windows 11): beklemesiz 26/30, 1 ms ile 30/30. 10 ms pay bırakır.
const enAzAra = 10 * time.Millisecond

// Yolla kayit'i y yöntemine göre w'ye yazar: önce KayitBol varsa ilk TLS
// kaydı iki kayda ayrılır, sonra Bolme kesimleri bu yeni akışa uygulanır ve
// her parça ayrı Write ile, aralarında Gecikme beklenerek yazılır.
// Hedef ve Tasima alanlarıyla ilgilenmez.
func Yolla(w io.Writer, kayit []byte, y yontem.Yontem) error {
	for i, p := range Parcala(kayit, y) {
		if i > 0 {
			time.Sleep(max(y.Gecikme, enAzAra))
		}
		if _, err := w.Write(p); err != nil {
			return err
		}
	}
	return nil
}

// Parcala kaydı yönteme göre hatta gidecek parçalara ayırır; hiçbir şey yazmaz.
func Parcala(kayit []byte, y yontem.Yontem) [][]byte {
	akis := kayit
	// ad konumu: özgün kayıttaki orta nokta (SNI yoksa -1)
	orta := -1
	if y.Taban == "sni" && len(y.Bolme) > 0 {
		if _, bas, son, ok := SNI(kayit); ok {
			orta = bas + (son-bas)/2
		}
	}
	if y.KayitBol > 0 && len(kayit) >= kayitBaslik && kayit[0] == 0x16 {
		uz := int(kayit[3])<<8 | int(kayit[4])
		if y.KayitBol < uz && kayitBaslik+uz <= len(kayit) {
			akis = make([]byte, 0, len(kayit)+kayitBaslik)
			akis = append(akis, kayit[:3]...)
			akis = append(akis, byte(y.KayitBol>>8), byte(y.KayitBol))
			akis = append(akis, kayit[kayitBaslik:kayitBaslik+y.KayitBol]...)
			akis = append(akis, kayit[:3]...)
			ikinci := uz - y.KayitBol
			akis = append(akis, byte(ikinci>>8), byte(ikinci))
			akis = append(akis, kayit[kayitBaslik+y.KayitBol:]...)
			if orta >= kayitBaslik+y.KayitBol {
				orta += kayitBaslik // ikinci kaydın başlığı araya girdi
			}
		}
	}

	taban := 0
	if y.Taban == "sni" && orta >= 0 {
		taban = orta
	}
	var kesim []int
	onceki := 0
	for _, k := range y.Bolme {
		p := taban + k
		if p <= onceki || p >= len(akis) {
			continue
		}
		kesim = append(kesim, p)
		onceki = p
	}

	parcalar := make([][]byte, 0, len(kesim)+1)
	onceki = 0
	for _, p := range append(kesim, len(akis)) {
		parcalar = append(parcalar, akis[onceki:p])
		onceki = p
	}
	return parcalar
}
