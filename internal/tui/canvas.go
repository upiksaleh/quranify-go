// Package tui is the full-screen terminal interface.
package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
	"github.com/muesli/termenv"
	"github.com/rivo/uniseg"

	"github.com/ohp1x/saleh-cli/internal/theme"
)

// Sty is a comparable cell style.
type Sty struct {
	FG, BG            lipgloss.TerminalColor
	Bold, Rev, Dim    bool
	Underline, Italic bool
}

// fg returns a style with the token as foreground.
func fg(t theme.Tok) Sty { return Sty{FG: theme.Color(t)} }

// on returns fg on bg.
func on(f, b theme.Tok) Sty { return Sty{FG: theme.Color(f), BG: theme.Color(b)} }

func (s Sty) bold() Sty  { s.Bold = true; return s }
func (s Sty) rev() Sty   { s.Rev = true; return s }
func (s Sty) under() Sty { s.Underline = true; return s }
func (s Sty) withBG(t theme.Tok) Sty {
	if c := theme.Color(t); c != nil {
		s.BG = c
	}
	return s
}

// selected styles the highlighted row.
func selected() Sty {
	if p := theme.CurrentProfile(); p == theme.Mono || p == theme.ANSI16 {
		return Sty{Rev: true}
	}
	return on(theme.SelFg, theme.Sel).bold()
}

// activeChip styles an active tab or chip.
func activeChip() Sty {
	if theme.CurrentProfile() == theme.Mono {
		return Sty{Rev: true, Bold: true}
	}
	return on(theme.OnAcc, theme.Acc).bold()
}

type cell struct {
	s    string // grapheme cluster; "" for the right half of a wide cluster
	sty  Sty
	cont bool
}

// Canvas is a grid of styled cells rendered once per frame.
type Canvas struct {
	W, H  int
	cells []cell
}

// NewCanvas returns a blank canvas.
func NewCanvas(w, h int, base Sty) *Canvas {
	c := &Canvas{W: max(w, 0), H: max(h, 0)}
	c.cells = make([]cell, c.W*c.H)
	for i := range c.cells {
		c.cells[i] = cell{s: " ", sty: base}
	}
	return c
}

func (c *Canvas) at(x, y int) *cell { return &c.cells[y*c.W+x] }

// Rect is a screen area.
type Rect struct{ X, Y, W, H int }

func (r Rect) Right() int  { return r.X + r.W }
func (r Rect) Bottom() int { return r.Y + r.H }
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.Right() && y >= r.Y && y < r.Bottom()
}
func (r Rect) Inset(dx, dy int) Rect {
	return Rect{r.X + dx, r.Y + dy, max(r.W-2*dx, 0), max(r.H-2*dy, 0)}
}

// Put writes s at x,y using at most maxw cells and returns the width used.
func (c *Canvas) Put(x, y int, s string, sty Sty, maxw int) int {
	if y < 0 || y >= c.H || maxw <= 0 {
		return 0
	}
	used := 0
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		cl := g.Str()
		if cl == "\n" || cl == "\r" {
			continue
		}
		w := runewidth.StringWidth(cl)
		if w == 0 {
			// a lone combining mark: attach it to the previous cell
			if used > 0 && x+used-1 < c.W && x+used-1 >= 0 {
				p := c.at(x+used-1, y)
				p.s += cl
			}
			continue
		}
		if used+w > maxw || x+used+w > c.W {
			break
		}
		if x+used >= 0 {
			*c.at(x+used, y) = cell{s: cl, sty: sty}
			if w == 2 && x+used+1 < c.W {
				*c.at(x+used+1, y) = cell{s: "", sty: sty, cont: true}
			}
		}
		used += w
	}
	return used
}

// Fill paints a rectangle with spaces in sty.
func (c *Canvas) Fill(r Rect, sty Sty) {
	for y := max(r.Y, 0); y < min(r.Bottom(), c.H); y++ {
		for x := max(r.X, 0); x < min(r.Right(), c.W); x++ {
			*c.at(x, y) = cell{s: " ", sty: sty}
		}
	}
}

