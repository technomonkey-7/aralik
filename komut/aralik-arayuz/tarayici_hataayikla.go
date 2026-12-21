//go:build hataayikla

package main

// tarayiciArgs yalnız "hataayikla" etiketli deneme derlemesinde uzaktan hata
// ayıklamayı açar (127.0.0.1:9223).
func tarayiciArgs() []string { return []string{"--remote-debugging-port=9223"} }
