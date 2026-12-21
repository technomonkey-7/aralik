package cozucu

import "syscall"

// soRandomizePort, SO_RANDOMIZE_PORT (ws2def.h); x/sys'te yok.
const soRandomizePort = 0x3005

// kapiyiKaristir Windows'a kaynak kapısını rastgele seçtirir.
func kapiyiKaristir(fd uintptr) {
	_ = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, soRandomizePort, 1)
}
