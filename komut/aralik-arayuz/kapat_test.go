package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// Sihirbaz güncellerken ve kaldırırken paneli zorla öldürmek yerine bununla
// kapatır; öldürülen programın simgesi saatin yanında hayalet olarak kalıyor.
func TestKapatmaIstegi(t *testing.T) {
	ad := fmt.Sprintf(`Local\aralik.deneme.%d`, os.Getpid())
	if kapatIste(ad) {
		t.Fatal("dinleyen yokken istek gitti")
	}
	geldi := make(chan struct{})
	birak, err := kapatDinle(ad, func() { close(geldi) })
	if err != nil {
		t.Fatal(err)
	}
	defer birak()
	if !kapatIste(ad) {
		t.Fatal("istek gitmedi")
	}
	select {
	case <-geldi:
	case <-time.After(5 * time.Second):
		t.Fatal("istek ulaşmadı")
	}
}
