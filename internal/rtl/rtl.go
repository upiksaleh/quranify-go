package rtl

import (
	"strconv"
	"strings"

	"github.com/mattn/go-runewidth"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
)

// Script is the Arabic text variant.
type Script string

// Scripts.
const (
	Simple      Script = "simple"
	SimpleClean Script = "simple-clean"
	Uthmani     Script = "uthmani"
)

// Scripts lists the variants in cycle order.
var Scripts = []Script{Simple, SimpleClean, Uthmani}

// ParseScript accepts the script names.
func ParseScript(s string) (Script, bool) {
	switch strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "_", "-"))) {
	case "simple":
		return Simple, true
	case "simple-clean", "clean":
		return SimpleClean, true
	case "uthmani", "uthmanic":
		return Uthmani, true
	}
	return Simple, false
}

// Next cycles through the scripts.
func (s Script) Next() Script {
	for i, x := range Scripts {
		if x == s {
			return Scripts[(i+1)%len(Scripts)]
		}
	}
	return Simple
}

// Marker is the ayah number style.
type Marker string

// Marker styles.
const (
	Paren    Marker = "paren"
	Ornament Marker = "ornament"
)

// ParseMarker accepts "paren" or "ornament".
func ParseMarker(s string) (Marker, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ornament", "ornate":
		return Ornament, true
	case "paren", "parens", "":
		return Paren, true
	}
	return Paren, false
}

// Mode decides who handles right-to-left layout.
type Mode string

// Modes.
const (
	Shape Mode = "shape" // saleh shapes and reorders
	Auto  Mode = "auto"  // depends on the terminal
	Off   Mode = "off"   // the terminal does it
)

// Modes lists modes in cycle order.
var Modes = []Mode{Shape, Auto, Off}

// ParseMode accepts mode names and boolean words.
func ParseMode(s string) (Mode, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "shape", "on", "1", "true", "yes":
		return Shape, true
	case "auto":
		return Auto, true
	case "off", "0", "false", "no", "tidak", "native":
		return Off, true
	}
	return Shape, false
}

// Next cycles through the modes.
func (m Mode) Next() Mode {
	for i, x := range Modes {
		if x == m {
			return Modes[(i+1)%len(Modes)]
		}
	}
	return Shape
}

// TerminalBidi guesses whether the terminal reorders bidirectional text
// itself and names the reason.
func TerminalBidi(env func(string) string) (bool, string) {
	if v := strings.TrimSpace(env("SALEH_TERM_BIDI") + env("QURANIFY_TERM_BIDI")); v != "" {
		if config.Truthy(v) {
			return true, "SALEH_TERM_BIDI=1"
		}
		return false, "SALEH_TERM_BIDI=0"
	}
	if env("MLTERM") != "" {
		return true, "mlterm"
	}
	if env("KONSOLE_VERSION") != "" {
		return true, "Konsole"
	}
	prog, term := strings.ToLower(env("TERM_PROGRAM")), strings.ToLower(env("TERM"))
	switch {
	case strings.Contains(prog, "ghostty") || strings.Contains(term, "ghostty"):
		return false, "Ghostty"
	case strings.Contains(prog, "iterm"):
		return false, "iTerm2"
	case strings.Contains(prog, "wezterm"):
		return false, "WezTerm"
	case strings.Contains(term, "kitty"):
		return false, "kitty"
	}
	return false, i18n.T("rtl.genericTerminal")
}

// Options control Arabic rendering.
type Options struct {
	Shaping bool
	Mode    Mode
	Script  Script
	Harakat bool
	Marker  Marker
}

// Defaults are the default options.
var Defaults = Options{Shaping: true, Mode: Shape, Script: Simple, Harakat: true, Marker: Paren}

// Overrides come from command-line flags; nil fields are unset.
type Overrides struct {
	Shaping *bool
	Script  *Script
	Harakat *bool
	Marker  *Marker
}

// Resolve combines flags, environment (SALEH_RTL, SALEH_ARABIC_SCRIPT,
// SALEH_HARAKAT, SALEH_AYAH_MARKER) and settings, in that order.
func Resolve(o Overrides, env func(string) string, s config.Settings) Options {
	get := func(name string) string {
		if v := env("SALEH_" + name); v != "" {
			return v
		}
		return env("QURANIFY_" + name)
	}
	var opt Options
	switch {
	case o.Shaping != nil && *o.Shaping:
		opt.Mode = Shape
	case o.Shaping != nil:
		opt.Mode = Off
	case strings.TrimSpace(get("RTL")) != "":
		opt.Mode, _ = ParseMode(get("RTL"))
	default:
		if m, ok := ParseMode(s.RTLMode); ok && s.RTLMode != "" {
			opt.Mode = m
		} else if s.RTLShaping {
			opt.Mode = Shape
		} else {
			opt.Mode = Off
		}
	}
	switch opt.Mode {
	case Shape:
		opt.Shaping = true
	case Auto:
		native, _ := TerminalBidi(env)
		opt.Shaping = !native
	}
	switch {
	case o.Script != nil:
		opt.Script = *o.Script
	case strings.TrimSpace(get("ARABIC_SCRIPT")) != "":
		opt.Script, _ = ParseScript(get("ARABIC_SCRIPT"))
	default:
		opt.Script, _ = ParseScript(s.ArabicScript)
	}
	switch {
	case o.Harakat != nil:
		opt.Harakat = *o.Harakat
	case get("HARAKAT") != "":
		opt.Harakat = config.Truthy(get("HARAKAT"))
	default:
		opt.Harakat = s.ShowHarakat
	}
	switch {
	case o.Marker != nil:
		opt.Marker = *o.Marker
	case strings.TrimSpace(get("AYAH_MARKER")) != "":
		opt.Marker, _ = ParseMarker(get("AYAH_MARKER"))
	default:
		opt.Marker, _ = ParseMarker(s.AyahMarker)
	}
	return opt
}

