package tui

import (
	"strings"

	"fmt"

	"github.com/ohp1x/saleh-cli/internal/rtl"
	"github.com/ohp1x/saleh-cli/internal/theme"
)

const cardH = 2

type gridPos struct{ line, col int }

// homeCols is the number of card columns for a width.
func homeColsFor(w int) int {
	switch {
	case w >= xlCols:
		return 4
	case w >= wideCols:
		return 3
	case w >= 60:
		return 2
	}
	return 1
}

// homeGrid places rows on visual lines: section titles take one line, cards
// fill cols columns and take cardH+1 lines per row.
func homeGrid(rows []Row, cols int) (pos []gridPos, lines int) {
	pos = make([]gridPos, len(rows))
	line, col := 0, 0
	for i, r := range rows {
		if r.Section {
			if col > 0 {
				line += cardH + 1
				col = 0
			}
			if i > 0 {
				line++
			}
			pos[i] = gridPos{line, 0}
			line++
			continue
		}
		pos[i] = gridPos{line, col}
		col++
		if col == cols {
			col = 0
			line += cardH + 1
		}
	}
	if col > 0 {
		line += cardH + 1
	}
	return pos, line
}

// homeVertical moves to the card above or below.
func (m *Model) homeVertical(d int) {
	b := m.b(BHome)
	if len(b.Rows) == 0 {
		return
	}
	pos, _ := homeGrid(b.Rows, max(m.homeCols, 1))
	cur := pos[min(b.List.Sel, len(pos)-1)]
	best := -1
	for i, p := range pos {
		if b.Rows[i].Section || (d > 0 && p.line <= cur.line) || (d < 0 && p.line >= cur.line) {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		bp := pos[best]
		closerLine := d > 0 && p.line < bp.line || d < 0 && p.line > bp.line
		sameLine := p.line == bp.line
		if closerLine || sameLine && abs(p.col-cur.col) < abs(bp.col-cur.col) {
			best = i
		}
	}
	if best >= 0 {
		b.List.select_(best)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (m *Model) drawHome(c *Canvas, r Rect) {
	if m.catalogNotice(c, r) {
		return
	}
	b := m.b(BHome)
	y := r.Y
	if r.H >= 14 {
		m.drawHero(c, Rect{r.X + 1, y, r.W - 2, 4})
		y += 5
	}
	area := Rect{r.X + 1, y, r.W - 2, r.Bottom() - y}
	cols := homeColsFor(area.W)
	m.homeCols = cols
	pos, total := homeGrid(b.Rows, cols)
	if len(pos) == 0 {
		return
	}
	cw := (area.W - (cols-1)*2) / cols
	sel := min(b.List.Sel, len(pos)-1)
	// keep the selected card (and its section title) visible
	ls := &b.List
	top := ls.Off
	if !ls.free {
		sp := pos[sel].line
		if sel > 0 && b.Rows[sel-1].Section {
			sp = pos[sel-1].line
		}
		if sp < top {
			top = sp
		}
		if pos[sel].line+cardH > top+area.H {
			top = pos[sel].line + cardH - area.H
		}
	}
	top = min(max(top, 0), max(total-area.H, 0))
	ls.Off = top
	for i, row := range b.Rows {
		p := pos[i]
		ly := area.Y + p.line - top
		if row.Section {
			if ly >= area.Y && ly < area.Bottom() {
				c.Put(area.X, ly, row.Cells[0], fg(theme.Gold).bold(), area.W)
			}
			continue
		}
		if ly+cardH <= area.Y || ly >= area.Bottom() {
			continue
		}
		x := area.X + p.col*(cw+2)
		m.drawCard(c, Rect{x, ly, cw, cardH}, area, row, i == sel, i)
	}
	if total > area.H && area.H > 2 {
		m.scrollbar(c, Rect{r.Right() - 1, area.Y, 1, area.H}, top, area.H, total)
	}
}

func kindHue(kind string, i int) theme.Tok {
	switch kind {
	case "reciter", "qari":
		return theme.Hue0
	case "surah":
		return theme.Hue1
	case "collection":
		return theme.Hue2
	case "group":
		return theme.Hue3
	case "story":
		return theme.Hue4
	}
	return theme.Hue(i)
}

func (m *Model) drawCard(c *Canvas, r, clip Rect, row Row, sel bool, i int) {
	bg := theme.Bg2
	title := on(theme.Text, bg).bold()
	sub := on(theme.Text2, bg)
	if sel {
		bg = theme.Sel
		title = on(theme.SelFg, bg).bold()
		sub = on(theme.SelFg, bg)
		if p := theme.CurrentProfile(); p == theme.Mono || p == theme.ANSI16 {
			title, sub = Sty{Rev: true, Bold: true}, Sty{Rev: true}
		}
	}
	for dy := 0; dy < r.H; dy++ {
		y := r.Y + dy
		if y < clip.Y || y >= clip.Bottom() {
			continue
		}
		c.Fill(Rect{r.X, y, r.W, 1}, Sty{BG: title.BG, Rev: title.Rev})
		c.Put(r.X, y, theme.Glyph(theme.IconBar), on(kindHue(row.Kind, i), bg), 1)
		m.addHit(Rect{r.X, y, r.W, 1}, hRow, int(BHome), i)
	}
	text := ""
	if len(row.Cells) > 0 {
		text = row.Cells[0]
	}
	if r.Y >= clip.Y && r.Y < clip.Bottom() {
		c.Put(r.X+2, r.Y, text, title, r.W-3)
	}
	var parts []string
	for _, cell := range row.Cells[min(1, len(row.Cells)):min(3, len(row.Cells))] {
		if cell = strings.TrimSpace(cell); cell != "" {
			parts = append(parts, cell)
		}
	}
	detail := strings.Join(parts, " · ")
	if y := r.Y + 1; y >= clip.Y && y < clip.Bottom() {
		c.Put(r.X+2, y, detail, sub, r.W-3)
	}
}

// drawHero draws the Read and Listen cards for the selected surah.
func (m *Model) drawHero(c *Canvas, r Rect) {
	n := m.surSelected()
	s := m.cat.Surah(n)
	if s == nil {
		return
	}
	w := (r.W - 1) / 2
	cards := []struct {
		rect   Rect
		title  string
		sub    string
		key    string
		accent theme.Tok
		bg     theme.Tok
		action int
	}{
		{Rect{r.X, r.Y, w, r.H}, t("tui.hero.read"), fmt.Sprintf("%d %s  %s", s.ID, s.Transliteration, rtl.ShapeText(s.NameArabic, m.rtl)), "t", theme.Gold, theme.GoldSoft, btnRead},
		{Rect{r.X + w + 1, r.Y, r.W - w - 1, r.H}, t("tui.hero.listen"), t("tui.hero.chooseReciter"), "d", theme.Acc, theme.AccSoft, btnListen},
	}
	for _, cd := range cards {
		bgSty := on(theme.Text, cd.bg)
		if !theme.Rich() {
			bgSty = Sty{}
		}
		c.Fill(cd.rect, bgSty)
		if !theme.Rich() {
			c.Box(cd.rect, fg(cd.accent))
		}
		inset := 2
		y := cd.rect.Y + 1
		ttl := on(cd.accent, cd.bg).bold()
		if !theme.Rich() {
			ttl = fg(cd.accent).bold()
		}
		c.Put(cd.rect.X+inset, y, cd.title, ttl, cd.rect.W-2*inset-4)
		c.Put(cd.rect.Right()-inset-3, y, "["+cd.key+"]", ttl, 3)
		sub := on(theme.Text, cd.bg)
		if !theme.Rich() {
			sub = fg(theme.Text)
		}
		c.Put(cd.rect.X+inset, y+1, cd.sub, sub, cd.rect.W-2*inset)
		m.addHit(cd.rect, hAction, 0, cd.action)
	}
}
