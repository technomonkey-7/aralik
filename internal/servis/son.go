package servis

import (
	"time"

	"aralik/internal/anlat"
	"aralik/internal/iletisim"
	"aralik/internal/teshis"
	"aralik/internal/yakala"
)

// sonEkle liste cevabına bellekteki son kullanım zamanlarını ekler.
func sonEkle(c *iletisim.Cevap, son map[string]time.Time) {
	for i := range c.Siteler {
		c.Siteler[i].SonKullanim = son[c.Siteler[i].Ad]
	}
}

// yayinEkle iptv cevabına motorun bu çalışmada tanıdığı sunucuları da koyar.
func yayinEkle(c *iletisim.Cevap, l []yakala.Yayin) {
	c.Yayinlar = nil
	for _, y := range l {
		c.Yayinlar = append(c.Yayinlar, iletisim.YayinBilgi{Ad: y.Ad, Engelli: y.Engelli})
	}
}

// hatCevabi hat testinin sonucunu ekran ve komut satırı için yazar.
func hatCevabi(l []teshis.Sonuc) iletisim.Cevap {
	c := iletisim.Cevap{Tamam: true}
	for _, s := range l {
		c.Hat = append(c.Hat, iletisim.HatSonucu{Ad: s.Ad, Tur: string(s.Tur)})
		c.Satirlar = append(c.Satirlar, s.Ad+": "+anlat.Tur(s.Tur))
		for _, k := range s.Kanit {
			c.Satirlar = append(c.Satirlar, "  - "+k)
		}
	}
	return c
}
