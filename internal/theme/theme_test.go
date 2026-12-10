package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/upiksaleh/quranify-go/internal/config"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestDetect(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want Profile
	}{
		{map[string]string{"NO_COLOR": "1", "COLORTERM": "truecolor"}, Mono},
		{map[string]string{"TERM_PROGRAM": "ghostty"}, TrueColor},
		{map[string]string{"TERM_PROGRAM": "iTerm.app"}, TrueColor},
		{map[string]string{"COLORTERM": "24bit"}, TrueColor},
		{map[string]string{"TERM": "xterm-256color"}, ANSI256},
		{map[string]string{"TERM": "xterm"}, ANSI16},
		{map[string]string{"TERM": "xterm-256color", "QURANIFY_COLORS": "16"}, ANSI16},
		{map[string]string{"TERM": "xterm-256color", "QURANIFY_COLORS": "mono"}, Mono},
		{map[string]string{}, ANSI16},
	}
	for _, c := range cases {
		if got := Detect(envOf(c.env)); got != c.want {
			t.Errorf("%v: got %v want %v", c.env, got, c.want)
		}
	}
}

func TestIconsWidth(t *testing.T) {
	for _, asciiMode := range []bool{false, true} {
		SetASCII(asciiMode)
		for _, i := range []Icon{IconPlay, IconStop, IconShuffle, IconRepeat, IconNote, IconStar, IconDot, IconLock, IconOffline, IconQueue, IconVolOn, IconVolOff, IconBack, IconMore, IconClose, IconMoon} {
			if w := runewidth.StringWidth(Glyph(i)); w != 1 {
				t.Errorf("icon %d ascii=%v width %d", i, asciiMode, w)
			}
		}
	}
	SetASCII(false)
}

func TestBuiltins(t *testing.T) {
	var ids []string
	for _, th := range Builtins() {
		ids = append(ids, th.ID)
		for _, tok := range Tokens {
			if k, ok := TokFromKey(tok.Key()); !ok || k != tok {
				t.Fatalf("token key %s", tok.Key())
			}
		}
		if th.DescEN == "" || th.DescID == "" {
			t.Fatalf("%s lacks descriptions", th.ID)
		}
	}
	if strings.Join(ids, ",") != "malam-madinah,fajar,arang,mushaf,kontras,laut-malam" {
		t.Fatal(ids)
	}
	th := Default()
	if th.Get(BarBg).RGB != 0x1a2420 || th.Get(Acc).Idx != 42 || th.Get(Acc).ANSI != "green" {
		t.Fatal("default tokens")
	}
	if th.Get(BarBg).Color(ANSI16) != nil || th.Get(Acc).Color(Mono) != nil {
		t.Fatal("profile fallbacks")
	}
	if th.Get(Acc).Color(ANSI256) != lipgloss.Color("42") || th.Get(Acc).Color(ANSI16) != lipgloss.ANSIColor(2) {
		t.Fatal("profile colors")
	}
	if th.Get(ProgressFill) != th.Get(Acc) || th.Get(Dim).RGB != 0x7f8f87 {
		t.Fatal("derived tokens")
	}
	for _, b := range Builtins() {
		if c := Contrast(b.Get(Text).RGB, b.Get(Bg0).RGB); c < 4.5 {
			t.Errorf("%s text contrast %.1f", b.ID, c)
		}
	}
}

func TestParsing(t *testing.T) {
	if v, _ := ParseHex("#abc"); v != 0xaabbcc {
		t.Fatal("short hex")
	}
	if v, _ := ParseHex("#1A2b3C"); v != 0x1a2b3c {
		t.Fatal("hex")
	}
	for _, bad := range []string{"#12345", "#gggggg", "1a2b3c"} {
		if _, ok := ParseHex(bad); ok {
			t.Fatal(bad)
		}
	}
	for in, want := range map[string]string{"light-green": "light-green", "bright_red": "light-red", "dark-gray": "dark-gray", "reset": "reset", "none": ""} {
		if got, err := ParseANSI16(in); err != nil || got != want {
			t.Fatalf("%s: %q %v", in, got, err)
		}
	}
	if _, err := ParseANSI16("ungu"); err == nil {
		t.Fatal("ungu")
	}
	if Nearest256(0) != 16 || Nearest256(0xffffff) != 231 || Contrast(0xffffff, 0) < 20.9 {
		t.Fatal("nearest/contrast")
	}
}

func TestParseString(t *testing.T) {
	cat := BuiltinCatalog()
	th, w := ParseString("mine", `
[meta]
name = "Mine"
extends = "arang"
[colors]
accent = "#ff8800"
"sel.bg" = { hex = "#203040", ansi256 = 24, ansi16 = "blue" }
gold = "accent"
[colors.bar]
bg = "#101010"
`, cat)
	if len(w) != 0 {
		t.Fatal(w)
	}
	sel := th.Get(Sel)
	if th.Name != "Mine" || th.Extends != "arang" || th.Get(Acc).RGB != 0xff8800 || sel != (Swatch{0x203040, 24, "blue"}) {
		t.Fatalf("%+v", th)
	}
	arang, _ := Builtin("arang")
	if th.Get(Gold).RGB != 0xff8800 || th.Get(BarBg).RGB != 0x101010 || th.Get(ProgressFill).RGB != 0xff8800 || th.Get(Info) != arang.Get(Info) {
		t.Fatal("alias, nesting or inheritance")
	}
	th, w = ParseString("x", "[colors]\naccent = \"#zz\"\nodd_color = \"#fff\"\n", cat)
	if th.Get(Acc) != Default().Get(Acc) || !anyContains(w, "accent") || !anyContains(w, "odd_color") {
		t.Fatal(w)
	}
	th, w = ParseString("broken", "[colors\naccent=", cat)
	if th.Get(Acc) != Default().Get(Acc) || !anyContains(w, "TOML") {
		t.Fatal(w)
	}
	th, w = ParseString("y", "[meta]\nextends = \"missing\"\n[colors]\ntext = \"#202020\"\n", cat)
	if th.Get(Bg0) != Default().Get(Bg0) || !anyContains(w, "missing") || !anyContains(w, "contrast") {
		t.Fatal(w)
	}
}

