// Package anlat, teşhis türlerini ve yöntemleri kullanıcıya gösterilecek düz Türkçeye çevirir.
package anlat

import (
	"fmt"
	"strconv"
	"strings"

	"aralik/internal/teshis"
	"aralik/internal/yontem"
)

var turler = map[teshis.Tur]string{
	teshis.Acik:           "açık, engel yok",
	teshis.SNISessiz:      "SNI engeli: sitenin adı görülünce bağlantı sessizce yutuluyor",
	teshis.SNIRST:         "SNI engeli: sitenin adı görülünce bağlantı kesiliyor",
	teshis.IPEngeli:       "IP engeli: sunucunun adresine ulaşılamıyor, başka adresi açık",
	teshis.DNSEngeli:      "DNS engeli: düz DNS yanlış adres veriyor",
	teshis.SahteSertifika: "sahte sertifika: bağlantıya engel sayfası cevap veriyor",
	teshis.Yavaslatma:     "yavaşlatma",
	teshis.SiteKapali:     "site kapalı görünüyor",
	teshis.Bilinmiyor:     "sebebi anlaşılamadı",
}

func Tur(t teshis.Tur) string {
	if s, ok := turler[t]; ok {
		return s
	}
	return string(t)
}

// Yontem bir yöntem kimliğini anlatır ("bol:2" → "paketi 2. bayttan bölme").
func Yontem(kimlik string) string {
	y, err := yontem.Coz(kimlik)
	if err != nil {
		return kimlik
	}
	var p []string
	switch {
	case y.Tasima == "tunel":
		p = append(p, "tünel")
	case y.Hedef == "kardes":
		p = append(p, "aynı sunucuların başka adresi")
	case y.Hedef == "diger-ip":
		p = append(p, "sitenin başka IP'si")
	}
	if y.KayitBol > 0 {
		p = append(p, "TLS kaydını bölme")
	}
	if n := len(y.Bolme); n > 0 {
		switch {
		case y.Taban == "sni":
			p = append(p, "alan adının içinden bölme")
		case n == 1:
			p = append(p, "paketi "+strconv.Itoa(y.Bolme[0])+". bayttan bölme")
		default:
			s := make([]string, n)
			for i, b := range y.Bolme {
				s[i] = strconv.Itoa(b)
			}
			p = append(p, fmt.Sprintf("paketi %d parçaya bölme (%s. bayt)", n+1, strings.Join(s, ", ")))
		}
		if y.Gecikme > 0 {
			p = append(p, fmt.Sprintf("parçalar arası %d ms", y.Gecikme.Milliseconds()))
		}
	}
	if len(p) == 0 {
		return "doğrudan"
	}
	return strings.Join(p, " + ")
}
