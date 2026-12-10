package tui

import (
	"fmt"

	"github.com/ohp1x/saleh-cli/internal/rtl"
	"github.com/ohp1x/saleh-cli/internal/theme"
)

func colsFor(v ViewKind, n int) []Col {
	surah := []Col{{3, false, 0, true}, {12, true, 0, false}, {10, false, 2, true}, {12, true, 1, false}, {5, false, 3, true}, {8, false, 4, false}}
	switch v {
	case ViewReciters:
		return []Col{{5, false, 3, true}, {18, true, 0, false}, {10, false, 2, false}, {10, false, 4, false}, {12, true, 1, false}}
	case ViewReciter:
		switch n {
		case 6:
			return surah
		case 4:
			return []Col{{3, false, 0, true}, {16, true, 0, false}, {10, false, 2, true}, {12, true, 1, false}}
		}
	case ViewSurahs:
		return surah
	case ViewSurah:
		return []Col{{5, false, 3, true}, {18, true, 0, false}, {10, false, 2, false}, {12, true, 1, false}}
	case ViewCollections:
		return []Col{{18, true, 0, false}, {6, false, 1, true}, {14, true, 2, false}}
	case ViewCollection:
		return []Col{{3, false, 0, true}, {16, true, 0, false}, {14, true, 1, false}, {8, false, 2, false}}
	case ViewGroups:
		return []Col{{18, true, 0, false}, {6, false, 1, true}}
	case ViewGroup:
		return []Col{{5, false, 3, true}, {18, true, 0, false}, {10, false, 1, false}, {10, false, 2, false}}
	case ViewStories:
		return []Col{{18, true, 0, false}, {12, false, 1, false}, {20, true, 2, false}}
	case ViewFavorites, ViewHome:
		return []Col{{20, true, 0, false}, {10, false, 1, false}, {10, false, 2, false}}[:max(min(n, 3), 1)]
	}
	out := make([]Col, n)
	for i := range out {
		out[i] = Col{Min: 8, Flex: i == 0 || i == n-1, Prio: i}
	}
	return out
}

type tableOpts struct {
	header  string
	titles  []string
	cols    []Col
	focused bool
	listID  int
	// mark returns a prefix (e.g. a check box) for row i.
	mark func(i int) string
	// rowStyle overrides the style of an unselected row.
	rowStyle func(i int) (Sty, bool)
	empty    string
}

// drawTable draws a header, column titles and scrolling rows.
func (m *Model) drawTable(c *Canvas, r Rect, rows []Row, ls *listState, o tableOpts) {
	if r.H <= 0 || r.W <= 0 {
		return
	}
	y := r.Y
	if o.header != "" && r.H >= 3 {
		sty := fg(theme.Text).bold()
		if o.focused {
			sty = fg(theme.Acc).bold()
		}
		c.Put(r.X+1, y, o.header, sty, r.W-2)
		y++
	}
	markW := 0
	if o.mark != nil {
		markW = 4
	}
	inner := r.W - 2 - markW
	widths := fitColumns(o.cols, inner, 2)
	if len(o.titles) > 1 && r.Bottom()-y >= 3 {
		x := r.X + 1 + markW
		for i, title := range o.titles {
			if i >= len(widths) || widths[i] == 0 {
				continue
			}
			cell := padRight(title, widths[i])
			if o.cols[i].Right {
				cell = padLeft(title, widths[i])
			}
			c.Put(x, y, cell, fg(theme.Dim), widths[i])
			x += widths[i] + 2
		}
		y++
	}
	area := Rect{r.X, y, r.W, r.Bottom() - y}
	if len(rows) == 0 {
		if o.empty != "" {
			c.Put(r.X+2, y, o.empty, fg(theme.Dim), r.W-4)
		}
		return
	}
	ls.clampTo(len(rows))
	start, end := ls.window(len(rows), area.H)
	for i := start; i < end; i++ {
		row := rows[i]
		ry := area.Y + i - start
		rect := Rect{r.X, ry, r.W, 1}
		m.addHit(rect, hRow, o.listID, i)
		if row.Section {
			c.Put(r.X+1, ry, row.Cells[0], fg(theme.Gold).bold(), r.W-2)
			continue
		}
		sty := Sty{FG: theme.Color(theme.Text)}
		if s, ok := o.rowStyle0(i); ok {
			sty = s
		}
		if i == ls.Sel {
			if o.focused {
				sty = selected()
			} else {
				sty = on(theme.Text, theme.Bg3)
			}
			c.Fill(rect, sty)
		}
		x := r.X + 1
		if o.mark != nil {
			c.Put(x, ry, o.mark(i), sty, markW)
			x += markW
		}
		for j, cell := range row.Cells {
			if j >= len(widths) || widths[j] == 0 {
				continue
			}
			text := padRight(cell, widths[j])
			if o.cols[j].Right {
				text = padLeft(cell, widths[j])
			}
			cs := sty
			if j == 0 && i != ls.Sel && sty.FG == theme.Color(theme.Text) && len(row.Cells) > 1 && o.cols[j].Right {
				cs = fg(theme.Dim)
			}
			c.Put(x, ry, text, cs, widths[j])
			x += widths[j] + 2
		}
	}
	if len(rows) > area.H && area.H > 2 {
		m.scrollbar(c, Rect{r.Right() - 1, area.Y, 1, area.H}, start, area.H, len(rows))
	}
}

