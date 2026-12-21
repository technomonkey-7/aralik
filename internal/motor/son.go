package motor

import (
	"maps"
	"time"
)

// sonEnCokVarsayilan bellekte tutulan son kullanım sayısının sınırıdır.
const sonEnCokVarsayilan = 1000

// son öğrenilmiş sitelere en son ne zaman bağlanıldığıdır. Yalnız bellekte
// durur: diske, günlüğe ve tanı dosyasına yazılmaz; motor yeniden başlayınca
// boşalır. Arayüzün "Son kullanılanlar" listesi buradan gelir.
type son struct {
	zaman map[string]time.Time
}

// sonYaz ad öğrenilmiş bir siteye düşüyorsa zamanını yazar.
func (m *Motor) sonYaz(ad string) {
	kayitli, ok := m.d.Kayitli(ad)
	if !ok {
		return
	}
	an := m.a.Saat()
	m.sonMu.Lock()
	defer m.sonMu.Unlock()
	if m.son.zaman == nil {
		m.son.zaman = map[string]time.Time{}
	}
	if _, var_ := m.son.zaman[kayitli]; !var_ && len(m.son.zaman) >= m.sonEnCok {
		eski, eskiAn := "", time.Time{}
		for a, z := range m.son.zaman {
			if eski == "" || z.Before(eskiAn) {
				eski, eskiAn = a, z
			}
		}
		delete(m.son.zaman, eski)
	}
	m.son.zaman[kayitli] = an
}

// SonKullanim öğrenilmiş sitelerin son kullanım zamanlarının kopyasıdır.
func (m *Motor) SonKullanim() map[string]time.Time {
	m.sonMu.Lock()
	defer m.sonMu.Unlock()
	return maps.Clone(m.son.zaman)
}
