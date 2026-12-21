//go:build !windows

package hafiza

// kilitle yalnız Windows'ta süreçler arası kilit alır; program yalnız orada
// dağıtılır, çekirdek paketler başka sistemlerde de derlenebilsin diye var.
func kilitle(string) (birak func(), err error) { return func() {}, nil }
