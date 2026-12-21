package yollar

// Birlestir birden çok kayda bölünmüş el sıkışma iletisini, SNI'ın okuyabilmesi
// için tek kayıt yapar. Tek kayıtlı girdi aynen döner.
func Birlestir(akis []byte) []byte {
	if len(akis) < kayitBaslik || kayitBaslik+(int(akis[3])<<8|int(akis[4])) >= len(akis) {
		return akis
	}
	out := append([]byte(nil), akis[:kayitBaslik]...)
	for p := 0; p+kayitBaslik <= len(akis) && akis[p] == 0x16; {
		son := min(p+kayitBaslik+(int(akis[p+3])<<8|int(akis[p+4])), len(akis))
		out = append(out, akis[p+kayitBaslik:son]...)
		p = son
	}
	n := min(len(out)-kayitBaslik, 0xffff)
	out[3], out[4] = byte(n>>8), byte(n)
	return out
}

// SNI bir TLS kaydından (5 baytlık başlık dahil) ClientHello'yu ayrıştırır ve
// server_name uzantısındaki ilk host_name'i döner. bas ve son, adın kayit
// içindeki [bas,son) konumudur. Kayıt eksik ya da bozuksa ok=false olur;
// hiçbir girdide panik çıkmaz.
func SNI(kayit []byte) (ad string, bas, son int, ok bool) {
	if len(kayit) < 5 || kayit[0] != 0x16 {
		return "", 0, 0, false
	}
	uz := int(kayit[3])<<8 | int(kayit[4])
	bitis := 5 + uz
	if bitis > len(kayit) {
		bitis = len(kayit) // kayıt eksik olabilir; eldeki kadarına bak
	}
	g := kayit[:bitis]
	p := 5 // g içindeki imleç

	kalan := func() int { return len(g) - p }
	oku := func(n int) (int, bool) {
		if n > kalan() {
			return 0, false
		}
		v := 0
		for i := 0; i < n; i++ {
			v = v<<8 | int(g[p+i])
		}
		p += n
		return v, true
	}
	atla := func(n int) bool {
		if n < 0 || n > kalan() {
			return false
		}
		p += n
		return true
	}

	// el sıkışma başlığı: tür(1)=ClientHello, uzunluk(3)
	if t, k := oku(1); !k || t != 1 {
		return "", 0, 0, false
	}
	if !atla(3) {
		return "", 0, 0, false
	}
	if !atla(2 + 32) { // sürüm + rastgele
		return "", 0, 0, false
	}
	for _, b := range []int{1, 2, 1} { // oturum kimliği, şifre takımları, sıkıştırma
		n, k := oku(b)
		if !k || !atla(n) {
			return "", 0, 0, false
		}
	}
	n, k := oku(2) // uzantılar toplam uzunluğu
	if !k {
		return "", 0, 0, false
	}
	if n < kalan() {
		g = g[:p+n]
	}
	for kalan() >= 4 {
		tur, _ := oku(2)
		ul, _ := oku(2)
		if ul > kalan() {
			return "", 0, 0, false
		}
		if tur != 0 {
			p += ul
			continue
		}
		uzSon := p + ul
		if _, k := oku(2); !k { // server_name_list uzunluğu
			return "", 0, 0, false
		}
		for p+3 <= uzSon {
			nt, _ := oku(1)
			nl, _ := oku(2)
			if p+nl > uzSon {
				return "", 0, 0, false
			}
			if nt == 0 {
				if nl == 0 {
					return "", 0, 0, false
				}
				return string(g[p : p+nl]), p, p + nl, true
			}
			p += nl
		}
		return "", 0, 0, false
	}
	return "", 0, 0, false
}
