package kume

import (
	"math"
	"slices"
	"strconv"
	"testing"
)

func TestServisTablosu(t *testing.T) {
	k := Topla([]string{"discord.com", "cdn.discordapp.com", "gateway.discord.gg", "s.pinimg.com"})
	if len(k) != 2 {
		t.Fatalf("%+v", k)
	}
	if k[0].Ad != "Discord" || k[0].Alan != "discord.com" || !slices.Equal(k[0].Adlar, []string{"cdn.discordapp.com", "discord.com", "gateway.discord.gg"}) {
		t.Fatalf("Discord: %+v", k[0])
	}
	if k[1].Ad != "Pinterest" || !slices.Equal(k[1].Adlar, []string{"s.pinimg.com"}) {
		t.Fatalf("Pinterest: %+v", k[1])
	}
	if a := Alanlar("discord.com"); !slices.Contains(a, "discordapp.net") || !slices.Contains(a, "discord.media") || len(a) != 5 {
		t.Fatalf("Discord alanları: %v", a)
	}
}

func TestKayitliAlan(t *testing.T) {
	k := Topla([]string{"www.roblox.com", "api.roblox.com", "vpn-api.ornek.co.uk", "sites.google.com", "www.google.com"})
	ad := map[string]Kume{}
	for _, x := range k {
		ad[x.Ad] = x
	}
	if r := ad["Roblox"]; len(r.Adlar) != 2 {
		t.Fatalf("Roblox: %+v", k)
	}
	if o := ad["ornek.co.uk"]; o.Alan != "ornek.co.uk" || !slices.Equal(o.Adlar, []string{"vpn-api.ornek.co.uk"}) {
		t.Fatalf("kayıtlı alan: %+v", k)
	}
	// Google Sites tek addır: google.com'un geri kalanı ona katılmaz.
	if g := ad["Google Sites"]; !slices.Equal(g.Adlar, []string{"sites.google.com"}) || !slices.Equal(Alanlar(g.Alan), []string{"sites.google.com"}) {
		t.Fatalf("Google Sites: %+v", k)
	}
	if g := ad["google.com"]; !slices.Equal(g.Adlar, []string{"www.google.com"}) {
		t.Fatalf("google.com: %+v", k)
	}
	if alan, gorunen := Bul("Cdn.DiscordApp.com."); alan != "discord.com" || gorunen != "Discord" {
		t.Fatalf("Bul: %q %q", alan, gorunen)
	}
	if a := Alanlar("ornek.co.uk"); !slices.Equal(a, []string{"ornek.co.uk"}) {
		t.Fatalf("tablo dışı alanlar: %v", a)
	}
}

func TestSiralamaTurkce(t *testing.T) {
	k := Topla([]string{"zeta.com", "çiçek.com", "cam.com", "ışık.com", "ilk.com"})
	var adlar []string
	for _, x := range k {
		adlar = append(adlar, x.Ad)
	}
	if !slices.Equal(adlar, []string{"cam.com", "çiçek.com", "ışık.com", "ilk.com", "zeta.com"}) {
		t.Fatalf("%v", adlar)
	}
}

func TestRenkSabit(t *testing.T) {
	for _, alan := range []string{"discord.com", "ornek.co.uk", "t24.com.tr", "x"} {
		r := Renk(alan)
		if r != Renk(alan) || !slices.Contains(palet[:], r) {
			t.Fatalf("%s: %s", alan, r)
		}
	}
	if len(palet) != 12 {
		t.Fatal("palet 12 renk olmalı")
	}
	// Baş harf beyaz yazılır: her renkte okunmalı.
	for _, r := range palet {
		if c := karsitlik(r); c < 4.5 {
			t.Errorf("%s beyazla %.2f:1", r, c)
		}
	}
}

func karsitlik(hex string) float64 {
	l := 0.0
	for i, k := range []float64{0.2126, 0.7152, 0.0722} {
		v, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c := float64(v) / 255
		if c <= 0.03928 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		l += k * c
	}
	return 1.05 / (l + 0.05)
}
