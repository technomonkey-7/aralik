// Package beyin canlı bağlantılar için yol seçer: bilinen sitede kayıtlı
// yöntemi hemen kullanır, bilinmeyende doğrudan yolla hat bilgisinden gelen
// adayları yarıştırır, hepsi başarısız olursa tünele başvurur. Canlı
// bağlantıda deney yapılmaz; öğrenme ayrı yapılır.
package beyin

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"aralik/internal/hafiza"
	"aralik/internal/lab"
	"aralik/internal/puan"
	"aralik/internal/teshis"
	"aralik/internal/yollar"
	"aralik/internal/yontem"
)

// Karar bir bağlantı için seçilen yol ve sebebidir.
type Karar struct {
	Yontem yontem.Yontem
	Sebep  string // kullanıcıya gösterilecek düz Türkçe
	// Yeni, kazanan yolun hafızadakinden farklı olduğunu söyler: bilinmeyen
	// sitede doğrudan dışı bir yol, bilinen sitede kayıtlı yöntemden başkası
	// kazandı. Arka planda öğrenme gerektiğinin işaretidir.
	Yeni bool
}

// Beyin canlı bağlantıların yolunu seçer. Alanlar kurulduktan sonra
// değiştirilmemelidir; Bagla ve Adaylar eşzamanlı çağrılabilir.
type Beyin struct {
	T     *teshis.Teshisci // Cevir, Sifreli ve Sure buradan kullanılır
	D     *hafiza.Depo
	Ag    func() string    // şu anki ağın kimliği
	Tunel yollar.Cevirici  // nil = tünel yok
	Saat  func() time.Time // nil = time.Now
	Bekle time.Duration    // yarışta adaylardan önce beklenen süre; 0 = 700 ms
	// Sabir bilinmeyen sitede, TCP kurulduktan sonra doğrudan denemenin ilk
	// cevabının beklendiği süredir: yavaş ama engelsiz site kesilmesin. 0 = T.Sure.
	Sabir time.Duration
	// Kontrol internetin genel olarak çalışıp çalışmadığını söyler ("hat
	// değişti" ancak kontrol açıkken denir). nil = şifreli DNS ile
	// www.example.com ve www.google.com'u çözüp doğrudan el sıkışmak; biri açılırsa açık.
	Kontrol func(context.Context) bool

	// HTTPBekle doğruysa 443'ü olmayan ad "temiz" sayılmaz, trafiği karttan
	// geçmeye devam eder: IPTV sunucusu olabilir ve yayın cevabının yutulduğu
	// ancak orada görülür. nil = sayılır.
	HTTPBekle func() bool

	// Sinandi biten her teşhisi, öğrenilen kaydı (yoksa nil) ve hatasını bildirir;
	// sorun bildirirken gerekir. nil olabilir, çabuk dönmelidir.
	Sinandi func(son teshis.Sonuc, site *hafiza.Site, err error)

	mu       sync.Mutex
	iz       *Izleyici
	adresler map[string]adresKaydi // ağ+ad → şifreli DNS cevabı
	iyi      map[string]adresKaydi // ağ+ad → son çalışan adres (ipler[0])
	islenen  map[string]time.Time  // hat kaydı kısması: ağ+tür+ad+yöntem+sonuç → son kayıt
	arka     sync.WaitGroup        // arka plandaki temizlik, kayıt ve onarım işleri
	on       onarim                // b.mu ile korunur
	labSinir lab.Sinirlayici       // laboratuvar: saatte en çok 60 el sıkışma
	labKosu  atomic.Int32          // laboratuvarın kaç kez koştuğu (tanı ve testler için)

	temiz     sureli // ağ+ad → doğrudan açıldığı görülen adlar; diske yazılmaz
	baskaKapi sureli // ağ+ad → 443 dışındaki bir kapısı çalışan adlar
	sin       sinama
}

const (
	varsayilanBekle = 700 * time.Millisecond
	adayAraligi     = 150 * time.Millisecond // adaylar Bekle, Bekle+150, Bekle+300 ms'de başlar
	adaySayisi      = 3
	ucSite          = 3 // temel üçlü dışındaki yöntem bu kadar farklı sitede doğrulanınca aday olur
	onbellekSuresi  = 5 * time.Minute
	hedefDNSBekle   = 500 * time.Millisecond // gidilecek adres belliyken şifreli DNS'in öbür adresleri için
	onbellekEnCok   = 4096
	hatAraligi      = time.Minute // aynı site+yöntem+sonuç hat bilgisine en çok dakikada bir işlenir
)

