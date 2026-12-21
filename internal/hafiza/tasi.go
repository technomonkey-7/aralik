package hafiza

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"

	"aralik/internal/yollar"
	"aralik/internal/yontem"
)

// Tasi kaynak hafızayı hedefe kopyalar ve taşınan site sayısını verir. Kaynağı
// sıradan bir kullanıcı yazmış olabilir: yalnız geçerli alan adları ve
// yöntemler geçer. Hedef varsa dokunulmaz; kaynak değişmez, yoksa hata olmaz.
func Tasi(kaynak, hedef string) (site int, err error) {
	if _, err := os.Stat(hedef); err == nil {
		return 0, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("hedef hafıza denetlenemedi: %w", err)
	}
	v, err := oku(kaynak)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	for ag, a := range v.Aglar {
		if a == nil {
			delete(v.Aglar, ag)
			continue
		}
		a.ayikla()
		site += len(a.Siteler)
	}
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return 0, fmt.Errorf("hafıza kodlanamadı: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(hedef), 0o755); err != nil {
		return 0, err
	}
	if err := (&Depo{yol: hedef}).dosyayaYaz(b); err != nil {
		return 0, err
	}
	return site, nil
}

func yontemGecerli(k string) bool { _, err := yontem.Coz(k); return err == nil }

// ayikla geçersiz kayıtları siler.
func (a *agVeri) ayikla() {
	for ad, s := range a.Siteler {
		if s.Ad != ad || !yollar.AlanAdi(ad) || !yontemGecerli(s.Yontem) {
			delete(a.Siteler, ad)
		}
	}
	for _, t := range a.Hat {
		for k, s := range t {
			if s == nil || !yontemGecerli(k) {
				delete(t, k)
			}
		}
	}
	for p, l := range a.Kusur {
		l = slices.DeleteFunc(l, func(k string) bool { return !yontemGecerli(k) })
		if _, err := netip.ParsePrefix(p); err != nil || len(l) == 0 {
			delete(a.Kusur, p)
			continue
		}
		a.Kusur[p] = l
	}
	for k := range a.Dogrulama {
		if !yontemGecerli(k) {
			delete(a.Dogrulama, k)
		}
	}
}
