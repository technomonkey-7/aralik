package servis

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestKlasorBaskasinin(t *testing.T) {
	// Klasörü kurulumdan önce sıradan bir kullanıcı hazırlamış.
	yol := filepath.Join(t.TempDir(), "Aralik")
	if err := os.Mkdir(yol, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(yol, "hafiza.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := veriKlasoru(yol); err == nil || !strings.Contains(err.Error(), "sahibi") {
		t.Fatalf("başkasının klasörü kabul edildi: %v", err)
	}
}

func TestKlasorBaglanti(t *testing.T) {
	// Klasör yerine başka yere götüren bir bağlantı noktası konmuş.
	asil := t.TempDir()
	yol := filepath.Join(t.TempDir(), "Aralik")
	if err := baglantiNoktasi(yol, asil); err != nil {
		t.Skip("bağlantı noktası oluşturulamadı:", err)
	}
	if err := veriKlasoru(yol); err == nil || !strings.Contains(err.Error(), "bağlantı") {
		t.Fatalf("bağlantı noktası kabul edildi: %v", err)
	}
}

func TestVeriIzni(t *testing.T) {
	sd, err := windows.SecurityDescriptorFromString(veriIzni)
	if err != nil {
		t.Fatal(err)
	}
	sahip, _, err := sd.Owner()
	if err != nil || !guvenilir(sahip) {
		t.Fatalf("sahip %v, %v", sahip, err)
	}
	s := sd.String()
	if !strings.Contains(s, "D:P(") || strings.Count(s, "(A;") != 2 {
		t.Fatalf("yalnız SYSTEM ve yöneticiler olmalı, üstten izin almamalı: %s", s)
	}
	for _, herkes := range []string{";;;BU)", ";;;WD)", ";;;AU)", ";;;IU)"} {
		if strings.Contains(s, herkes) {
			t.Fatalf("kullanıcılara izin var: %s", s)
		}
	}
}

func TestGunlukSinirli(t *testing.T) {
	yol := filepath.Join(t.TempDir(), "motor.log")
	g := &gunluk{yol: yol, enCok: 1000}
	for range 100 {
		g.Yaz("elli bayttan uzunca bir günlük satırı, tekrar tekrar")
	}
	a, _ := os.Stat(yol)
	b, _ := os.Stat(yol + ".eski")
	if a == nil || b == nil || a.Size() > 1100 || b.Size() > 1100 {
		t.Fatalf("günlük sınırı tutmadı: %v %v", a, b)
	}
}

// baglantiNoktasi yol'u hedef klasöre götüren bir bağlantı noktası (junction) yapar; yönetici istemez.
func baglantiNoktasi(yol, hedef string) error {
	return exec.Command("cmd", "/c", "mklink", "/J", yol, hedef).Run()
}
