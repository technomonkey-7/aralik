package arayuz

// Tam pencerenin ilk ölçüsü (belge bölüm 5).
const (
	PencereGenislik  = 940
	PencereYukseklik = 604
)

// PencereAcilisi tam pencerenin açılacağı yerdir: son kapatıldığı yer, ama
// bugünkü ekranlara göre. Arada monitör takılmış ya da çıkarılmış olabilir; o
// zaman eski yer ekran dışında kalabilir, eski boy da ekrana sığmayabilir.
// alanlar ekranların çalışma alanlarıdır, ilki birincil ekran.
func PencereAcilisi(son *PencereYeri, alanlar []PencereYeri) PencereYeri {
	y := PencereYeri{Genislik: PencereGenislik, Yukseklik: PencereYukseklik}
	if son != nil {
		y = *son
	}
	if len(alanlar) == 0 {
		return y
	}
	alan, enCok := alanlar[0], 0
	if son != nil {
		for _, a := range alanlar {
			if o := ortakAlan(y, a); o > enCok {
				alan, enCok = a, o
			}
		}
	}
	y.Genislik = max(pencereEnAzG, min(y.Genislik, alan.Genislik))
	y.Yukseklik = max(pencereEnAzY, min(y.Yukseklik, alan.Yukseklik))
	if enCok == 0 {
		y.X = alan.X + (alan.Genislik-y.Genislik)/2
		y.Y = alan.Y + (alan.Yukseklik-y.Yukseklik)/2
	}
	// Sığmıyorsa sol üst köşe (başlık çubuğu) görünür kalsın.
	y.X = max(alan.X, min(y.X, alan.X+alan.Genislik-y.Genislik))
	y.Y = max(alan.Y, min(y.Y, alan.Y+alan.Yukseklik-y.Yukseklik))
	return y
}

func ortakAlan(a, b PencereYeri) int {
	g := min(a.X+a.Genislik, b.X+b.Genislik) - max(a.X, b.X)
	y := min(a.Y+a.Yukseklik, b.Y+b.Yukseklik) - max(a.Y, b.Y)
	if g <= 0 || y <= 0 {
		return 0
	}
	return g * y
}

// Zemin sayfa çizilene kadar görünen renktir; ön yüzdeki zeminle aynıdır
// (uygulama.css). koyuWindows "sistem" temasında bakılan Windows ayarıdır.
func Zemin(tema string, koyuWindows bool) [3]uint8 {
	if tema == "koyu" || tema != "acik" && koyuWindows {
		return [3]uint8{0x13, 0x12, 0x11}
	}
	return [3]uint8{0xf6, 0xf5, 0xf1}
}

// PanelYeri panelin, simgenin yeri bilinmediğinde açılacağı yerdir: görev
// çubuğunun saat tarafındaki köşesi. Simge "gizli simgeler" okunun altındayken
// (yeni kurulumda hep öyledir) Windows yerini vermiyor.
func PanelYeri(ekran, alan PencereYeri, g, y, bosluk int) (int, int) {
	px := alan.X + alan.Genislik - g - bosluk
	py := alan.Y + alan.Yukseklik - y - bosluk
	if alan.X > ekran.X { // çubuk solda
		px = alan.X + bosluk
	}
	if alan.Y > ekran.Y { // çubuk üstte
		py = alan.Y + bosluk
	}
	return px, py
}
