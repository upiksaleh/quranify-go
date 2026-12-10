// Package buildinfo exposes version information injected at build time.
package buildinfo

import "runtime/debug"

// Version, Commit and Date are overridden at build time, for example with
// -ldflags "-X github.com/upiksaleh/quranify-go/internal/buildinfo.Version=v1.2.3".
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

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

// Full returns the version followed by the commit and build date when they
// were injected, for example "v0.1.0 (abc1234, 2026-12-10T06:00:00Z)".
func Full() string {
	v := String()
	switch {
	case Commit != "" && Date != "":
		return v + " (" + Commit + ", " + Date + ")"
	case Commit != "":
		return v + " (" + Commit + ")"
	}
	return v
}

// UserAgent is sent with every HTTP request.
func UserAgent() string {
	return "quranify/" + String() + " (Quran CLI; +https://github.com/upiksaleh/quranify-go)"
}
