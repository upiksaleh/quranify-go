package rtl

import (
	"strings"
	"testing"

	"github.com/upiksaleh/quranify-go/internal/config"
)

func TestReshape(t *testing.T) {
	// "بسم" -> initial beh, medial seen, final meem
	if got := Reshape("بسم"); got != "\uFE91\uFEB4\uFEE2" {
		t.Fatalf("Reshape(بسم) = %U", []rune(got))
	}
	// Harakat do not break joining: "بِسْمِ"
	got := []rune(Reshape("بِسْمِ"))
	if got[0] != 0xFE91 || got[2] != 0xFEB4 || got[4] != 0xFEE2 {
		t.Fatalf("with harakat: %U", got)
	}
	// lam-alef ligature, isolated and final
	if Reshape("لا") != "\uFEFB" || Reshape("كلا") != "\uFEDB\uFEFC" {
		t.Fatalf("lam-alef: %U / %U", []rune(Reshape("لا")), []rune(Reshape("كلا")))
	}
	// alef does not join to the next letter
	if got := []rune(Reshape("اب")); got[0] != 0xFE8D || got[1] != 0xFE8F {
		t.Fatalf("alef: %U", got)
	}
}

func TestVisualOrder(t *testing.T) {
	if got := VisualOrder("ابج"); got != "جبا" {
		t.Fatalf("got %q", got)
	}
	if got := VisualOrder("اب (١٢)"); got != "(١٢) با" {
		t.Fatalf("marker: %q", got)
	}
	if got := VisualOrder("ab cd"); got != "ab cd" {
		t.Fatalf("latin: %q", got)
	}
}

func TestMarkersAndHarakat(t *testing.T) {
	if AyahMarker(12, Paren) != "(١٢)" || AyahMarker(7, Ornament) != "\uFD3F٧\uFD3E" {
		t.Fatal("AyahMarker")
	}
	if StripHarakat("بِسْمِ  ٱللَّهِ") != "بسم ٱلله" {
		t.Fatalf("%q", StripHarakat("بِسْمِ  ٱللَّهِ"))
	}
	if NormalizeUthmani("ٱلْحَمْدُ ۖ لِلَّهِ", Simple) != "الْحَمْدُ لِلَّهِ" {
		t.Fatalf("%q", NormalizeUthmani("ٱلْحَمْدُ ۖ لِلَّهِ", Simple))
	}
}

func TestWrapAndFormat(t *testing.T) {
	text := strings.Repeat("الحمد لله رب العالمين ", 6)
	o := Defaults
	lines := FormatAyah(text, 2, 30, true, o)
	if len(lines) < 4 {
		t.Fatalf("expected wrapping, got %d lines", len(lines))
	}
	for _, l := range lines {
		if Width(l) != 30 {
			t.Fatalf("line width %d: %q", Width(l), l)
		}
	}
	if !strings.HasPrefix(strings.TrimLeft(lines[len(lines)-1], " "), "(٢)") {
		t.Fatalf("marker should be visually first on the last line: %q", lines[len(lines)-1])
	}
	for _, l := range Wrap("مممممممممممممممممممممممممممممممممممممممم", 10, true) {
		if lineWidth(l, true) > 10 {
			t.Fatal("long word not broken")
		}
	}
}

func TestResolve(t *testing.T) {
	env := map[string]string{"QURANIFY_RTL": "auto", "TERM_PROGRAM": "ghostty", "QURANIFY_HARAKAT": "0"}
	o := Resolve(Overrides{}, func(k string) string { return env[k] }, config.Default())
	if o.Mode != Auto || !o.Shaping || o.Harakat || o.Script != Simple {
		t.Fatalf("%+v", o)
	}
	env["KONSOLE_VERSION"] = "230800"
	delete(env, "TERM_PROGRAM")
	if o := Resolve(Overrides{}, func(k string) string { return env[k] }, config.Default()); o.Shaping {
		t.Fatal("Konsole has native bidi")
	}
	off := false
	sc := Uthmani
	if o := Resolve(Overrides{Shaping: &off, Script: &sc}, func(string) string { return "" }, config.Default()); o.Shaping || o.Script != Uthmani {
		t.Fatalf("overrides: %+v", o)
	}
}
