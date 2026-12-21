// aralik-motor: sanal kartı açan Windows servisi. Kurma ve kaldırma
// kurulum/aralik.iss'tedir.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"aralik/internal/kart"
	"aralik/internal/servis"
	"aralik/internal/surum"
)

func main() {
	if err := calistir(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "HATA:", err)
		os.Exit(1)
	}
}

func calistir(arg []string) error {
	if len(arg) == 0 || arg[0] != "servis" {
		return errors.New("bu program Windows servisi olarak çalışır; yönetmek için aralik.exe kullan")
	}
	f := flag.NewFlagSet("servis", flag.ContinueOnError)
	sahip := f.String("sahip", "", "motoru yönetecek kullanıcının SID'i")
	if err := f.Parse(arg[1:]); err != nil {
		return err
	}
	return servis.Calistir(*sahip, surum.Al(), kart.Ac)
}