func (o tableOpts) rowStyle0(i int) (Sty, bool) {
	if o.rowStyle == nil {
		return Sty{}, false
	}
	return o.rowStyle(i)
}

func (m *Model) scrollbar(c *Canvas, r Rect, start, visible, total int) {
	thumb := max(r.H*visible/max(total, 1), 1)
	pos := (r.H - thumb) * start / max(total-visible, 1)
	for y := 0; y < r.H; y++ {
		g, sty := "│", fg(theme.Border)
		if theme.ASCII() {
			g = "|"
		}
		if y >= pos && y < pos+thumb {
			g, sty = "┃", fg(theme.Dim)
			if theme.ASCII() {
				g = "#"
			}
		}
		c.Put(r.X, r.Y+y, g, sty, 1)
	}
}

// drawBrowse draws a browse list as a table.
func (m *Model) drawBrowse(c *Canvas, r Rect, id BrowseID, focused bool) {
	b := m.b(id)
	header := b.Header
	if b.Query != "" {
		header += " · /" + b.Query
	}
	empty := t("tui.empty")
	if b.Query != "" {
		empty = t("tui.noMatches", b.Query)
	}
	m.drawTable(c, r, b.Rows, &b.List, tableOpts{
		header: header, titles: b.Columns, cols: colsFor(b.View.Kind, len(b.Columns)),
		focused: focused, listID: int(id), empty: empty,
	})
}

// splitPanes returns list and detail areas; one is empty on narrow screens.
func (m *Model) splitPanes(r Rect, focus Focus) (Rect, Rect) {
	if m.w < wideCols {
		if focus == FocusList {
			return r, Rect{}
		}
		return Rect{}, r
	}
	lw := min(max(r.W*2/5, 36), 64)
	return Rect{r.X, r.Y, lw, r.H}, Rect{r.X + lw + 1, r.Y, r.W - lw - 1, r.H}
}

func (m *Model) vsep(c *Canvas, x, y, h int) {
	for i := 0; i < h; i++ {
		c.Put(x, y+i, vRule(), fg(theme.Border), 1)
	}
}

// buttons draws a row of clickable chips and returns the height used.
func (m *Model) buttons(c *Canvas, r Rect, btns []btn) int {
	if r.H < 1 {
		return 0
	}
	x := r.X + 1
	for _, b := range btns {
		label := " " + b.label + " "
		if x+width(label) > r.Right()-1 {
			break
		}
		sty := on(theme.PillFg, theme.PillBg)
		if theme.CurrentProfile() == theme.Mono || theme.CurrentProfile() == theme.ANSI16 {
			label = "[" + b.label + "]"
			sty = fg(theme.Acc)
		}
		w := c.Put(x, r.Y, label, sty, r.Right()-x)
		m.addHit(Rect{x, r.Y, w, 1}, hAction, 0, b.id)
		x += w + 1
	}
	return 2
}

type btn struct {
	label string
	id    int
}

