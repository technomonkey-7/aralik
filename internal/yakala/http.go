package yakala

import (
	"bufio"
	"context"
	"errors"
	"net"
	"time"

	"aralik/internal/yollar"
)

// http düz HTTP bağlantısını taşır. Sansürcü 80. kapıda Host başlığına bakıyor
// ve bölme işe yaramıyor (ölçüldü); engelli sitede istek https'ye
// yönlendirilir. İstek sunucuya en çok bir kez gider; IPTV yayını ayrıdır
// (bkz. yayin.go). 80 dışındaki kapılarda yalnız yayın sunucusu aranır.
func (y *Yakalayici) http(ctx context.Context, c net.Conn, kabul func() error, a Akis) {
	br := bufio.NewReader(c)
	kapi80 := a.Hedef.Port() == 80
	engelli := kapi80 && y.yonlendirilir(a.Ad)
	var uzak net.Conn
	if !engelli && !y.YayinMi(a.Ad) {
		var err error
		if uzak, err = y.duz(ctx, a); err != nil {
			return
		}
		defer uzak.Close()
	}
	if kabul() != nil {
		return
	}
	_ = c.SetReadDeadline(time.Now().Add(ilkSoz))
	_, err := br.Peek(1)
	if zamanAsimi(err) && uzak != nil {
		_ = c.SetReadDeadline(time.Time{})
		y.tasi(ctx, c, uzak, br, a.Ad, a.Hedef.Port()) // sunucu önce konuşuyor olabilir
		return
	}
	_ = c.SetReadDeadline(time.Now().Add(ilkKayit))
	istek, err := yollar.IstekOku(br)
	_ = c.SetReadDeadline(time.Time{})
	if err != nil && !errors.Is(err, yollar.ErrHTTPDegil) {
		return
	}
	ad := a.Ad
	if ad == "" {
		if ad = yollar.Host(istek); ad != "" {
			y.goruldu(ad)
			engelli = kapi80 && y.yonlendirilir(ad)
		}
	}
	if y.yayinAcik(ad) && yayinIstegi(istek) || y.YayinMi(ad) && istekOkunur(istek) {
		if uzak != nil {
			_ = uzak.Close()
		}
		y.yayinTasi(ctx, c, br, istek, ad, a.hedef())
		return
	}
	yonlendirme, olur := yollar.HTTPSe(istek, ad)
	olur = olur && kapi80
	if engelli && olur {
		_, _ = c.Write(yonlendirme)
		return
	}
	if uzak == nil {
		y.ham(ctx, c, br, istek, a)
		return
	}
	if _, err := uzak.Write(istek); err != nil {
		return
	}
	if !olur || y.haric(ad) {
		if kapi80 {
			y.sina(ad)
		}
		y.tasi(ctx, c, uzak, br, ad, a.Hedef.Port())
		return
	}
	// Cevap sağlayıcının engel sayfasıysa ya da gelmeden sitenin engelli olduğu
	// anlaşılırsa https'ye yönlendir.
	y.sina(ad)
	ubr := bufio.NewReader(uzak)
	cevap := make(chan error, 1)
	go func() { _, err := ubr.Peek(1); cevap <- err }()
	tik := time.NewTicker(engelBakis)
	defer tik.Stop()
	for {
		select {
		case err := <-cevap:
			if err != nil {
				return
			}
			if b, _ := ubr.Peek(ubr.Buffered()); yollar.EngelSayfasi(b) {
				_, _ = c.Write(yonlendirme)
				return
			}
			y.tasi(ctx, c, &onekli{Conn: uzak, r: ubr}, br, ad, a.Hedef.Port())
			return
		case <-ctx.Done():
			_ = uzak.Close()
			<-cevap
			return
		case <-tik.C:
			if y.yonlendirilir(ad) {
				_ = uzak.Close()
				<-cevap
				_, _ = c.Write(yonlendirme)
				return
			}
		}
	}
}

// yonlendirilir adın bu ağda, doğrudan yolun açmadığı bir engelli site olduğunu söyler.
func (y *Yakalayici) yonlendirilir(ad string) bool {
	s, ok := y.kayit(ad)
	return ok && s.Yontem != "dogrudan" && !y.haric(ad)
}