// ArabicIndic converts n to Arabic-Indic digits.
func ArabicIndic(n int) string {
	var b strings.Builder
	for _, c := range strconv.Itoa(n) {
		b.WriteRune(0x0660 + (c - '0'))
	}
	return b.String()
}

// AyahMarker is the verse end marker: (١) or ﴿١﴾.
func AyahMarker(n int, m Marker) string {
	if m == Ornament {
		return "\uFD3F" + ArabicIndic(n) + "\uFD3E"
	}
	return "(" + ArabicIndic(n) + ")"
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// StripHarakat removes vowel marks, annotation signs and tatweel.
func StripHarakat(s string) string {
	return collapse(strings.Map(func(r rune) rune {
		if IsMark(r) || r == tatweel {
			return -1
		}
		return r
	}, s))
}

// NormalizeUthmani approximates the simple script from Uthmani text: alef
// wasla becomes alef and Quranic annotation signs and tatweel are dropped.
func NormalizeUthmani(s string, script Script) string {
	out := collapse(strings.Map(func(r rune) rune {
		switch {
		case r == 0x0671:
			return 0x0627
		case r == tatweel, IsMushafMark(r):
			return -1
		}
		return r
	}, s))
	if script == SimpleClean {
		return StripHarakat(out)
	}
	return out
}

// Prepare applies the harakat setting to text that is already in the wanted
// script.
func Prepare(s string, script Script, harakat bool) string {
	s = strings.TrimSpace(s)
	if script == SimpleClean || !harakat {
		return StripHarakat(s)
	}
	return s
}

// Width is the number of terminal cells s occupies.
func Width(s string) int { return runewidth.StringWidth(s) }

// ShapeLine reshapes and reorders one line when enabled.
func ShapeLine(s string, enabled bool) string {
	if s == "" || !enabled {
		return s
	}
	return VisualOrder(Reshape(s))
}

func lineWidth(s string, enabled bool) int {
	if enabled {
		return Width(Reshape(s))
	}
	return Width(s)
}

func clusters(word string) []string {
	var out []string
	for _, r := range word {
		if IsMark(r) && len(out) > 0 {
			out[len(out)-1] += string(r)
			continue
		}
		out = append(out, string(r))
	}
	return out
}

func breakWord(word string, width int, enabled bool) []string {
	var lines []string
	chunk := ""
	for _, cl := range clusters(word) {
		trial := chunk + cl
		if chunk != "" && lineWidth(trial, enabled) > width {
			lines = append(lines, chunk)
			chunk = cl
		} else {
			chunk = trial
		}
	}
	if chunk != "" {
		lines = append(lines, chunk)
	}
	if len(lines) == 0 {
		lines = []string{word}
	}
	return lines
}

// Wrap splits logical text into lines of at most width cells (measured after
// shaping), breaking between words and only inside words that do not fit.
func Wrap(s string, width int, enabled bool) []string {
	s = collapse(s)
	if s == "" {
		return []string{""}
	}
	if width <= 0 || lineWidth(s, enabled) <= width {
		return []string{s}
	}
	var lines []string
	cur := ""
	for _, word := range strings.Split(s, " ") {
		tent := word
		if cur != "" {
			tent = cur + " " + word
		}
		if lineWidth(tent, enabled) <= width {
			cur = tent
			continue
		}
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
		if lineWidth(word, enabled) <= width {
			cur = word
			continue
		}
		for _, part := range breakWord(word, width, enabled) {
			if cur != "" {
				lines = append(lines, cur)
			}
			cur = part
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// PadLeft right-aligns s in width cells.
func PadLeft(s string, width int) string {
	if w := Width(s); width > 0 && w < width {
		return strings.Repeat(" ", width-w) + s
	}
	return s
}

// FormatAyah renders a verse with its end marker as visual lines of at most
// width cells, right-aligned when align is set.
func FormatAyah(arabic string, ayah int, width int, align bool, o Options) []string {
	body := Prepare(arabic, o.Script, o.Harakat)
	marker := AyahMarker(ayah, o.Marker)
	lines := []string{""}
	if body != "" {
		lines = Wrap(body, width, o.Shaping)
	}
	last := len(lines) - 1
	joined := strings.TrimSpace(lines[last] + " " + marker)
	if width > 0 && lines[last] != "" && lineWidth(joined, o.Shaping) > width {
		lines = append(lines, marker)
	} else {
		lines[last] = joined
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		v := ShapeLine(l, o.Shaping)
		if align {
			v = PadLeft(v, width)
		}
		out = append(out, v)
	}
	return out
}

// ShapeText prepares and shapes a short Arabic string (names, titles).
func ShapeText(s string, o Options) string {
	return ShapeLine(Prepare(s, o.Script, o.Harakat), o.Shaping)
}
