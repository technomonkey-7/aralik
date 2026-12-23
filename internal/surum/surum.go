// Package surum programın hangi commit'ten derlendiğini söyler.
package surum

import "runtime/debug"

const temel = "0.4.2"

// Al kısa sürüm metnini verir (ör. "0.4.1-ae29816").
func Al() string {
	b, ok := debug.ReadBuildInfo()
	if !ok {
		return temel
	}
	s := temel
	for _, a := range b.Settings {
		switch {
		case a.Key == "vcs.revision" && len(a.Value) >= 7:
			s = temel + "-" + a.Value[:7]
		case a.Key == "vcs.modified" && a.Value == "true":
			s += "+"
		}
	}
	return s
}
