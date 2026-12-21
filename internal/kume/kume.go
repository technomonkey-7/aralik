// Package kume motorun ham alan adlarını kullanıcının tanıdığı sitelere toplar:
// cdn.discordapp.com ile gateway.discord.gg aynı "Discord"dur.
package kume

import (
	"hash/fnv"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Kume bir sitedir. Ad gösterilen addır, Alan kümenin anahtarı (ilk alan adı),
// Adlar kümeye düşen ham adlar (sıralı).
type Kume struct {
	Ad    string
	Alan  string
	Adlar []string
}

func norm(ad string) string { return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ad), ".")) }

func altinda(ad, alan string) bool { return ad == alan || strings.HasSuffix(ad, "."+alan) }

// Bul adın kümesini verir: alan kümenin anahtarı, gorunen gösterilen ad.
func Bul(ad string) (alan, gorunen string) {
	ad = norm(ad)
	for _, s := range servisler {
		for _, a := range s.alanlar {
			if altinda(ad, a) {
				return s.alanlar[0], s.ad
			}
		}
	}
	alan, err := publicsuffix.EffectiveTLDPlusOne(ad)
	if err != nil {
		alan = ad
	}
	return alan, alan
}

// Alanlar kümenin bütün alan adlarını verir (hariç tutmak için).
func Alanlar(alan string) []string {
	alan = norm(alan)
	for _, s := range servisler {
		if s.alanlar[0] == alan {
			return slices.Clone(s.alanlar)
		}
	}
	return []string{alan}
}

// Topla adları kümelere toplar; kümeler gösterilen ada göre Türkçe sıralıdır.
func Topla(adlar []string) []Kume {
	yer := map[string]int{}
	var out []Kume
	for _, ad := range adlar {
		ad = norm(ad)
		if ad == "" {
			continue
		}
		alan, gorunen := Bul(ad)
		i, ok := yer[alan]
		if !ok {
			i = len(out)
			yer[alan] = i
			out = append(out, Kume{Ad: gorunen, Alan: alan})
		}
		if !slices.Contains(out[i].Adlar, ad) {
			out[i].Adlar = append(out[i].Adlar, ad)
		}
	}
	c := collate.New(language.Turkish, collate.IgnoreCase)
	for i := range out {
		slices.Sort(out[i].Adlar)
	}
	slices.SortStableFunc(out, func(a, b Kume) int { return c.CompareString(a.Ad, b.Ad) })
	return out
}

// Renk sitenin baş harfinin zeminidir; aynı alan her zaman aynı rengi alır.
func Renk(alan string) string {
	h := fnv.New32a()
	h.Write([]byte(norm(alan)))
	return palet[h.Sum32()%uint32(len(palet))]
}
