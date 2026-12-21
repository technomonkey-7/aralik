package servis

import (
	"testing"
	"time"

	"aralik/internal/iletisim"
	"aralik/internal/teshis"
)

func TestSonKullanimEklenir(t *testing.T) {
	an := time.Date(2026, 12, 18, 21, 0, 0, 0, time.UTC)
	c := iletisim.Cevap{Siteler: []iletisim.SiteBilgi{{Ad: "discord.com"}, {Ad: "t24.com.tr"}}}
	sonEkle(&c, map[string]time.Time{"discord.com": an, "baska.test": an})
	if !c.Siteler[0].SonKullanim.Equal(an) || !c.Siteler[1].SonKullanim.IsZero() {
		t.Fatalf("%+v", c.Siteler)
	}
}

func TestHatCevabi(t *testing.T) {
	c := hatCevabi([]teshis.Sonuc{{Ad: "discord.com", Tur: teshis.DNSEngeli, Kanit: []string{"kanıt"}}})
	if !c.Tamam || len(c.Hat) != 1 || c.Hat[0] != (iletisim.HatSonucu{Ad: "discord.com", Tur: "dns"}) || len(c.Satirlar) != 2 {
		t.Fatalf("%+v", c)
	}
}
