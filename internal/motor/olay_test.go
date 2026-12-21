package motor

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"aralik/internal/ag"
	"aralik/internal/hafiza"
	"aralik/internal/sansurcu"
	"aralik/internal/teshis"
	"aralik/internal/yakala"
)

func (o *ortam) ayrintilar() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return strings.Join(o.ayrinti, "\n")
}

func icerir(t *testing.T, metin string, parcalar ...string) {
	t.Helper()
	for _, p := range parcalar {
		if !strings.Contains(metin, p) {
			t.Errorf("%q yok:\n%s", p, metin)
		}
	}
}

func TestTeshisAyrintiyaYazilir(t *testing.T) {
	o := kur(t)
	o.m.b.Sinandi(teshis.Sonuc{Ad: "dns.test", Tur: teshis.DNSEngeli, Kanit: []string{"birinci kanıt", "ikinci kanıt"}}, &hafiza.Site{Ad: "dns.test", Yontem: "dogrudan"}, nil)
	o.m.b.Sinandi(teshis.Sonuc{Ad: "hata.test", Tur: teshis.SNIRST}, nil, errors.New("hafıza yazılamadı"))
	icerir(t, o.ayrintilar(), "dns.test", "DNS engeli", "dogrudan", "birinci kanıt", "ikinci kanıt", "hata.test", "hafıza yazılamadı")
	icerir(t, strings.Join(o.m.Sayaclar(), "\n"), "teşhis dns: 1", "teşhis sni-rst: 1")
}

func TestBaglantiAyrintisi(t *testing.T) {
	o := kur(t)
	for range 3 {
		o.m.yak.Acildi(yakala.Olay{Ad: "a.test", Kapi: 443, Yol: "bol:2", Sure: 812 * time.Millisecond})
	}
	o.m.yak.Acildi(yakala.Olay{Ad: "a.test", Kapi: 443, Hata: errors.New("hiçbir yol açmadı")})
	o.m.yak.Acildi(yakala.Olay{Ad: "ech.test", Kapi: 443, Yol: "dogrudan", ECH: true})
	m := o.ayrintilar()
	icerir(t, m, "a.test:443 bol:2 812 ms", "hiçbir yol açmadı", "ECH")
	if n := strings.Count(m, "bol:2"); n != 1 {
		t.Errorf("aynı satır %d kez yazıldı:\n%s", n, m)
	}
	o.yap(func() { o.an = o.an.Add(olayTekrari) })
	o.m.yak.Acildi(yakala.Olay{Ad: "a.test", Kapi: 443, Yol: "bol:2"})
	if n := strings.Count(o.ayrintilar(), "bol:2"); n != 2 {
		t.Errorf("süre dolunca yeniden yazılmadı: %d", n)
	}
	icerir(t, strings.Join(o.m.Sayaclar(), "\n"), "yol bol:2: 4", "yol açılmadı: 1", "yol dogrudan: 1", "ECH: 1")
}

func TestBuyukAktarimHizi(t *testing.T) {
	o := kur(t)
	o.m.yak.Aktarildi("kucuk.test", 443, 1000, 10, time.Second)
	o.m.yak.Aktarildi("hiz.test", 8080, 1_000_000_000, 0, 10*time.Second)
	m := o.ayrintilar()
	icerir(t, m, "hiz.test:8080", "1000 MB", "800 Mbit/sn")
	if strings.Contains(m, "kucuk.test") {
		t.Errorf("küçük aktarım yazıldı:\n%s", m)
	}
	icerir(t, strings.Join(o.m.Sayaclar(), "\n"), "karttan gelen: 1000 MB", "kapı 8080: 1000 MB")
}

func TestDNSSayaci(t *testing.T) {
	o := kur(t)
	aSor(t, o.m, "bilinmeyen.test") // ağ ve şifreli DNS yok: cevaplanamaz
	if m := strings.Join(o.m.Sayaclar(), "\n"); !strings.Contains(m, "DNS ") {
		t.Fatalf("DNS soruları sayılmadı:\n%s", m)
	}
}

func TestHatTesti(t *testing.T) {
	// Bilinen siteler yalnız teşhis edilir: kullanıcının listesine girmezler.
	o := kur(t)
	s := sansurcu.Yeni(t, sansurcu.Kural{})
	s.Zehirle("discord.com", netip.MustParseAddr("195.175.254.2"))
	o.m.b.T = &teshis.Teshisci{Cevir: s.Cevir, Sifreli: s, Duz: s.DuzCozucu(), Kok: s.Kok(), ZararsizAd: "zararsiz.test", Sure: time.Second}
	l := o.m.HatTesti(t.Context())
	if len(l) != len(hatTestiAdlari) {
		t.Fatalf("%d sonuç", len(l))
	}
	i := slices.IndexFunc(l, func(s teshis.Sonuc) bool { return s.Ad == "discord.com" })
	if l[i].Tur != teshis.DNSEngeli {
		t.Fatalf("%+v", l[i])
	}
	if n := o.m.Durum().Site; n != 0 {
		t.Fatalf("hat testi %d site kaydetti", n)
	}
	an, son := o.m.SonHatTesti()
	if len(son) != len(l) || an.IsZero() {
		t.Fatalf("son test saklanmadı: %v, %d", an, len(son))
	}
	icerir(t, o.ayrintilar(), "hat testi", "discord.com", "DNS engeli")
}

func TestHatTestiVPNde(t *testing.T) {
	o := kur(t)
	var baglanti bool
	o.m.b.T.Cevir = o.m.hat.cevir(func(context.Context, string, string) (net.Conn, error) {
		baglanti = true
		return nil, errors.New("olmamalı")
	})
	o.yap(func() { o.vpn = ag.VPN{Var: true, Ad: "VPN"} })
	o.m.adim()
	for _, s := range o.m.HatTesti(t.Context()) {
		if s.Tur != teshis.Bilinmiyor {
			t.Errorf("%+v", s)
		}
	}
	if baglanti {
		t.Fatal("VPN varken dışarı bağlandı")
	}
}
