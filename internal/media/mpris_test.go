//go:build unix && !darwin

package media

import (
	"os"
	"testing"
)

func TestBusAddressCheck(t *testing.T) {
	for addr, want := range map[string]bool{
		"":                                    false,
		"unix:path=/nonexistent/quranify/bus": false,
		"unix:abstract=/tmp/dbus-x,guid=1":    true,
		"tcp:host=localhost,port=1":           true,
		"unix:path=" + os.TempDir():           true,
		"unix:path=/nonexistent;unix:path=" + os.TempDir(): true,
	} {
		if got := busAddressUsable(addr); got != want {
			t.Errorf("%q = %v, want %v", addr, got, want)
		}
	}
}
