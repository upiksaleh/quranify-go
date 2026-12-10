// Package buildinfo exposes version information injected at build time.
package buildinfo

import "runtime/debug"

// Version is overridden with -ldflags "-X github.com/upiksaleh/quranify-go/internal/buildinfo.Version=v1.2.3".
var Version = "dev"

// String returns the version, falling back to the module version recorded by
// "go install" when no version was injected.
func String() string {
	if Version != "dev" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return Version
}

// UserAgent is sent with every HTTP request.
func UserAgent() string {
	return "quranify/" + String() + " (Quran CLI; +https://github.com/upiksaleh/quranify-go)"
}
