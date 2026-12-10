package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/termenv"
	"github.com/rivo/uniseg"

	"github.com/upiksaleh/quranify-go/internal/theme"
)

// Mod is a set of text attributes.
type Mod uint8

// Attributes.
const (
	ModBold Mod = 1 << iota
	ModDim
	ModItalic
	ModUnderline
	ModReversed
)

// Style patches a cell: unset colors keep the cell's colors, Add sets
// attributes and Sub clears them.
type Style struct {
	FG, BG   lipgloss.TerminalColor
	Add, Sub Mod
}

// Patch layers o over s.
func (s Style) Patch(o Style) Style {
	if o.FG != nil {
		s.FG = o.FG
	}
	if o.BG != nil {
		s.BG = o.BG
	}
	s.Add = (s.Add &^ o.Sub) | o.Add
	s.Sub = (s.Sub &^ o.Add) | o.Sub
	return s
}

// With adds attributes.
func (s Style) With(m Mod) Style {
	s.Add |= m
	s.Sub &^= m
	return s
}

// Without removes attributes.
func (s Style) Without(m Mod) Style {
	s.Sub |= m
	s.Add &^= m
	return s
}

// WithFG sets the foreground color.
func (s Style) WithFG(c lipgloss.TerminalColor) Style { s.FG = c; return s }

// WithBG sets the background color.
func (s Style) WithBG(c lipgloss.TerminalColor) Style { s.BG = c; return s }

func color(t theme.Tok) lipgloss.TerminalColor { return theme.Color(t) }

// fgs is the token as foreground.
func fgs(t theme.Tok) Style { return Style{FG: color(t)} }

// bgs is the token as background.
func bgs(t theme.Tok) Style { return Style{BG: color(t)} }

// on is fg over bg.
func on(f, b theme.Tok) Style { return Style{FG: color(f), BG: color(b)} }

// bold is a bold foreground.
func bold(t theme.Tok) Style { return fgs(t).With(ModBold) }

// selected styles the highlighted row; reversed on 16 colors or none.
func selected() Style {
	if p := theme.CurrentProfile(); p == theme.Mono || p == theme.ANSI16 {
		return Style{}.With(ModReversed)
	}
	return on(theme.SelFg, theme.Sel).With(ModBold)
}

// activeChip styles an active tab or chip.
func activeChip() Style {
	if theme.CurrentProfile() == theme.Mono {
		return Style{}.With(ModReversed | ModBold)
	}
	return on(theme.OnAcc, theme.Acc).With(ModBold)
}

// chipStyle styles an inactive chip or button.
func chipStyle() Style { return on(theme.Text2, theme.Bg3) }

// Rect is a screen area.
type Rect struct{ X, Y, W, H int }

// Right is one past the last column.
func (r Rect) Right() int { return r.X + r.W }

// Bottom is one past the last row.
func (r Rect) Bottom() int { return r.Y + r.H }

// Contains reports whether the cell x,y is inside.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.Right() && y >= r.Y && y < r.Bottom()
}

// Intersect is the overlap of r and o.
func (r Rect) Intersect(o Rect) Rect {
	x1, y1 := max(r.X, o.X), max(r.Y, o.Y)
	x2, y2 := min(r.Right(), o.Right()), min(r.Bottom(), o.Bottom())
	if x2 <= x1 || y2 <= y1 {
		return Rect{x1, y1, 0, 0}
	}
	return Rect{x1, y1, x2 - x1, y2 - y1}
}

// Empty reports a zero-sized area.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

type cell struct {
	sym    string
	fg, bg lipgloss.TerminalColor
	mod    Mod
	skip   bool
}

func (c *cell) reset() { *c = cell{sym: " "} }

func (c *cell) setStyle(s Style) {
	if s.FG != nil {
		c.fg = s.FG
	}
	if s.BG != nil {
		c.bg = s.BG
	}
	c.mod = (c.mod | s.Add) &^ s.Sub
}

// Buffer is a grid of styled cells.
type Buffer struct {
	Area  Rect
	cells []cell
}

// NewBuffer is a blank buffer.
func NewBuffer(w, h int) *Buffer {
	b := &Buffer{Area: Rect{0, 0, max(w, 0), max(h, 0)}}
	b.cells = make([]cell, b.Area.W*b.Area.H)
	for i := range b.cells {
		b.cells[i].reset()
	}
	return b
}

func (b *Buffer) at(x, y int) *cell { return &b.cells[y*b.Area.W+x] }

// SetStyle patches every cell in r.
func (b *Buffer) SetStyle(r Rect, s Style) {
	r = r.Intersect(b.Area)
	for y := r.Y; y < r.Bottom(); y++ {
		for x := r.X; x < r.Right(); x++ {
			b.at(x, y).setStyle(s)
		}
	}
}

