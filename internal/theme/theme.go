// Package theme defines the color tokens, built-in themes, custom TOML
// themes, terminal color profiles and icons used by the interface.
package theme

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/upiksaleh/quranify-go/internal/i18n"
)

// Profile is the terminal color capability.
type Profile int

// Profiles.
const (
	TrueColor Profile = iota
	ANSI256
	ANSI16
	Mono
)

// Label names the profile.
func (p Profile) Label() string {
	switch p {
	case ANSI256:
		return i18n.T("theme.profile256")
	case ANSI16:
		return i18n.T("theme.profile16")
	case Mono:
		return "NO_COLOR"
	}
	return "truecolor"
}

// Detect picks a profile from the environment: NO_COLOR, SALEH_COLORS,
// COLORTERM, TERM_PROGRAM, WT_SESSION and TERM.
func Detect(env func(string) string) Profile {
	if env("NO_COLOR") != "" {
		return Mono
	}
	v := env("SALEH_COLORS")
	if v == "" {
		v = env("QURANIFY_COLORS")
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "truecolor", "24bit", "true":
		return TrueColor
	case "256":
		return ANSI256
	case "16", "8", "ansi":
		return ANSI16
	case "none", "0", "mono", "off":
		return Mono
	}
	ct := strings.ToLower(env("COLORTERM"))
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") {
		return TrueColor
	}
	prog := strings.ToLower(env("TERM_PROGRAM"))
	for _, p := range []string{"ghostty", "iterm.app", "wezterm", "vscode", "tabby", "hyper", "rio"} {
		if strings.Contains(prog, p) {
			return TrueColor
		}
	}
	if env("WT_SESSION") != "" {
		return TrueColor
	}
	term := strings.ToLower(env("TERM"))
	switch {
	case strings.Contains(term, "ghostty"), strings.Contains(term, "kitty"), strings.Contains(term, "direct"):
		return TrueColor
	case strings.Contains(term, "256"):
		return ANSI256
	}
	return ANSI16
}

var (
	mu      sync.RWMutex
	profile = TrueColor
	ascii   bool
	current *Theme
)

// SetProfile selects the color profile and configures the renderer.
func SetProfile(p Profile) {
	mu.Lock()
	profile = p
	mu.Unlock()
	switch p {
	case TrueColor:
		lipgloss.SetColorProfile(termenv.TrueColor)
	case ANSI256:
		lipgloss.SetColorProfile(termenv.ANSI256)
	case ANSI16:
		lipgloss.SetColorProfile(termenv.ANSI)
	default:
		lipgloss.SetColorProfile(termenv.Ascii)
	}
}

// CurrentProfile returns the active profile.
func CurrentProfile() Profile {
	mu.RLock()
	defer mu.RUnlock()
	return profile
}

// SetASCII switches icons to plain ASCII.
func SetASCII(on bool) {
	mu.Lock()
	ascii = on
	mu.Unlock()
}

// ASCII reports whether ASCII icons are used.
func ASCII() bool {
	mu.RLock()
	defer mu.RUnlock()
	return ascii
}

// InitFromEnv detects the profile and icon set (SALEH_ICONS=ascii).
func InitFromEnv(env func(string) string) {
	SetProfile(Detect(env))
	icons := env("SALEH_ICONS")
	if icons == "" {
		icons = env("QURANIFY_ICONS")
	}
	SetASCII(strings.EqualFold(strings.TrimSpace(icons), "ascii"))
}

// Kind is a dark or light theme.
type Kind int

// Kinds.
const (
	Dark Kind = iota
	Light
)

// ParseKind accepts dark/light in English or Indonesian.
func ParseKind(s string) (Kind, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "dark", "gelap":
		return Dark, true
	case "light", "terang":
		return Light, true
	}
	return Dark, false
}

// Label names the kind in the interface language.
func (k Kind) Label() string {
	if k == Light {
		return i18n.T("theme.light")
	}
	return i18n.T("theme.dark")
}

// Icon is ☀ or ☾.
func (k Kind) Icon() string {
	if k == Light {
		return "☀"
	}
	return "☾"
}

// Swatch is one color in three resolutions: 24-bit, xterm-256 index and an
// ANSI-16 name ("" means no color in 16-color mode, "reset" the default).
type Swatch struct {
	RGB  uint32
	Idx  uint8
	ANSI string
}

var ansi16 = map[string]int{
	"black": 0, "red": 1, "green": 2, "yellow": 3, "blue": 4, "magenta": 5, "cyan": 6, "gray": 7,
	"dark-gray": 8, "light-red": 9, "light-green": 10, "light-yellow": 11, "light-blue": 12,
	"light-magenta": 13, "light-cyan": 14, "white": 15,
}

// Color returns the swatch for profile p; nil means "do not set a color".
func (s Swatch) Color(p Profile) lipgloss.TerminalColor {
	switch p {
	case TrueColor:
		return lipgloss.Color(s.Hex())
	case ANSI256:
		return lipgloss.Color(strconv.Itoa(int(s.Idx)))
	case ANSI16:
		if n, ok := ansi16[s.ANSI]; ok {
			return lipgloss.ANSIColor(n)
		}
	}
	return nil
}

