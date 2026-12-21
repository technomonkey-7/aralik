package motor

import (
	"errors"
	"testing"

	"aralik/internal/hafiza"
)

func TestBaslangicKapaliDuraklatir(t *testing.T) {
	o := kurIle(t, func(yol string) {
		d, err := hafiza.Ac(yol)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.BaslangicYaz(true); err != nil {
			t.Fatal(err)
		}
		d.Kapat()
	})
	o.m.adim()
	o.bekle(Duraklatildi, 0)
	if err := o.m.Surdur(); err != nil {
		t.Fatal(err)
	}
	o.bekle(Calisiyor, 1)
}

// yeniden motoru aynı hafızayla, önceki kapanmadan (çökme) baştan kurar.
func (o *ortam) yeniden(acilis uint32) {
	o.t.Helper()
	a := o.m.a
	a.AcilisNo = func() uint32 { return acilis }
	o.m.kapat()
	m, err := Yeni(a)
	if err != nil {
		o.t.Fatal(err)
	}
	o.m = m
	o.t.Cleanup(m.kapat)
	m.adim()
}

func baslangicYaz(t *testing.T, kapali bool) func(string) {
	return func(yol string) {
		d, err := hafiza.Ac(yol)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.BaslangicYaz(kapali); err != nil {
			t.Fatal(err)
		}
		d.Kapat()
	}
}

// Çökme ve güncelleme servisi yeniden başlatır ama bilgisayar açılmış sayılmaz:
// kullanıcı son ne dediyse o geçerlidir.
func TestSecimAyniAcilistaKorunur(t *testing.T) {
	o := kurIle(t, baslangicYaz(t, true))
	o.yeniden(7)
	o.bekle(Duraklatildi, 0)
	if err := o.m.Surdur(); err != nil {
		t.Fatal(err)
	}
	o.yeniden(7)
	o.bekle(Calisiyor, 1)
	o.yeniden(8) // bilgisayar yeniden açıldı: ayar geçerli
	o.bekle(Duraklatildi, 0)

	o = kurIle(t, baslangicYaz(t, false))
	o.yeniden(7)
	o.bekle(Calisiyor, 1)
	if err := o.m.Duraklat(); err != nil {
		t.Fatal(err)
	}
	o.yeniden(7) // kapatılmış Aralık çökünce kendiliğinden açılmaz
	o.bekle(Duraklatildi, 0)
	o.yeniden(8)
	o.bekle(Calisiyor, 1)
}

func TestAcilisBilinmiyorsaAyarGecerli(t *testing.T) {
	o := kurIle(t, baslangicYaz(t, true))
	o.yeniden(0)
	if err := o.m.Surdur(); err != nil {
		t.Fatal(err)
	}
	o.yeniden(0)
	o.bekle(Duraklatildi, 0)
}

// Windows'un hızlı başlatmasında servis yeniden başlamaz, kapanmadan önceki
// haliyle sürer; ayarı oturumun açılması uygulatır.
func TestOturumAcilincaAyarUygulanir(t *testing.T) {
	o := kurIle(t, baslangicYaz(t, true))
	o.yeniden(7)
	if err := o.m.Surdur(); err != nil {
		t.Fatal(err)
	}
	if err := o.m.OturumAcildi(); err != nil {
		t.Fatal(err)
	}
	o.bekle(Duraklatildi, 0)
	o.yeniden(7) // eski seçim geri gelmez
	o.bekle(Duraklatildi, 0)

	o = kurIle(t, baslangicYaz(t, false))
	o.yeniden(7)
	if err := o.m.Duraklat(); err != nil {
		t.Fatal(err)
	}
	if err := o.m.OturumAcildi(); err != nil {
		t.Fatal(err)
	}
	o.bekle(Calisiyor, 1)
	kart := o.kartlar[len(o.kartlar)-1]
	if err := o.m.OturumAcildi(); err != nil { // zaten açıksa kart kapanıp açılmaz
		t.Fatal(err)
	}
	if o.kartlar[len(o.kartlar)-1] != kart || !kart.acik {
		t.Fatal("açık kart yeniden açıldı")
	}
}

// Ayarı değiştirmek o anki hali değiştirmez; hemen ardından çöküş de değiştirmemeli.
func TestAyarDegisinceOAnkiHalSurer(t *testing.T) {
	o := kurIle(t, baslangicYaz(t, false))
	o.yeniden(7)
	o.bekle(Calisiyor, 1)
	if err := errors.Join(o.m.d.BaslangicYaz(true), o.m.d.Kaydet()); err != nil {
		t.Fatal(err)
	}
	o.yeniden(7)
	o.bekle(Calisiyor, 1)
	o.yeniden(8)
	o.bekle(Duraklatildi, 0)
	if err := errors.Join(o.m.d.BaslangicYaz(false), o.m.d.Kaydet()); err != nil {
		t.Fatal(err)
	}
	o.yeniden(8)
	o.bekle(Duraklatildi, 0)
}