func (b *Beyin) simdi() time.Time {
	if b.Saat != nil {
		return b.Saat()
	}
	return time.Now()
}

func (b *Beyin) ag() string {
	if b.Ag != nil {
		return b.Ag()
	}
	return ""
}

func (b *Beyin) bekle() time.Duration {
	if b.Bekle > 0 {
		return b.Bekle
	}
	return varsayilanBekle
}

// sure tek bir yarış denemesinin ilk cevabı bekleme süresidir.
func (b *Beyin) sure() time.Duration {
	if b.T != nil && b.T.Sure > 0 {
		return b.T.Sure
	}
	return teshis.VarsayilanSure
}

// Bitir arka plandaki temizlik ve hafıza kayıt işlerinin bitmesini bekler ve
// hafızadaki bekleyen değişiklikleri diske yazar. Kapanışta ve testlerde,
// Bagla çağrıları bittikten sonra çağrılır.
func (b *Beyin) Bitir() {
	b.arka.Wait()
	if b.D != nil {
		_ = b.D.Kaydet() // yazılamazsa bellekte kalır; Depo yeniden dener
	}
}

// Izle canlı yolun kayıtlı site sonuçlarını toplayan izleyiciyi verir.
func (b *Beyin) Izle() *Izleyici {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.iz == nil {
		b.iz = &Izleyici{}
	}
	return b.iz
}

func norm(ad string) string { return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ad), ".")) }

// Adaylar ağın hat bilgisine göre canlı yarışa girecek en iyi 3 yöntemi
// puan.Canli sırasıyla verir. tur boşsa bütün türlerin sayaçları birleşir
// (yöntem başına en yüksek puan). Temel()'in 2-4. yöntemleri (bol:2, bol:1,
// bol:3) hep havuzdadır; hat bilgisi yoksa boş sayacın puanını alırlar, yani
// hat boşsa sonuç tam olarak onlardır. Bunların dışındaki bir yöntem, bu ağda
// 3 farklı sitede 2/2 doğrulanmadan aday olmaz. Doğrudan (yarışta hep ayrıca
// vardır) ve tünel (son çaredir) aday olmaz; ip'nin önekinde kusurlu bilinen
// yöntemler ve kardeşi olmayan adda "kardes" elenir.
func (b *Beyin) Adaylar(ag, ad string, ip netip.Addr, tur string) []yontem.Yontem {
	an := b.simdi()
	type aday struct {
		y     yontem.Yontem
		k     string
		p     float64
		temel int
	}
	temelSira := map[string]int{}
	for i, y := range yontem.Temel() {
		temelSira[y.Kimlik()] = i
	}
	havuz := map[string]*aday{}
	ekle := func(y yontem.Yontem, s puan.Sayac) {
		k := y.Kimlik()
		p := puan.Canli(s, y, an)
		if a, ok := havuz[k]; ok {
			a.p = max(a.p, p)
			return
		}
		sira, ok := temelSira[k]
		if !ok {
			sira = len(temelSira)
		}
		havuz[k] = &aday{y: y, k: k, p: p, temel: sira}
	}
	var turler []string
	if tur != "" {
		turler = []string{tur}
	} else {
		for _, t := range teshis.Turler() {
			turler = append(turler, string(t))
		}
	}
	if b.D != nil {
		for _, t := range turler {
			for k, s := range b.D.Hat(ag, t) {
				if y, err := yontem.Coz(k); err == nil && s != nil {
					ekle(y, *s)
				}
			}
		}
	}
	for _, y := range yontem.Temel()[1:4] {
		if _, ok := havuz[y.Kimlik()]; !ok {
			ekle(y, puan.Sayac{})
		}
	}

	_, kardesVar := teshis.KardesAdi(ad)
	var liste []*aday
	for _, a := range havuz {
		switch {
		case a.k == "dogrudan", a.y.Tasima == "tunel":
			continue
		case a.y.Hedef == "kardes" && !kardesVar:
			continue
		case !temelUclu(a.k) && (b.D == nil || b.D.Dogrulanan(ag, a.k) < ucSite):
			continue
		case b.D != nil && b.D.Kusur(ag, ip, a.k):
			continue
		}
		liste = append(liste, a)
	}
	slices.SortFunc(liste, func(x, y *aday) int {
		switch {
		case x.p > y.p:
			return -1
		case x.p < y.p:
			return 1
		case x.temel != y.temel:
			return x.temel - y.temel
		}
		return strings.Compare(x.k, y.k)
	})
	out := make([]yontem.Yontem, 0, adaySayisi)
	for _, a := range liste {
		if len(out) == adaySayisi {
			break
		}
		out = append(out, a.y)
	}
	return out
}