// setStringN writes graphemes of s from x within maxw cells and returns the
// column after the text.
func (b *Buffer) setStringN(x, y int, s string, maxw int, st Style) int {
	remaining := min(maxw, b.Area.Right()-x)
	g := uniseg.NewGraphemes(s)
	for g.Next() && remaining > 0 {
		cl := g.Str()
		if cl == "\r\n" || cl == "\n" || cl == "\t" {
			continue
		}
		w := runewidth.StringWidth(cl)
		if w == 0 {
			continue
		}
		if w > remaining {
			break
		}
		c := b.at(x, y)
		c.sym = cl
		c.skip = false
		c.setStyle(st)
		for i := 1; i < w; i++ {
			n := b.at(x+i, y)
			n.reset()
			n.skip = true
		}
		x += w
		remaining -= w
	}
	return x
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return true
		}
	}
	return false
}

// put writes s at x,y truncated with an ellipsis to maxw cells and returns the
// width written.
func put(buf *Buffer, x, y int, s string, st Style, maxw int) int {
	if maxw <= 0 || y < buf.Area.Y || y >= buf.Area.Bottom() || x < buf.Area.X || x >= buf.Area.Right() {
		return 0
	}
	maxw = min(maxw, buf.Area.Right()-x)
	s = truncateEllipsis(s, maxw)
	return buf.setStringN(x, y, s, maxw, st) - x
}

// fill clears r and styles it.
func fill(buf *Buffer, r Rect, st Style) {
	r = r.Intersect(buf.Area)
	for y := r.Y; y < r.Bottom(); y++ {
		for x := r.X; x < r.Right(); x++ {
			c := buf.at(x, y)
			c.reset()
			c.setStyle(st)
		}
	}
}

// tint styles r without clearing it.
func tint(buf *Buffer, r Rect, st Style) { buf.SetStyle(r, st) }

// chip draws " label " at x; ok is false when it does not fit before maxX.
func chip(buf *Buffer, x, y int, label string, st Style, maxX int) (Rect, bool) {
	text := " " + label + " "
	w := displayWidth(text)
	if x+w > maxX {
		return Rect{}, false
	}
	put(buf, x, y, text, st, w)
	return Rect{x, y, w, 1}, true
}

func hline(buf *Buffer, x, y, w int, st Style) {
	ch := "─"
	if theme.ASCII() {
		ch = "-"
	}
	for i := 0; i < w; i++ {
		put(buf, x+i, y, ch, st, 1)
	}
}

func colorOf(p termenv.Profile, tc lipgloss.TerminalColor) termenv.Color {
	switch v := tc.(type) {
	case lipgloss.Color:
		return p.Color(string(v))
	case lipgloss.ANSIColor:
		return termenv.ANSIColor(v)
	}
	return nil
}

type cellKey struct {
	fg, bg lipgloss.TerminalColor
	mod    Mod
}

// Render produces the frame as lines of ANSI text.
func (b *Buffer) Render() string {
	p := lipgloss.ColorProfile()
	var out strings.Builder
	for y := 0; y < b.Area.H; y++ {
		x := 0
		for x < b.Area.W {
			c := b.at(x, y)
			k := cellKey{c.fg, c.bg, c.mod}
			var run strings.Builder
			for x < b.Area.W {
				c := b.at(x, y)
				if (cellKey{c.fg, c.bg, c.mod}) != k {
					break
				}
				if !c.skip {
					run.WriteString(c.sym)
				}
				x++
			}
			out.WriteString(styled(p, k, run.String()))
		}
		if y < b.Area.H-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func styled(p termenv.Profile, k cellKey, text string) string {
	st := termenv.Style{}
	plain := true
	if p != termenv.Ascii {
		if c := colorOf(p, k.fg); c != nil {
			st = st.Foreground(c)
			plain = false
		}
		if c := colorOf(p, k.bg); c != nil {
			st = st.Background(c)
			plain = false
		}
	}
	if k.mod&ModBold != 0 {
		st = st.Bold()
		plain = false
	}
	if k.mod&ModDim != 0 {
		st = st.Faint()
		plain = false
	}
	if k.mod&ModItalic != 0 {
		st = st.Italic()
		plain = false
	}
	if k.mod&ModUnderline != 0 {
		st = st.Underline()
		plain = false
	}
	if k.mod&ModReversed != 0 {
		st = st.Reverse()
		plain = false
	}
	if plain {
		return text
	}
	return st.Styled(text)
}

// Text returns the buffer as plain text lines (for tests).
func (b *Buffer) Text() string {
	var out strings.Builder
	for y := 0; y < b.Area.H; y++ {
		for x := 0; x < b.Area.W; x++ {
			if c := b.at(x, y); !c.skip {
				out.WriteString(c.sym)
			}
		}
		if y < b.Area.H-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}
