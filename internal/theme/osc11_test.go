package theme

import "testing"

func TestKindFromOSC11(t *testing.T) {
	for reply, want := range map[string]Kind{
		"\x1b]11;rgb:0000/0000/0000\x1b\\": Dark,
		"\x1b]11;rgb:ffff/ffff/ffff\x07":   Light,
		"rgb:fd/f6/e3":                     Light,
		"rgb:1e1e/1e1e/2e2e":               Dark,
	} {
		if got, ok := KindFromOSC11(reply); !ok || got != want {
			t.Errorf("%q = %v %v, want %v", reply, got, ok, want)
		}
	}
	for _, bad := range []string{"", "\x1b[?62;c", "rgb:zz/00/00", "rgb:00/00"} {
		if _, ok := KindFromOSC11(bad); ok {
			t.Errorf("%q should not parse", bad)
		}
	}
}
