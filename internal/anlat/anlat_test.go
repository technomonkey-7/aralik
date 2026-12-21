package anlat

import (
	"testing"

	"aralik/internal/teshis"
	"aralik/internal/yontem"
)

func TestYontem(t *testing.T) {
	for _, c := range []struct{ kimlik, beklenen string }{
		{"dogrudan", "doğrudan"},
		{"bol:2", "paketi 2. bayttan bölme"},
		{"bol:1,40", "paketi 3 parçaya bölme (1, 40. bayt)"},
		{"sni:0", "alan adının içinden bölme"},
		{"kardes", "aynı sunucuların başka adresi"},
		{"tunel", "tünel"},
		{"bozuk-kimlik", "bozuk-kimlik"},
	} {
		if g := Yontem(c.kimlik); g != c.beklenen {
			t.Errorf("%s: %q, beklenen %q", c.kimlik, g, c.beklenen)
		}
	}
	for _, y := range yontem.Temel() {
		if Yontem(y.Kimlik()) == y.Kimlik() && y.Kimlik() != "dogrudan" {
			t.Errorf("%s anlatılmıyor", y.Kimlik())
		}
	}
}

func TestTurHepsiAnlatilir(t *testing.T) {
	for _, tur := range teshis.Turler() {
		if Tur(tur) == string(tur) {
			t.Errorf("%s için açıklama yok", tur)
		}
	}
}