func anyContains(list []string, s string) bool {
	for _, x := range list {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

func TestCatalog(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"a.toml":      "[meta]\nextends=\"fajar\"\n[colors]\naccent=\"#111111\"\n",
		"b.toml":      "[meta]\nextends=\"a\"\n[colors]\ngold=\"#222222\"\n",
		"c.toml":      "[meta]\nextends=\"d\"\n",
		"d.toml":      "[meta]\nextends=\"c\"\n",
		"fajar.toml":  "[colors]\naccent=\"#333333\"\n",
		"broken.toml": "[[[",
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := LoadCatalog(dir)
	b, ok := c.Find("b")
	fajar, _ := Builtin("fajar")
	if !ok || b.Get(Acc).RGB != 0x111111 || b.Get(Gold).RGB != 0x222222 || b.Get(Bg0) != fajar.Get(Bg0) || b.Kind != Light {
		t.Fatal("chain")
	}
	if !anyContains(c.Warnings, "cycle") {
		t.Fatal(c.Warnings)
	}
	if f, _ := c.Find("fajar"); f.Get(Acc) != fajar.Get(Acc) {
		t.Fatal("built-in replaced without override")
	}
	if f, ok := c.Find("fajar-custom"); !ok || f.Get(Acc).RGB != 0x333333 {
		t.Fatal("shadowing custom theme")
	}
	br, ok := c.Find("broken")
	if !ok || len(c.WarningsFor(br)) == 0 {
		t.Fatal("broken file")
	}
	if c.Themes[0].ID != "malam-madinah" || c.Step("laut-malam", 1).ID != c.Themes[6].ID || c.Step("malam-madinah", -1).ID != c.Themes[len(c.Themes)-1].ID {
		t.Fatal("order")
	}
	if n := LoadCatalog(filepath.Join(dir, "none")); len(n.Themes) != 6 || len(n.Warnings) != 0 {
		t.Fatal("missing dir")
	}
	if err := os.WriteFile(filepath.Join(dir, "arang.toml"), []byte("[meta]\noverride = true\n[colors]\naccent=\"#444444\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if a, _ := LoadCatalog(dir).Find("arang"); a.Get(Acc).RGB != 0x444444 || !a.IsCustom() {
		t.Fatal("override")
	}
}

func TestResolve(t *testing.T) {
	c := BuiltinCatalog()
	s := config.Default()
	s.Theme = "arang"
	if r := Resolve("mushaf", "fajar", s, nil, c); r.Theme.ID != "mushaf" || r.Source != FromFlag {
		t.Fatal("flag")
	}
	if r := Resolve("", "Fajar", s, nil, c); r.Theme.ID != "fajar" || r.Source != FromEnv {
		t.Fatal("env")
	}
	if r := Resolve("", "", s, nil, c); r.Theme.ID != "arang" || r.Source != FromSettings {
		t.Fatal("settings")
	}
	if r := Resolve("missing", "", s, nil, c); r.Theme.ID != DefaultID || !anyContains(r.Warnings, "missing") {
		t.Fatal("not found")
	}
	if r := Resolve("/no/such/theme.toml", "", s, nil, c); r.Theme.ID != DefaultID || len(r.Warnings) == 0 {
		t.Fatal("missing path")
	}
	s = config.Default()
	light, dark := Light, Dark
	if r := Resolve("", "", s, &light, c); r.Theme.ID != DefaultID {
		t.Fatal("auto is off by default")
	}
	s.ThemeAuto = true
	if r := Resolve("", "", s, &light, c); r.Theme.ID != "fajar" || r.Source != FromAuto {
		t.Fatal("auto light")
	}
	if r := Resolve("", "", s, &dark, c); r.Theme.ID != DefaultID {
		t.Fatal("auto dark")
	}
	s.Theme = "mushaf"
	if r := Resolve("", "", s, nil, c); r.Theme.ID != "mushaf" {
		t.Fatal("undetected")
	}
	if r := Resolve("arang", "", s, &light, c); r.Theme.ID != "arang" {
		t.Fatal("flag beats auto")
	}
	f := filepath.Join(t.TempDir(), "mine.toml")
	if err := os.WriteFile(f, []byte("[meta]\nname=\"Mine\"\nextends=\"mushaf\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := Resolve(f, "", config.Default(), nil, c); r.Theme.Name != "Mine" || r.Source != FromFlag || r.Theme.Kind != Light {
		t.Fatal("path")
	}
	for in, want := range map[string]Kind{"15;0": Dark, "0;15": Light, "0;default;7": Light} {
		if k, ok := KindFromCOLORFGBG(in); !ok || k != want {
			t.Fatal(in)
		}
	}
	if _, ok := KindFromCOLORFGBG("x"); ok {
		t.Fatal("x")
	}
}