// Hex is the #rrggbb form.
func (s Swatch) Hex() string { return fmt.Sprintf("#%06x", s.RGB) }

// ANSILabel names the 16-color value.
func (s Swatch) ANSILabel() string {
	if s.ANSI == "" {
		return "-"
	}
	return s.ANSI
}

// Theme is a resolved set of token colors.
type Theme struct {
	ID       string
	Name     string
	Kind     Kind
	DescEN   string
	DescID   string
	Path     string // custom theme file, empty for built-ins
	Extends  string
	explicit map[Tok]Swatch
	resolved [tokCount]Swatch
}

func newBuiltin(id, name string, kind Kind, en, id2 string, tokens map[Tok]Swatch) *Theme {
	t := &Theme{ID: id, Name: name, Kind: kind, DescEN: en, DescID: id2, explicit: tokens}
	t.Resolve()
	return t
}

// Clone copies a theme.
func (t *Theme) Clone() *Theme {
	c := *t
	c.explicit = make(map[Tok]Swatch, len(t.explicit))
	for k, v := range t.explicit {
		c.explicit[k] = v
	}
	return &c
}

// Resolve fills derived tokens.
func (t *Theme) Resolve() {
	for _, tok := range Tokens {
		cur := tok
		v, found := Swatch{}, false
		for i := 0; i < 4; i++ {
			if s, ok := t.explicit[cur]; ok {
				v, found = s, true
				break
			}
			from, ok := derived[cur]
			if !ok {
				break
			}
			cur = from
		}
		if !found {
			v = Swatch{0x808080, 244, "gray"}
		}
		t.resolved[tok] = v
	}
}

// Get returns a token color.
func (t *Theme) Get(tok Tok) Swatch { return t.resolved[tok] }

// Explicit returns a token color only when the theme sets it.
func (t *Theme) Explicit(tok Tok) (Swatch, bool) {
	s, ok := t.explicit[tok]
	return s, ok
}

// Set overrides a token; call Resolve afterwards.
func (t *Theme) Set(tok Tok, s Swatch) { t.explicit[tok] = s }

// IsCustom reports whether the theme comes from a file.
func (t *Theme) IsCustom() bool { return t.Path != "" }

// Describe returns the description in the interface language.
func (t *Theme) Describe() string {
	if i18n.Current() == i18n.ID && t.DescID != "" {
		return t.DescID
	}
	return t.DescEN
}

// DefaultID is the default theme.
const DefaultID = "malam-madinah"

var builtinThemes = builtins()

// Builtins returns copies of the built-in themes.
func Builtins() []*Theme {
	out := make([]*Theme, len(builtinThemes))
	for i, t := range builtinThemes {
		out[i] = t.Clone()
	}
	return out
}

// Builtin returns a built-in theme by id.
func Builtin(id string) (*Theme, bool) {
	for _, t := range builtinThemes {
		if t.ID == id {
			return t.Clone(), true
		}
	}
	return nil, false
}

// Default returns the default theme.
func Default() *Theme { return builtinThemes[0].Clone() }

// Current is the active theme.
func Current() *Theme {
	mu.RLock()
	defer mu.RUnlock()
	if current == nil {
		return builtinThemes[0]
	}
	return current
}

// SetCurrent activates a theme.
func SetCurrent(t *Theme) {
	mu.Lock()
	current = t
	mu.Unlock()
}

// Color returns the active color for a token, or nil.
func Color(tok Tok) lipgloss.TerminalColor { return Current().Get(tok).Color(CurrentProfile()) }

// Fg is a style with the token as foreground.
func Fg(tok Tok) lipgloss.Style {
	s := lipgloss.NewStyle()
	if c := Color(tok); c != nil {
		s = s.Foreground(c)
	}
	return s
}

// Bg is a style with the token as background.
func Bg(tok Tok) lipgloss.Style {
	s := lipgloss.NewStyle()
	if c := Color(tok); c != nil {
		s = s.Background(c)
	}
	return s
}

// On is fg on bg.
func On(fg, bg Tok) lipgloss.Style {
	s := Fg(fg)
	if c := Color(bg); c != nil {
		s = s.Background(c)
	}
	return s
}

// Bold is a bold foreground style.
func Bold(tok Tok) lipgloss.Style { return Fg(tok).Bold(true) }

// Selected styles the selected row.
func Selected() lipgloss.Style {
	if p := CurrentProfile(); p == Mono || p == ANSI16 {
		return lipgloss.NewStyle().Reverse(true)
	}
	return On(SelFg, Sel).Bold(true)
}

// ActiveChip styles an active chip or tab.
func ActiveChip() lipgloss.Style {
	if CurrentProfile() == Mono {
		return lipgloss.NewStyle().Reverse(true).Bold(true)
	}
	return On(OnAcc, Acc).Bold(true)
}

// Chip styles an inactive chip.
func Chip() lipgloss.Style { return On(Text2, Bg3) }

// Rich reports whether background layers can be drawn.
func Rich() bool { p := CurrentProfile(); return p == TrueColor || p == ANSI256 }

// Hue picks one of five accent hues for n.
func Hue(n int) Tok {
	if n < 0 {
		n = -n
	}
	return []Tok{Hue0, Hue1, Hue2, Hue3, Hue4}[n%5]
}
