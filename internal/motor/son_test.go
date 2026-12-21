package motor

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"aralik/internal/hafiza"
)

func (o *ortam) kaydet(adlar ...string) {
	o.t.Helper()
	for _, ad := range adlar {
		if err := o.m.Beyin().D.SiteYaz("ev", hafiza.Site{Ad: ad, Yontem: "bol:2", Tur: "sni-sessiz"}); err != nil {
			o.t.Fatal(err)
		}
	}
}

func TestSonKullanimYalnizKayitli(t *testing.T) {
	o := kur(t)
	o.kaydet("discord.com")
	o.m.goruldu("cdn.discord.com")
	o.m.goruldu("bilinmeyen.com")
	s := o.m.SonKullanim()
	if len(s) != 1 || !s["discord.com"].Equal(o.an) {
		t.Fatalf("%v", s)
	}
}

func TestSonKullanimDiskeYazilmaz(t *testing.T) {
	o := kur(t)
	o.kaydet("discord.com")
	d := o.m.Beyin().D
	if err := d.Kaydet(); err != nil {
		t.Fatal(err)
	}
	once, _ := os.ReadFile(o.yol)
	o.gec(time.Hour)
	o.m.goruldu("discord.com")
	if err := d.Kaydet(); err != nil {
		t.Fatal(err)
	}
	sonra, _ := os.ReadFile(o.yol)
	if !bytes.Equal(once, sonra) {
		t.Fatal("son kullanım hafıza dosyasını değiştirdi")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if strings.Contains(strings.Join(o.gunluk, "\n"), "discord") {
		t.Fatal("günlükte site adı var")
	}
}

func TestSonKullanimSinir(t *testing.T) {
	o := kur(t)
	o.m.sonEnCok = 3
	for i := range 4 {
		o.kaydet(fmt.Sprintf("s%d.test", i))
	}
	for i := range 4 {
		o.yap(func() { o.an = o.an.Add(time.Minute) })
		o.m.goruldu(fmt.Sprintf("s%d.test", i))
	}
	s := o.m.SonKullanim()
	if _, ok := s["s0.test"]; ok || len(s) != 3 {
		t.Fatalf("en eskisi düşmedi: %v", s)
	}
	s["s1.test"] = time.Time{}
	if o.m.SonKullanim()["s1.test"].IsZero() {
		t.Fatal("kopya değil")
	}
}
