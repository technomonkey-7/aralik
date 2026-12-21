package hafiza

import (
	"slices"
	"strings"
	"time"
)

// IPTV engelli yayınların açılıp açılmayacağı ayarıdır; yazılmamışsa açıktır.
func (d *Depo) IPTV() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return !d.v.IPTVKapali
}

// IPTVYaz ayarı saklar.
func (d *Depo) IPTVYaz(acik bool) error {
	d.mu.Lock()
	hemen := d.degistir(func(v *dosya) { v.IPTVKapali = !acik })
	d.mu.Unlock()
	return d.bitir(hemen)
}

// YayinEngelli sunucunun yayın cevaplarının bu ağda yutulduğunun öğrenildiğini
// söyler. Alt adlar kapsanmaz: her sunucu ayrı öğrenilir.
func (d *Depo) YayinEngelli(ag, ad string) bool {
	ad = strings.ToLower(strings.TrimSuffix(ad, "."))
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.v.ag(ag, false)
	if a == nil {
		return false
	}
	_, ok := a.Yayin[ad]
	return ok
}

// YayinYaz sunucuyu bu ağda engelli diye kaydeder.
func (d *Depo) YayinYaz(ag, ad string, an time.Time) error {
	ad = strings.ToLower(strings.TrimSuffix(ad, "."))
	d.mu.Lock()
	hemen := d.degistir(func(v *dosya) {
		a := v.ag(ag, true)
		if a.Yayin == nil {
			a.Yayin = map[string]time.Time{}
		}
		a.Yayin[ad] = an
	})
	d.mu.Unlock()
	return d.bitir(hemen)
}

// Yayinlar bütün ağlarda öğrenilmiş engelli yayın sunucularını sıralı ve
// tekrarsız verir.
func (d *Depo) Yayinlar() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, a := range d.v.Aglar {
		for ad := range a.Yayin {
			out = append(out, ad)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// YayinlariSil öğrenilmiş bütün yayın sunucularını siler.
func (d *Depo) YayinlariSil() error {
	d.mu.Lock()
	hemen := d.degistir(func(v *dosya) {
		for _, a := range v.Aglar {
			a.Yayin = nil
		}
	})
	d.mu.Unlock()
	return d.bitir(hemen)
}
