package arayuz

import "testing"

// Laptop (%125, 1536×816 çalışma alanı) solda, 2560×1392 dış ekran sağında.
var (
	laptop = PencereYeri{0, 0, 1536, 816}
	dis    = PencereYeri{1536, 0, 2560, 1392}
)

func TestPencereAcilisi(t *testing.T) {
	for _, d := range []struct {
		ad      string
		son     *PencereYeri
		alanlar []PencereYeri
		ister   PencereYeri
	}{
		{"ilk açılışta birincil ekranın ortasında", nil, []PencereYeri{laptop, dis}, PencereYeri{298, 106, 940, 604}},
		{"yeri duruyorsa aynen", &PencereYeri{1700, 80, 1200, 800}, []PencereYeri{laptop, dis}, PencereYeri{1700, 80, 1200, 800}},
		{"ekranı çıkarılmışsa birincil ekranın ortasında", &PencereYeri{1700, 80, 1200, 700}, []PencereYeri{laptop}, PencereYeri{168, 58, 1200, 700}},
		{"küçük ekrana sığdırılır", &PencereYeri{100, 50, 2000, 1200}, []PencereYeri{laptop}, PencereYeri{0, 0, 1536, 816}},
		{"en küçük ölçünün altına inmez", &PencereYeri{100, 50, 752, 483}, []PencereYeri{laptop}, PencereYeri{100, 50, 860, 560}},
		{"kenardan taşan içeri çekilir", &PencereYeri{900, 400, 940, 604}, []PencereYeri{laptop}, PencereYeri{596, 212, 940, 604}},
		{"çok küçük ekranda başlık çubuğu görünür kalır", &PencereYeri{0, 0, 940, 604}, []PencereYeri{{0, 0, 800, 500}}, PencereYeri{0, 0, 860, 560}},
		{"ekran listesi boşsa dokunulmaz", &PencereYeri{5, 6, 940, 604}, nil, PencereYeri{5, 6, 940, 604}},
	} {
		if y := PencereAcilisi(d.son, d.alanlar); y != d.ister {
			t.Errorf("%s: %+v, istenen %+v", d.ad, y, d.ister)
		}
	}
}

func TestZemin(t *testing.T) {
	koyu, acik := [3]uint8{0x13, 0x12, 0x11}, [3]uint8{0xf6, 0xf5, 0xf1}
	for _, d := range []struct {
		tema    string
		windows bool
		ister   [3]uint8
	}{{"koyu", false, koyu}, {"acik", true, acik}, {"sistem", true, koyu}, {"sistem", false, acik}} {
		if z := Zemin(d.tema, d.windows); z != d.ister {
			t.Errorf("%s/%v: %x", d.tema, d.windows, z)
		}
	}
}

func TestPanelYeri(t *testing.T) {
	ekran := PencereYeri{0, 0, 1476, 816}
	for _, d := range []struct {
		ad          string
		ekran, alan PencereYeri
		x, y        int
	}{
		{"çubuk altta", ekran, PencereYeri{0, 0, 1476, 776}, 1128, 318},
		{"çubuk üstte", ekran, PencereYeri{0, 40, 1476, 776}, 1128, 48},
		{"çubuk solda", ekran, PencereYeri{60, 0, 1416, 816}, 68, 358},
		{"çubuk kendini gizliyor", ekran, ekran, 1128, 358},
		{"birincil ekran sağda", PencereYeri{1000, -200, 1476, 816}, PencereYeri{1000, -200, 1476, 776}, 2128, 118},
	} {
		if x, y := PanelYeri(d.ekran, d.alan, 340, 450, 8); x != d.x || y != d.y {
			t.Errorf("%s: %d,%d; istenen %d,%d", d.ad, x, y, d.x, d.y)
		}
	}
}
