package arayuz

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type sahteServis struct {
	durdur  atomic.Int32
	durunca time.Time // bu andan sonra durmuş sayılır; sıfır: hiç durmaz
	durHata error
	mu      sync.Mutex
}

func (s *sahteServis) Durdur(context.Context) error {
	s.durdur.Add(1)
	return s.durHata
}
func (s *sahteServis) Baslat(context.Context) error { return nil }
func (s *sahteServis) Calisiyor() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.durunca.IsZero() || time.Now().Before(s.durunca), nil
}

func TestCikBekler(t *testing.T) {
	s := &sahteServis{durunca: time.Now().Add(300 * time.Millisecond)}
	var kapandi atomic.Int32
	var calisiyordu bool
	c := &Cikis{Servis: s, Kapat: func(err error) {
		calisiyordu, _ = s.Calisiyor()
		if err != nil {
			t.Errorf("hata: %v", err)
		}
		kapandi.Add(1)
	}}
	if err := c.Cik(context.Background()); err != nil {
		t.Fatal(err)
	}
	if kapandi.Load() != 1 || calisiyordu {
		t.Fatalf("kapat %d kez, motor çalışırken: %v", kapandi.Load(), calisiyordu)
	}
}

func TestCikSureDolar(t *testing.T) {
	s := &sahteServis{} // hiç durmaz
	var gelen error
	c := &Cikis{Servis: s, Sure: 100 * time.Millisecond, Kapat: func(err error) { gelen = err }}
	bas := time.Now()
	err := c.Cik(context.Background())
	if err == nil || gelen == nil || time.Since(bas) > 2*time.Second {
		t.Fatalf("err %v, kapat'a gelen %v, %v", err, gelen, time.Since(bas))
	}
}

func TestCikDurduramazsa(t *testing.T) {
	s := &sahteServis{durHata: errors.New("erişim engellendi")}
	var gelen error
	c := &Cikis{Servis: s, Kapat: func(err error) { gelen = err }}
	if err := c.Cik(context.Background()); err == nil || gelen == nil {
		t.Fatalf("%v %v", err, gelen)
	}
}

func TestCikIkiKez(t *testing.T) {
	s := &sahteServis{durunca: time.Now().Add(200 * time.Millisecond)}
	var kapandi atomic.Int32
	c := &Cikis{Servis: s, Kapat: func(error) { kapandi.Add(1) }}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if err := c.Cik(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if s.durdur.Load() != 1 || kapandi.Load() != 1 {
		t.Fatalf("durdur %d, kapat %d", s.durdur.Load(), kapandi.Load())
	}
}
