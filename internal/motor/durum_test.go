package motor

import (
	"errors"
	"testing"

	"aralik/internal/ag"
)

// Arayüz motorun Türkçe cümlesini göstermez; durumu koddan anlatır.
func TestDurumKod(t *testing.T) {
	t.Run("kart açılamadı", func(t *testing.T) {
		o := kur(t)
		o.yap(func() { o.kartHata = errors.New("sürücü yüklenemedi") })
		o.m.adim()
		if d := o.m.Durum(); d.Hal != Hata || d.Kod != "kart" {
			t.Fatalf("%+v", d)
		}
	})
	t.Run("ağ yok", func(t *testing.T) {
		o := kur(t)
		o.yap(func() { o.agHata = errors.New("varsayılan rota yok") })
		o.m.adim()
		if d := o.m.Durum(); d.Hal != Hata || d.Kod != "ag-yok" {
			t.Fatalf("%+v", d)
		}
	})
	t.Run("VPN denetimi hata verdi", func(t *testing.T) {
		o := kur(t)
		o.yap(func() { o.vpnHata = errors.New("bağdaştırıcılar okunamadı") })
		o.m.adim()
		if d := o.m.Durum(); d.Hal != Hata || d.Kod != "vpn-yoklama" {
			t.Fatalf("%+v", d)
		}
	})
	t.Run("VPN bekleniyor", func(t *testing.T) {
		o := kur(t)
		o.yap(func() { o.vpn = ag.VPN{Var: true, Ad: "Proton VPN"} })
		o.m.adim()
		if d := o.m.Durum(); d.Hal != VPNBekliyor || d.VPN != "Proton VPN" || d.Kod != "" {
			t.Fatalf("%+v", d)
		}
	})
	t.Run("çalışırken kod ve VPN boş", func(t *testing.T) {
		o := kur(t)
		o.m.adim()
		if d := o.m.Durum(); d.Hal != Calisiyor || d.Kod != "" || d.VPN != "" {
			t.Fatalf("%+v", d)
		}
	})
}