// temelUclu yöntemin gerçek ölçümden gelen temel üçlüden (bol:2, bol:1, bol:3) olup olmadığını söyler.
func temelUclu(kimlik string) bool {
	for _, y := range yontem.Temel()[1:4] {
		if y.Kimlik() == kimlik {
			return true
		}
	}
	return false
}

// ---- adres önbelleği ----

type adresKaydi struct {
	ipler []netip.Addr
	bitis time.Time
}

// ipler adın adreslerini verir. Sistem DNS'ine hiç sorulmaz: adresler şifreli
// DNS'ten gelir ve ağ başına 5 dk bellekte tutulur. IP yazılmış ad olduğu gibi döner.
func (b *Beyin) ipler(ctx context.Context, ag, ad string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(ad); err == nil {
		return []netip.Addr{ip.Unmap()}, nil
	}
	an := b.simdi()
	anahtar := ag + "\x00" + ad
	b.mu.Lock()
	k, ok := b.adresler[anahtar]
	b.mu.Unlock()
	if ok && an.Before(k.bitis) {
		return k.ipler, nil
	}
	if b.T == nil || b.T.Sifreli == nil {
		return nil, errors.New("şifreli DNS tanımlı değil")
	}
	cctx, iptal := context.WithTimeout(ctx, b.sure())
	defer iptal()
	ipler, err := b.T.Sifreli.Coz(cctx, ad)
	if err != nil {
		return nil, fmt.Errorf("şifreli DNS cevap vermedi: %w", err)
	}
	if len(ipler) == 0 {
		return nil, fmt.Errorf("şifreli DNS %s için adres vermedi", ad)
	}
	ipler = slices.Clone(ipler)
	b.mu.Lock()
	if b.adresler == nil {
		b.adresler = map[string]adresKaydi{}
	}
	if len(b.adresler) >= onbellekEnCok {
		for k, v := range b.adresler {
			if !an.Before(v.bitis) {
				delete(b.adresler, k)
			}
		}
		if len(b.adresler) >= onbellekEnCok {
			clear(b.adresler)
		}
	}
	b.adresler[anahtar] = adresKaydi{ipler: ipler, bitis: an.Add(onbellekSuresi)}
	b.mu.Unlock()
	return ipler, nil
}

// Adresler adın şifreli DNS'ten gelen adreslerini verir (ağ başına 5 dk önbellekli).
func (b *Beyin) Adresler(ctx context.Context, ad string) ([]netip.Addr, error) {
	ipler, err := b.ipler(ctx, b.ag(), norm(ad))
	return slices.Clone(ipler), err
}

// hedefliIpler hedefi başa, adın öbür adreslerini arkasına koyar. Hedef tek
// başına da yeter: şifreli DNS cevap vermezse kısa süre beklenip geçilir.
func (b *Beyin) hedefliIpler(ctx context.Context, ag, ad string, hedef netip.Addr) []netip.Addr {
	cctx, iptal := context.WithTimeout(ctx, hedefDNSBekle)
	defer iptal()
	liste := []netip.Addr{hedef}
	ipler, _ := b.ipler(cctx, ag, ad)
	for _, ip := range ipler {
		if ip.Unmap() != hedef {
			liste = append(liste, ip)
		}
	}
	return liste
}

