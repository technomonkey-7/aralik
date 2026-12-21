package arayuz

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

func TestSimgelerTam(t *testing.T) {
	goruldu := map[string]bool{}
	for _, h := range []SimgeHal{SimgeAcik, SimgeKapali, SimgeBekliyor, SimgeHata} {
		for _, acikCubuk := range []bool{false, true} {
			b := Simge(h, acikCubuk)
			if len(b) < 6 || !bytes.Equal(b[:4], []byte{0, 0, 1, 0}) {
				t.Fatalf("%v/%v ICO değil", h, acikCubuk)
			}
			n := int(binary.LittleEndian.Uint16(b[4:6]))
			var boylar []int
			for i := range n {
				g := int(b[6+16*i])
				if g == 0 {
					g = 256
				}
				boylar = append(boylar, g)
			}
			if !slices.Equal(boylar, []int{16, 20, 24, 32}) {
				t.Fatalf("%v/%v boylar: %v", h, acikCubuk, boylar)
			}
			goruldu[string(b)] = true
		}
	}
	if len(goruldu) != 8 {
		t.Fatalf("simgeler birbirinden farklı değil: %d", len(goruldu))
	}
}
