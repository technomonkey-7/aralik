package ag

import (
	"regexp"
	"testing"
)

func TestKimlik(t *testing.T) {
	if testing.Short() {
		t.Skip("ağ gerektirir")
	}
	a, err := Kimlik()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{12}$`).MatchString(a) {
		t.Fatalf("12 karakterlik onaltılık beklenirdi: %q", a)
	}
	b, err := Kimlik()
	if err != nil || a != b {
		t.Fatalf("iki çağrı aynı olmalı: %q %q %v", a, b, err)
	}
}

func TestMacKimlik(t *testing.T) {
	m := []byte{0xde, 0xad, 0xbe, 0xef, 0x00, 0x01}
	a, b := macKimlik(m), macKimlik(m)
	if len(a) != 12 || a != b {
		t.Fatalf("kimlik = %q %q", a, b)
	}
	if macKimlik([]byte{1, 2, 3, 4, 5, 6}) == a {
		t.Fatal("farklı MAC farklı kimlik vermeli")
	}
}