// hedefler yöntemin bağlanacağı adresleri deneme sırasıyla verir (en çok
// cokluIPEnCok): "dns" adın adresleri, "diger-ip" ilki sona alınmış hali,
// "kardes" kardeş adın adresleri. Bu ağda son 5 dk'da çalışan adres öne
// alınır; isteğin hedefi varsa "dns"te ilk sıra onundur. sahip adreslerin ait
// olduğu addır.
func (b *Beyin) hedefler(ctx context.Context, ist istek, y yontem.Yontem) (liste []netip.Addr, sahip string, err error) {
	liste, sahip = ist.ipler, ist.ad
	sabit := ist.hedefli
	switch y.Hedef {
	case "diger-ip":
		sabit = false // ilk adresi kapalı olan sitenin yöntemidir: hedef de sona kalır
		if len(ist.ipler) > 1 {
			liste = append(slices.Clone(ist.ipler[1:]), ist.ipler[0])
		}
	case "kardes":
		sabit = false
		kardes, ok := teshis.KardesAdi(ist.ad)
		if !ok {
			return nil, "", fmt.Errorf("%s için kardeş adres yok", ist.ad)
		}
		if liste, err = b.ipler(ctx, ist.ag, kardes); err != nil {
			return nil, "", err
		}
		sahip = kardes
	}
	liste = slices.Clone(liste)
	b.mu.Lock()
	k, ok := b.iyi[ist.ag+"\x00"+sahip]
	b.mu.Unlock()
	if ok && !sabit && b.simdi().Before(k.bitis) {
		if i := slices.Index(liste, k.ipler[0]); i > 0 {
			ip := liste[i]
			copy(liste[1:i+1], liste[:i])
			liste[0] = ip
		}
	}
	if len(liste) > cokluIPEnCok {
		liste = liste[:cokluIPEnCok]
	}
	return liste, sahip, nil
}

// iyiAdres adın bu ağda çalışan adresini 5 dk öne alınmak üzere hatırlar.
func (b *Beyin) iyiAdres(ag, sahip string, ip netip.Addr) {
	an := b.simdi()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.iyi == nil {
		b.iyi = map[string]adresKaydi{}
	}
	if len(b.iyi) >= onbellekEnCok {
		for k, v := range b.iyi {
			if !an.Before(v.bitis) {
				delete(b.iyi, k)
			}
		}
		if len(b.iyi) >= onbellekEnCok {
			clear(b.iyi)
		}
	}
	b.iyi[ag+"\x00"+sahip] = adresKaydi{ipler: []netip.Addr{ip}, bitis: an.Add(onbellekSuresi)}
}

// hedef yöntemin bağlanacağı adresi seçer: "dns" ilk IP, "diger-ip" ikinci
// IP (yoksa ilk), "kardes" kardeş adın ilk IP'si.
func (b *Beyin) hedef(ctx context.Context, ag, ad string, ipler []netip.Addr, y yontem.Yontem) (netip.Addr, error) {
	switch y.Hedef {
	case "diger-ip":
		if len(ipler) > 1 {
			return ipler[1], nil
		}
	case "kardes":
		kardes, ok := teshis.KardesAdi(ad)
		if !ok {
			return netip.Addr{}, fmt.Errorf("%s için kardeş adres yok", ad)
		}
		k, err := b.ipler(ctx, ag, kardes)
		if err != nil {
			return netip.Addr{}, err
		}
		return k[0], nil
	}
	return ipler[0], nil
}

// ---- hat kaydı ----

type hatKaydi struct {
	kimlik string
	ok     bool
	sure   time.Duration
}

// hatIsle bilinen sitenin yarış sonuçlarını arka planda hat bilgisine işler.
// Aynı site, yöntem ve sonuç dakikada en çok bir kez işlenir: bir sayfanın
// açtığı onlarca bağlantı istatistiği şişirmesin, diske her bağlantıda yazılmasın.
func (b *Beyin) hatIsle(ag, tur, ad string, kayitlar []hatKaydi) {
	if b.D == nil || tur == "" || len(kayitlar) == 0 {
		return
	}
	an := b.simdi()
	var yaz []hatKaydi
	b.mu.Lock()
	if b.islenen == nil {
		b.islenen = map[string]time.Time{}
	}
	for _, k := range kayitlar {
		anahtar := strings.Join([]string{ag, tur, ad, k.kimlik, strconv.FormatBool(k.ok)}, "\x00")
		if son, ok := b.islenen[anahtar]; ok && !an.Before(son) && an.Sub(son) < hatAraligi {
			continue
		}
		b.islenen[anahtar] = an
		yaz = append(yaz, k)
	}
	if len(b.islenen) > onbellekEnCok {
		for k, v := range b.islenen {
			if an.Sub(v) >= hatAraligi {
				delete(b.islenen, k)
			}
		}
	}
	b.mu.Unlock()
	if len(yaz) == 0 {
		return
	}
	b.arka.Add(1)
	go func() {
		defer b.arka.Done()
		for _, k := range yaz {
			// Yazılamazsa canlı yol etkilenmez; bir sonraki kayıt yeniden dener.
			_ = b.D.HatEkle(ag, tur, k.kimlik, k.ok, k.sure, an)
		}
	}()
}
