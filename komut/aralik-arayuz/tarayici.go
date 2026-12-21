//go:build !hataayikla

package main

// tarayiciArgs panelin tarayıcısını (WebView2) internetten keser: kendi haline
// bırakılınca Microsoft'tan bileşen ve ayar indiriyor. Panelin kendi sayfası
// programın içinden gelir, ağa ihtiyacı yoktur. Son satır, ilk ikisini ileride
// tanımayan bir sürümde de dışarı çıkışı kapalı tutar.
func tarayiciArgs() []string {
	return []string{
		"--disable-component-update",
		"--disable-background-networking",
		"--no-proxy-server", // vekil ayarı da aranmaz (wpad)
		`--host-resolver-rules="MAP * ~NOTFOUND"`,
	}
}