// Tint changes the background of an area while keeping the text.
func (c *Canvas) Tint(r Rect, bg lipgloss.TerminalColor) {
	for y := max(r.Y, 0); y < min(r.Bottom(), c.H); y++ {
		for x := max(r.X, 0); x < min(r.Right(), c.W); x++ {
			c.at(x, y).sty.BG = bg
		}
	}
}

// Style applies sty to every cell in r, keeping the text.
func (c *Canvas) Style(r Rect, sty Sty) {
	for y := max(r.Y, 0); y < min(r.Bottom(), c.H); y++ {
		for x := max(r.X, 0); x < min(r.Right(), c.W); x++ {
			c.at(x, y).sty = sty
		}
	}
}

// HLine draws a horizontal rule.
func (c *Canvas) HLine(x, y, w int, sty Sty) {
	c.Put(x, y, strings.Repeat(hRule(), max(w, 0)), sty, w)
}

func hRule() string {
	if theme.ASCII() {
		return "-"
	}
	return "─"
}

func vRule() string {
	if theme.ASCII() {
		return "|"
	}
	return "│"
}

// Box draws a frame around r.
func (c *Canvas) Box(r Rect, sty Sty) {
	if r.W < 2 || r.H < 2 {
		return
	}
	tl, tr, bl, br, h, v := "╭", "╮", "╰", "╯", "─", "│"
	if theme.ASCII() {
		tl, tr, bl, br, h, v = "+", "+", "+", "+", "-", "|"
	}
	c.Put(r.X, r.Y, tl+strings.Repeat(h, r.W-2)+tr, sty, r.W)
	c.Put(r.X, r.Bottom()-1, bl+strings.Repeat(h, r.W-2)+br, sty, r.W)
	for y := r.Y + 1; y < r.Bottom()-1; y++ {
		c.Put(r.X, y, v, sty, 1)
		c.Put(r.Right()-1, y, v, sty, 1)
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

// Render produces the frame as lines of ANSI text.
func (c *Canvas) Render() string {
	p := lipgloss.ColorProfile()
	var b strings.Builder
	for y := 0; y < c.H; y++ {
		x := 0
		for x < c.W {
			start := c.at(x, y).sty
			var run strings.Builder
			for x < c.W && c.at(x, y).sty == start {
				if cl := c.at(x, y); !cl.cont {
					run.WriteString(cl.s)
				}
				x++
			}
			b.WriteString(styled(p, start, run.String()))
		}
		if y < c.H-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func styled(p termenv.Profile, s Sty, text string) string {
	if s == (Sty{}) || p == termenv.Ascii && !s.Bold && !s.Rev && !s.Underline {
		if !s.Rev && !s.Bold && !s.Underline {
			return text
		}
	}
	st := termenv.Style{}
	if p != termenv.Ascii {
		if c := colorOf(p, s.FG); c != nil {
			st = st.Foreground(c)
		}
		if c := colorOf(p, s.BG); c != nil {
			st = st.Background(c)
		}
	}
	if s.Bold {
		st = st.Bold()
	}
	if s.Rev {
		st = st.Reverse()
	}
	if s.Dim {
		st = st.Faint()
	}
	if s.Underline {
		st = st.Underline()
	}
	if s.Italic {
		st = st.Italic()
	}
	return st.Styled(text)
}

// width is the display width of s.
func width(s string) int { return runewidth.StringWidth(s) }

// truncate shortens s to max cells, ending with an ellipsis when cut.
func truncate(s string, maxw int) string {
	if maxw <= 0 {
		return ""
	}
	if width(s) <= maxw {
		return s
	}
	if maxw == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		w := runewidth.StringWidth(g.Str())
		if used+w > maxw-1 {
			break
		}
		b.WriteString(g.Str())
		used += w
	}
	return b.String() + "…"
}

// padRight pads s with spaces to w cells (truncating if longer).
func padRight(s string, w int) string {
	s = truncate(s, w)
	return s + strings.Repeat(" ", max(w-width(s), 0))
}

// padLeft right-aligns s in w cells.
func padLeft(s string, w int) string {
	s = truncate(s, w)
	return strings.Repeat(" ", max(w-width(s), 0)) + s
}