func (m *Model) drawPanes(c *Canvas, r Rect, list, detail BrowseID) {
	if m.catalogNotice(c, r) {
		return
	}
	focus := m.curFocus()
	lr, dr := m.splitPanes(r, focus)
	if lr.W > 0 {
		inner := lr
		if list == BRecList && inner.H > 6 {
			m.filterChips(c, Rect{inner.X, inner.Y, inner.W, 1})
			inner = Rect{inner.X, inner.Y + 2, inner.W, inner.H - 2}
		}
		m.drawBrowse(c, inner, list, focus == FocusList)
	}
	if lr.W > 0 && dr.W > 0 {
		m.vsep(c, lr.Right(), r.Y, r.H)
	}
	if dr.W > 0 {
		inner := dr
		if inner.H > 8 {
			var btns []btn
			btns = append(btns, btn{glyphPlay() + " " + t("btn.playAll"), btnPlayAll}, btn{theme.Glyph(theme.IconShuffle) + " " + t("btn.shuffle"), btnShufflePlay}, btn{"+ " + t("btn.queueAll"), btnAddAll})
			if _, _, _, ok := m.b(detail).FavTarget(m.cat); ok {
				btns = append(btns, btn{theme.Glyph(theme.IconStar) + " " + t("btn.favorite"), btnFavorite})
			}
			if detail == BRecDetail {
				btns = append(btns, btn{"m " + t("btn.riwayah"), btnMoshaf})
			}
			if detail == BSurDetail {
				btns = append(btns, btn{"t " + t("btn.read"), btnRead})
			}
			used := m.buttons(c, inner, btns)
			inner = Rect{inner.X, inner.Y + used, inner.W, inner.H - used}
		}
		if detail == BSurDetail && inner.H >= 18 {
			preview := inner.H / 3
			m.drawBrowse(c, Rect{inner.X, inner.Y, inner.W, inner.H - preview - 1}, detail, focus == FocusDetail)
			m.drawPreview(c, Rect{inner.X, inner.Bottom() - preview, inner.W, preview}, m.surSelected())
			return
		}
		m.drawBrowse(c, inner, detail, focus == FocusDetail)
	}
}

func (m *Model) filterChips(c *Canvas, r Rect) {
	b := m.b(BRecList)
	val := func(label, v string) string {
		if v == "" {
			return label
		}
		return label + ": " + v
	}
	chips := []struct {
		label  string
		active bool
		id     int
	}{
		{t("tui.all"), b.Filters == (Filters{}), btnFilterAll},
		{"g " + val(t("tui.col.group"), b.Filters.Group), b.Filters.Group != "", btnFilterGroup},
		{"o " + val(t("tui.col.country"), b.Filters.Country), b.Filters.Country != "", btnFilterCountry},
		{"w " + val(t("tui.col.riwayah"), b.Filters.Riwayah), b.Filters.Riwayah != "", btnFilterRiwayah},
	}
	x := r.X + 1
	for _, ch := range chips {
		label := " " + truncate(ch.label, 22) + " "
		sty := on(theme.Text2, theme.Bg3)
		if ch.active {
			sty = activeChip()
		}
		if x+width(label) > r.Right() {
			break
		}
		w := c.Put(x, r.Y, label, sty, r.Right()-x)
		m.addHit(Rect{x, r.Y, w, 1}, hAction, 0, ch.id)
		x += w + 1
	}
}

// drawPreview shows the first verses of a surah.
func (m *Model) drawPreview(c *Canvas, r Rect, n int) {
	c.HLine(r.X+1, r.Y, r.W-2, fg(theme.Border))
	title := fmt.Sprintf(" %s ", t("tui.preview"))
	c.Put(r.X+3, r.Y, title, fg(theme.Gold), r.W-6)
	vs, ok := m.verses[n]
	y := r.Y + 1
	if !ok {
		msg := t("tui.loadingText")
		if m.text.err != "" {
			msg = m.text.err
		}
		c.Put(r.X+2, y, msg, fg(theme.Dim), r.W-4)
		return
	}
	w := r.W - 4
	for _, v := range vs {
		for _, line := range rtl.FormatAyah(v.Arabic, v.Ayah, w, true, m.rtl) {
			if y >= r.Bottom() {
				return
			}
			c.Put(r.X+2, y, line, fg(theme.QuranArabic), w)
			y++
		}
	}
}
