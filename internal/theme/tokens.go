package theme

import "strings"

// Tok is a color token.
type Tok int

// Tokens.
const (
	Bg0 Tok = iota
	Bg1
	Bg2
	Bg3
	Sel
	SelFg
	Border
	BorderFocus
	Text
	Text2
	Dim
	Acc
	AccSoft
	OnAcc
	Gold
	GoldSoft
	Info
	Warn
	Danger
	DangerOn
	Prem
	QuranArabic
	QuranActiveBg
	BarBg
	BarBorder
	BarShadow
	PillBg
	PillFg
	PillHover
	PillPressed
	ProgressFill
	ProgressTrack
	BadgeStreamFg
	BadgeStreamBg
	BadgeQueueFg
	BadgeQueueBg
	Hue0
	Hue1
	Hue2
	Hue3
	Hue4
	tokCount
)

var tokKeys = [tokCount]string{
	"bg.app", "bg.panel", "bg.card", "bg.chip", "sel.bg", "sel.fg", "border", "border.focus",
	"text", "text.secondary", "text.dim", "accent", "accent.soft", "accent.on", "gold", "gold.soft",
	"info", "warn", "danger", "danger.on", "prem", "quran.arabic", "quran.active.bg", "bar.bg",
	"bar.border", "bar.shadow", "bar.pill.bg", "bar.pill.fg", "bar.pill.hover", "bar.pill.pressed",
	"bar.progress.fill", "bar.progress.track", "bar.badge.stream.fg", "bar.badge.stream.bg",
	"bar.badge.queue.fg", "bar.badge.queue.bg", "hue.0", "hue.1", "hue.2", "hue.3", "hue.4",
}

// derived lists the token each optional token falls back to.
var derived = map[Tok]Tok{
	SelFg: Text, BorderFocus: Acc, QuranArabic: Text, QuranActiveBg: GoldSoft, BarBg: Bg2,
	PillBg: Bg3, PillFg: Text2, ProgressFill: Acc, BadgeStreamFg: Info, BadgeQueueFg: Text2,
	BadgeQueueBg: Bg3, Hue0: Acc, Hue1: Gold, Hue2: Info, Hue3: Prem, Hue4: Warn,
}

// Tokens lists every token in order.
var Tokens = func() []Tok {
	out := make([]Tok, tokCount)
	for i := range out {
		out[i] = Tok(i)
	}
	return out
}()

// Key is the token's name in theme files.
func (t Tok) Key() string { return tokKeys[t] }

// DerivedFrom returns the fallback token.
func (t Tok) DerivedFrom() (Tok, bool) {
	f, ok := derived[t]
	return f, ok
}

var aliases = map[string]string{
	"app_bg": "bg.app", "bg": "bg.app", "accent2": "gold", "accent_on": "accent.on",
	"text_primary": "text", "text_secondary": "text.secondary", "text_dim": "text.dim",
	"dim": "text.dim", "danger_on": "danger.on", "sel": "sel.bg",
}

// TokFromKey parses a token name, accepting a few legacy aliases.
func TokFromKey(k string) (Tok, bool) {
	k = strings.ToLower(strings.TrimSpace(k))
	if a, ok := aliases[k]; ok {
		k = a
	}
	for i, key := range tokKeys {
		if key == k {
			return Tok(i), true
		}
	}
	return 0, false
}
