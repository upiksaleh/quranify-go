package tui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/upiksaleh/quranify-go/internal/quranify"
	"github.com/upiksaleh/quranify-go/internal/rtl"
	"github.com/upiksaleh/quranify-go/internal/theme"
	"github.com/upiksaleh/quranify-go/internal/track"
)

func icon(i theme.Icon) string { return theme.Glyph(i) }

func arabicName(r *quranify.Reciter, o rtl.Options) string {
	for _, n := range r.NameOtherLanguages {
		for _, c := range n {
			if c >= 0x0600 && c <= 0x06FF {
				return rtl.ShapeText(n, o)
			}
		}
	}
	return ""
}

func initials(name string) string {
	var out []rune
	words := strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == '-' })
	for _, w := range words {
		for _, c := range w {
			if !unicode.IsLetter(c) {
				continue
			}
			if len(out) < 2 && (unicode.IsUpper(c) || len(out) == 0) {
				out = append(out, []rune(strings.ToUpper(string(c)))...)
			}
			break
		}
	}
	if len(out) == 0 {
		return "♪"
	}
	return string(out)
}

func accessIcon(a quranify.AccessKind) (string, theme.Tok) {
	switch a {
	case quranify.AccessStream:
		return icon(theme.IconDot), theme.Acc
	case quranify.AccessCollection:
		return icon(theme.IconLock), theme.Prem
	}
	return icon(theme.IconRing), theme.Dim
}

func originLabel(o track.Origin) string {
	switch o {
	case track.Local:
		return tr("⤓ lokal", "⤓ local")
	case track.Quranify:
		return tr("aliran Quranify", "Quranify stream")
	}
	return tr("aliran MP3Quran", "MP3Quran stream")
}

// TCell is a table cell.
type TCell struct {
	Text  string
	Style Style
}

func tc(text string, st Style) TCell { return TCell{text, st} }

// TRow is a table row; Mark is drawn in the left column.
type TRow struct {
	Cells   []TCell
	Section bool
	Mark    *TCell
}

// drawTable draws a frameless table with fitted columns, the selected row
// highlighted and its click map recorded.
func drawTable(buf *Buffer, area Rect, header []string, cols []Col, rows []TRow, sel int, focused bool, list ListID, hits *Hits) {
	if area.H <= 0 || area.W < 4 {
		return
	}
	innerX, innerW := area.X+1, max(area.W-2, 0)
	widths := fitColumns(cols, innerW, 2)
	y := area.Y
	headerRows := 0
	if header != nil {
		headerRows = 1
		x := innerX
		for i, w := range widths {
			if w == 0 {
				continue
			}
			label := ""
			if i < len(header) {
				label = header[i]
			}
			txt := padTo(label, w)
			if cols[i].Right {
				txt = padLeft(label, w)
			}
			put(buf, x, y, txt, fgs(theme.Dim), w)
			x += w + 2
		}
		y++
	}
	visible := max(area.Bottom()-y, 0)
	offset := hits.viewOffset(list, sel, len(rows), visible)
	var skip []int
	for i, r := range rows {
		if r.Section {
			skip = append(skip, i)
		}
	}
	hits.push(area, Hit{Type: HitTable, List: list, Offset: offset, HeaderRows: headerRows, RowH: 1, Rows: len(rows), Skip: skip})
	for i := offset; i < len(rows) && i < offset+visible; i++ {
		row := rows[i]
		line := Rect{area.X, y, area.W, 1}
		if row.Section {
			title := ""
			if len(row.Cells) > 0 {
				title = strings.Trim(row.Cells[0].Text, "─ ")
			}
			put(buf, innerX, y, title, bold(theme.Gold), innerW)
			y++
			continue
		}
		isSel := i == sel
		if isSel {
			if focused {
				tint(buf, line, selected())
			} else {
				tint(buf, line, bgs(theme.Bg3))
			}
			mark := theme.Acc
			if focused {
				mark = theme.BorderFocus
			}
			put(buf, area.X, y, icon(theme.IconBar), fgs(mark), 1)
		}
		if row.Mark != nil {
			put(buf, area.X, y, row.Mark.Text, row.Mark.Style, 1)
		}
		x := innerX
		for ci, w := range widths {
			if w == 0 {
				continue
			}
			if ci < len(row.Cells) {
				c := row.Cells[ci]
				txt := truncateEllipsis(c.Text, w)
				if cols[ci].Right {
					txt = padLeft(c.Text, w)
				}
				st := c.Style
				if isSel {
					st = st.With(ModBold)
				}
				put(buf, x, y, txt, st, w)
			}
			x += w + 2
		}
		y++
	}
	if len(rows) == 0 && area.H > headerRows {
		put(buf, innerX, y, "—", fgs(theme.Dim), innerW)
	}
}

// browseRows turns browse rows into table rows with cells in order.
func browseRows(b *Browse, order []int, styles []theme.Tok) []TRow {
	out := make([]TRow, len(b.Rows))
	for ri, r := range b.Rows {
		cells := make([]TCell, len(order))
		for k, i := range order {
			txt := ""
			if i < len(r.Cells) {
				txt = r.Cells[i]
			}
			tok := theme.Text
			if k < len(styles) {
				tok = styles[k]
			}
			cells[k] = tc(txt, fgs(tok))
		}
		out[ri] = TRow{Cells: cells, Section: r.Section}
	}
	return out
}

// draw renders the whole screen.
func (m *Model) draw(w, h int) *Buffer {
	buf := NewBuffer(w, h)
	area := buf.Area
	hits := m.hits.nextFrame()
	fill(buf, area, on(theme.Text, theme.Bg0))
	if tooSmall(w, h) {
		msg := resizeMessage()
		x := area.X + max(area.W-displayWidth(msg), 0)/2
		put(buf, x, area.Y+area.H/2, msg, bold(theme.Warn), area.W)
		m.hits = hits
		return buf
	}
	ch := chrome(w, h)
	if m.barState() == barIdle {
		ch.PlayerH = 1
	}
	top := Rect{area.X, area.Y, area.W, ch.TopH}
	body := Rect{area.X, top.Bottom(), area.W, ch.BodyH(h)}
	pl := Rect{area.X, body.Bottom(), area.W, ch.PlayerH}
	nav := Rect{area.X, pl.Bottom(), area.W, ch.NavH}
	hint := Rect{area.X, nav.Bottom(), area.W, ch.HintH}

	m.drawTop(buf, top, hits)
	homeCols := m.homeCols
	switch m.tab {
	case TabHome:
		homeCols = m.drawHome(buf, body, hits)
	case TabReciter:
		m.drawReciter(buf, body, hits)
	case TabSurah:
		m.drawSurah(buf, body, hits)
	case TabKoleksi:
		m.drawKoleksi(buf, body, hits)
	case TabPustaka:
		m.drawPustaka(buf, body, hits)
	case TabSettings:
		m.drawSettings(buf, body, hits)
	default:
		m.drawNowPlaying(buf, body, hits)
	}
	m.drawPlayerBar(buf, pl, hits)
	if nav.H > 0 {
		m.drawNav(buf, nav, hits)
	}
	if hint.H > 0 {
		m.drawHint(buf, hint)
	}
	switch m.overlay {
	case OverlayDrawer:
		m.drawDrawerOverlay(buf, area, body, hits)
	case OverlayPalette:
		m.drawPalette(buf, area, hits)
	case OverlayAmbient:
		m.drawAmbient(buf, area, hits)
	case OverlayHelp:
		m.drawHelp(buf, area, hits)
	case OverlayThemePicker:
		m.drawThemePicker(buf, area, hits)
	}
	if in := m.input; in != nil {
		y := max(body.Bottom()-1, 0)
		if hint.H > 0 {
			y = hint.Y
		}
		r := Rect{area.X, y, area.W, 1}
		fill(buf, r, on(theme.Text, theme.Bg3))
		label := " " + in.prompt + ": " + in.buffer
		if in.target.kind == InputFilter || in.target.kind == InputQariSearch {
			label = " / " + in.buffer
		}
		lw := put(buf, r.X, y, label, bold(theme.Gold), max(r.W-2, 0))
		put(buf, r.X+lw, y, "▏", fgs(theme.Acc), 1)
	}
	m.homeCols = homeCols
	m.hits = hits
	return buf
}

func (m *Model) drawTop(buf *Buffer, r Rect, hits *Hits) {
	fill(buf, r, on(theme.Text, theme.Bg1))
	wide := r.W >= wideCols
	x := r.X
	brand := " " + icon(theme.IconMoon) + " "
	if r.W >= 64 {
		brand = " " + icon(theme.IconMoon) + " quranify "
	}
	bw := put(buf, x, r.Y, brand, bold(theme.Gold), r.W)
	hits.push(Rect{x, r.Y, bw, 1}, Hit{Type: HitBrand})
	x += bw + 1
	langLabel := " " + strings.ToUpper(tr("id", "en")) + " "
	lw := displayWidth(langLabel)
	langX := max(r.Right()-(lw+1), 0)
	put(buf, langX, r.Y, langLabel, chipStyle(), lw)
	hits.push(Rect{langX, r.Y, lw, 1}, Hit{Type: HitLang})
	rightLimit := max(langX-1, 0)
	if wide {
		for i, tab := range sections {
			parent := m.tab.isReader() && m.prevTab == tab
			st := fgs(theme.Text2)
			if m.tab == tab {
				st = activeChip()
			} else if parent {
				st = bold(theme.Acc)
			}
			rect, ok := chip(buf, x, r.Y, tab.label(), st, max(rightLimit-14, 0))
			if !ok {
				break
			}
			hits.push(rect, Hit{Type: HitSection, N: i})
			x = rect.Right()
		}
		if m.tab.isReader() {
			if rect, ok := chip(buf, x+1, r.Y, m.tab.label(), activeChip(), max(rightLimit-14, 0)); ok {
				if m.tab == TabNowPlaying {
					hits.push(rect, Hit{Type: HitNowPlaying})
				}
				x = rect.Right()
			}
		}
	} else {
		x += put(buf, x, r.Y, m.tab.label(), bold(theme.Text), max(rightLimit-(x+8), 0))
	}
	avail := max(rightLimit-(x+2), 0)
	search := ""
	switch {
	case avail >= 44:
		search = " / " + tr("Cari reciter, surah, ayat…", "Search reciter, surah, ayah…") + "   Ctrl+P "
	case avail >= 24:
		search = " / " + tr("Cari…", "Search…") + "  Ctrl+P "
	case avail >= 5:
		search = " / "
	}
	if search != "" {
		sw := displayWidth(search)
		sx := max(rightLimit-(sw+1), 0)
		put(buf, sx, r.Y, search, on(theme.Dim, theme.Bg3), sw)
		hits.push(Rect{sx, r.Y, sw, 1}, Hit{Type: HitPalette})
	}
}

func (m *Model) drawNav(buf *Buffer, r Rect, hits *Hits) {
	fill(buf, r, on(theme.Text2, theme.Bg1))
	n := len(sections)
	slot := r.W / n
	for i, tab := range sections {
		x := r.X + slot*i
		w := slot
		if i == n-1 {
			w = r.W - slot*(n-1)
		}
		label := tab.label()
		if displayWidth(label)+2 > w {
			label = tab.short()
		}
		parent := m.tab.isReader() && m.prevTab == tab
		st := fgs(theme.Text2)
		if m.tab == tab {
			st = activeChip()
		} else if parent {
			st = bold(theme.Acc)
		}
		rect := Rect{x, r.Y, w, 1}
		if m.tab == tab {
			tint(buf, rect, st)
		}
		put(buf, x+max(w-displayWidth(label), 0)/2, r.Y, label, st, w)
		hits.push(rect, Hit{Type: HitSection, N: i})
	}
}

func (m *Model) drawHint(buf *Buffer, r Rect) {
	fill(buf, r, on(theme.Dim, theme.Bg0))
	help := "? " + tr("bantuan", "help")
	hw := displayWidth(help)
	avail := max(r.W-(hw+3), 0)
	if msg := m.toast(); msg != "" {
		put(buf, r.X+1, r.Y, icon(theme.IconDot)+" "+msg, fgs(theme.Info), avail)
	} else {
		x := r.X + 1
		for _, h := range fitHints(m.hints(), avail) {
			x += put(buf, x, r.Y, h.Key, bold(theme.Text2), avail)
			x += put(buf, x, r.Y, " "+h.Action+"   ", fgs(theme.Dim), avail)
		}
	}
	put(buf, max(r.Right()-(hw+1), 0), r.Y, help, fgs(theme.Dim), hw)
}

// trackTitle is the active track's title, shaped Arabic name and details.
func (m *Model) trackTitle() (title, ar, meta string, ok bool) {
	t, ok := m.currentTrack()
	if !ok {
		return "", "", "", false
	}
	title = t.SurahName
	if t.Surah > 0 {
		name := t.SurahName
		if name == "" {
			name = fmt.Sprintf("Surah %d", t.Surah)
		}
		title = fmt.Sprintf("%d %s", t.Surah, name)
	}
	if t.SurahNameAr == "" {
		if s := m.cat.Surah(t.Surah); s != nil {
			ar = rtl.ShapeText(s.NameArabic, m.rtl)
		}
	} else {
		ar = rtl.ShapeText(t.SurahNameAr, m.rtl)
	}
	parts := []string{t.ReciterName}
	riw := t.Riwayah
	if riw == "" {
		riw = t.MoshafName
	}
	if riw != "" {
		parts = append(parts, riw)
	}
	parts = append(parts, originLabel(t.Origin))
	return title, ar, strings.Join(parts, " · "), true
}

// ---- home ----

type homeKind int

const (
	homeHero homeKind = iota
	homeResume
	homeTitle
	homeCard
)

type homeEl struct {
	y, h   int
	kind   homeKind
	group  int
	title  string
	seeAll bool
	idx    int
	x, w   int
}

// homeGroups are the [start, end) row ranges between section titles.
func homeGroups(rows []Row) [][2]int {
	var out [][2]int
	start := -1
	for i, r := range rows {
		if r.Section {
			if start >= 0 {
				out = append(out, [2]int{start, i})
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, [2]int{start, len(rows)})
	}
	return out
}

func (m *Model) drawHome(buf *Buffer, area Rect, hits *Hits) int {
	b := m.b(BHome)
	pad := 1
	if area.W >= 80 {
		pad = 2
	}
	inner := Rect{area.X + pad, area.Y, max(area.W-pad*2, 0), area.H}
	gap, minCard := 2, 24
	compact := inner.W < 52 || area.H < 14
	cols := 1
	if !compact {
		cols = min(max((inner.W+gap)/(minCard+gap), 1), 6)
	}
	cw := inner.W
	if !compact {
		cw = (inner.W - gap*(cols-1)) / cols
	}
	cardH, rowGap := 3, 1
	if compact {
		cardH, rowGap = 1, 0
	}
	heroH := 2
	if area.H >= 14 {
		heroH = 4
	}
	els := []homeEl{{y: 0, h: heroH, kind: homeHero}}
	y := heroH + 1
	if len(m.library.Recent) > 0 {
		els = append(els, homeEl{y: y, h: 1, kind: homeResume})
		y += 2
	}
	groups := homeGroups(b.Rows)
	var titles []string
	for _, r := range b.Rows {
		if r.Section {
			titles = append(titles, strings.Trim(r.Cells[0], "─ "))
		}
	}
	favTitle, recentTitle := t("favorites"), t("recent")
	for gi, g := range groups {
		title := ""
		if gi < len(titles) {
			title = titles[gi]
		}
		els = append(els, homeEl{y: y, h: 1, kind: homeTitle, group: gi, title: title, seeAll: title != favTitle && title != recentTitle})
		y++
		if !compact {
			y++
		}
		for k, idx := 0, g[0]; idx < g[1]; k, idx = k+1, idx+1 {
			col, row := k%cols, k/cols
			els = append(els, homeEl{y: y + row*(cardH+rowGap), h: cardH, kind: homeCard, idx: idx, x: inner.X + col*(cw+gap), w: cw})
		}
		nrows := (g[1] - g[0] + cols - 1) / cols
		y += nrows*(cardH+rowGap) + 1
	}
	total := y
	sel := b.Selected
	var span *Span
	for _, se := range els {
		if se.kind != homeCard || se.idx != sel {
			continue
		}
		sp := Span{Top: se.y, Bottom: min(se.y+se.h+1, total), Head: -1}
		head := -1
		for _, e := range els {
			if e.kind == homeTitle && e.y <= se.y && e.y > head {
				head = e.y
			}
		}
		if head >= 0 {
			first := true
			for _, e := range els {
				if e.kind == homeTitle && e.y < head {
					first = false
				}
			}
			if first {
				head = 0
			}
		}
		sp.Head = head
		span = &sp
		break
	}
	offset := hits.viewOffsetSpan(ListHome, sel, span, total, area.H)
	hits.push(area, Hit{Type: HitArea, List: ListHome})
	pageH := max(total, area.H)
	page := NewBuffer(area.Right(), pageH)
	fill(page, Rect{area.X, 0, area.W, pageH}, on(theme.Text, theme.Bg0))
	ph := newHits()
	for _, el := range els {
		vy := el.y
		switch el.kind {
		case homeHero:
			m.drawHero(page, Rect{inner.X, vy, inner.W, el.h}, ph)
		case homeResume:
			if len(m.library.Recent) > 0 {
				name := tr("Lanjutkan", "Continue") + "  c   " + m.library.Recent[0].Title
				w := put(page, inner.X, vy, name, fgs(theme.Acc), inner.W)
				ph.push(Rect{inner.X, vy, w, 1}, Hit{Type: HitAction, Act: ActContinue})
			}
		case homeTitle:
			put(page, inner.X, vy, el.title, bold(theme.Text), inner.W)
			if el.seeAll {
				label := tr("Lihat semua", "See all") + " " + icon(theme.IconMore)
				w := displayWidth(label)
				x := max(inner.Right()-w, 0)
				put(page, x, vy, label, fgs(theme.Acc), w)
				ph.push(Rect{x, vy, w, 1}, Hit{Type: HitAction, Act: ActSeeAll, N: el.group})
			}
		case homeCard:
			rect := Rect{el.x, vy, el.w, el.h}
			m.drawCard(page, &b.Rows[el.idx], el.idx, el.idx == sel, rect, compact)
			ph.push(rect, Hit{Type: HitRow, List: ListHome, N: el.idx})
		}
	}
	for dy := 0; dy < area.H; dy++ {
		py := offset + dy
		if py >= pageH {
			break
		}
		for x := area.X; x < area.Right(); x++ {
			*buf.at(x, area.Y+dy) = *page.at(x, py)
		}
	}
	for _, r := range ph.Regions {
		topY := max(r.Rect.Y, offset)
		bottom := min(r.Rect.Bottom(), offset+area.H)
		if topY < bottom {
			hits.push(Rect{r.Rect.X, area.Y + (topY - offset), r.Rect.W, bottom - topY}, r.Hit)
		}
	}
	return cols
}

func (m *Model) cardIcon(a RowAction, idx int) (string, theme.Tok) {
	switch a.Kind {
	case ActOpenReciter, ActPlayReciterSurah:
		if r := m.cat.Reciter(a.ID); r != nil {
			return initials(r.Name), theme.Hue(int(a.ID))
		}
		return icon(theme.IconDot), theme.Acc
	case ActOpenCollection, ActPlayCollection:
		return icon(theme.IconNote), theme.Hue(idx + 1)
	case ActOpenGroup:
		return icon(theme.IconStar), theme.Gold
	case ActPlayStory:
		return icon(theme.IconMoon), theme.Prem
	case ActGoto:
		return icon(theme.IconMore), theme.Acc
	}
	return icon(theme.IconDot), theme.Dim
}

func (m *Model) drawCard(buf *Buffer, row *Row, idx int, sel bool, r Rect, compact bool) {
	bg := theme.Bg2
	base := on(theme.Text, theme.Bg2)
	if sel {
		bg = theme.Sel
		base = selected()
	}
	fill(buf, r, base)
	if sel {
		for y := r.Y; y < r.Bottom(); y++ {
			put(buf, r.X, y, icon(theme.IconBar), on(theme.Acc, bg), 1)
		}
	}
	ic, hue := m.cardIcon(row.Action, idx)
	name, sub, meta := cellAt(row.Cells, 0), cellAt(row.Cells, 1), cellAt(row.Cells, 2)
	playing := false
	if t, ok := m.currentTrack(); ok && row.Action.Kind == ActOpenReciter {
		playing = t.ReciterID == row.Action.ID
	}
	nameSt := on(theme.Text, bg).With(ModBold)
	icw := max(displayWidth(ic), 1)
	put(buf, r.X+2, r.Y, ic, on(hue, bg).With(ModBold), icw)
	if compact {
		nx := r.X + 3 + icw
		nw := put(buf, nx, r.Y, name, nameSt, max(r.W-(icw+4), 0))
		if rest := r.Right() - (nx + nw + 2); rest > 6 {
			put(buf, nx+nw+2, r.Y, sub, on(theme.Dim, bg), rest)
		}
		return
	}
	tx := r.X + 3 + icw
	tw := max(r.Right()-(tx+1), 0)
	put(buf, tx, r.Y, name, nameSt, tw)
	if playing {
		put(buf, max(r.Right()-2, 0), r.Y, icon(theme.IconNote), on(theme.Gold, bg), 1)
	}
	subTok := theme.Text2
	if strings.Contains(sub, "premium") || strings.Contains(sub, "login") {
		subTok = theme.Prem
	}
	put(buf, tx, r.Y+1, sub, on(subTok, bg), tw)
	put(buf, tx, r.Y+2, meta, on(theme.Dim, bg), tw)
}

func (m *Model) drawHero(buf *Buffer, r Rect, hits *Hits) {
	s := m.cat.Surah(m.surSelected())
	if s == nil {
		return
	}
	width := (r.W - 1) / 2
	reading := Rect{r.X, r.Y, width, r.H}
	listening := Rect{reading.Right() + 1, r.Y, r.W - width - 1, r.H}
	cards := []struct {
		rect            Rect
		title, sub, key string
		accent, bg      theme.Tok
		act             Act
	}{
		{reading, tr("Baca", "Read"), s.Transliteration, "t", theme.Gold, theme.GoldSoft, ActReadSurah},
		{listening, tr("Dengarkan", "Listen"), tr("Pilih qari", "Choose reciter"), "d", theme.Acc, theme.AccSoft, ActListenSurah},
	}
	for _, c := range cards {
		fill(buf, c.rect, bgs(c.bg))
		inset := 1
		if c.rect.W >= 24 {
			inset = 2
		}
		x := c.rect.X + inset
		w := max(c.rect.W-2*inset, 0)
		y := c.rect.Y
		if c.rect.H >= 4 {
			y++
		}
		put(buf, x, y, c.title, on(c.accent, c.bg).With(ModBold), max(w-4, 0))
		put(buf, c.rect.Right()-inset-3, y, "["+c.key+"]", on(c.accent, c.bg), 3)
		put(buf, x, y+1, c.sub, on(theme.Text, c.bg), w)
		hits.push(c.rect, Hit{Type: HitAction, Act: c.act})
	}
}

// ---- panes ----

// splitPanes splits area into list and detail, or one pane when narrow.
func (m *Model) splitPanes(area Rect, listW int) (list, detail *Rect) {
	if area.W >= wideCols {
		lw := min(listW, area.W/2)
		l := Rect{area.X, area.Y, lw, area.H}
		d := Rect{area.X + lw + 1, area.Y, max(area.W-(lw+1), 0), area.H}
		return &l, &d
	}
	a := area
	if m.curFocus() == FocusList {
		return &a, nil
	}
	return nil, &a
}

func vsep(buf *Buffer, x int, area Rect) {
	ch := "│"
	if theme.ASCII() {
		ch = "|"
	}
	for y := area.Y; y < area.Bottom(); y++ {
		put(buf, x, y, ch, fgs(theme.Border), 1)
	}
}

// listHeader draws a list title, its count and the filter box.
func (m *Model) listHeader(buf *Buffer, r Rect, title string, count int, query string, focused bool, hits *Hits) {
	st := bold(theme.Text2)
	if focused {
		st = bold(theme.Text)
	}
	w := put(buf, r.X+1, r.Y, title, st, max(r.W-2, 0))
	put(buf, r.X+2+w, r.Y, strconv.Itoa(count), fgs(theme.Dim), 6)
	label := "/ " + tr("filter", "filter")
	if query != "" {
		label = "/ " + query
	}
	lw := displayWidth(label) + 2
	x := max(r.Right()-(lw+1), 0)
	if x > r.X+w+8 {
		tok := theme.Dim
		if query != "" {
			tok = theme.Gold
		}
		put(buf, x, r.Y, " "+label+" ", on(tok, theme.Bg2), lw)
		hits.push(Rect{x, r.Y, lw, 1}, Hit{Type: HitAction, Act: ActSearch})
	}
}

type button struct {
	label   string
	act     Act
	primary bool
}

func actionRow(buf *Buffer, x, y, maxX int, btns []button, hits *Hits) {
	for _, b := range btns {
		st := chipStyle()
		if b.primary {
			st = activeChip()
		}
		r, ok := chip(buf, x, y, b.label, st, maxX)
		if !ok {
			break
		}
		hits.push(r, Hit{Type: HitAction, Act: b.act})
		x = r.Right() + 1
	}
}

func backLink(buf *Buffer, x, y int, hits *Hits) int {
	label := icon(theme.IconBack) + " " + tr("Kembali", "Back") + "  Esc"
	w := put(buf, x, y, label, fgs(theme.Acc), 16)
	hits.push(Rect{x, y, w, 1}, Hit{Type: HitAction, Act: ActBack})
	return w
}

func favBtn(fav bool) button {
	ic := icon(theme.IconStarOff)
	if fav {
		ic = icon(theme.IconStar)
	}
	return button{ic + " " + t("favorite"), ActFavorite, false}
}

// ---- reciter ----

func (m *Model) drawReciter(buf *Buffer, area Rect, hits *Hits) {
	list, detail := m.splitPanes(area, 38)
	if list != nil {
		m.drawRecList(buf, *list, hits)
	}
	if detail != nil {
		if list != nil {
			vsep(buf, detail.X-1, *detail)
		}
		m.drawRecDetail(buf, *detail, list == nil, hits)
	}
}

func (m *Model) drawRecList(buf *Buffer, r Rect, hits *Hits) {
	b := m.b(BRecList)
	focused := m.curFocus() == FocusList
	m.listHeader(buf, r, "Reciter", b.TrackRows(), b.Query, focused, hits)
	y, x := r.Y+1, r.X+1
	f := b.Filters
	orLabel := func(v, def string) string {
		if v != "" {
			return v
		}
		return def
	}
	chips := []struct {
		label  string
		active bool
	}{
		{t("all"), f.Group == "" && f.Country == "" && f.Riwayah == ""},
		{orLabel(f.Group, t("group")), f.Group != ""},
		{orLabel(f.Country, t("country")), f.Country != ""},
		{orLabel(f.Riwayah, t("riwayah")), f.Riwayah != ""},
	}
	for i, c := range chips {
		st := chipStyle()
		if c.active {
			st = activeChip()
		}
		rect, ok := chip(buf, x, y, truncateEllipsis(c.label, 14), st, r.Right())
		if !ok {
			break
		}
		hits.push(rect, Hit{Type: HitFilter, N: i})
		x = rect.Right() + 1
	}
	body := Rect{r.X, r.Y + 3, r.W, max(r.H-3, 0)}
	m.drawTwoLineList(buf, b, body, focused, ListRecList, hits)
}

// drawTwoLineList draws reciters as name / country · riwayah.
func (m *Model) drawTwoLineList(buf *Buffer, b *Browse, area Rect, focused bool, list ListID, hits *Hits) {
	rowH := 1
	if area.H >= 12 {
		rowH = 2
	}
	visible := area.H / rowH
	sel := b.Selected
	offset := hits.viewOffset(list, sel, len(b.Rows), visible)
	hits.push(area, Hit{Type: HitTable, List: list, Offset: offset, RowH: rowH, Rows: len(b.Rows)})
	var playingID int64 = -1
	if t, ok := m.currentTrack(); ok {
		playingID = t.ReciterID
	}
	for k, i := 0, offset; i < len(b.Rows) && k < visible; k, i = k+1, i+1 {
		row := &b.Rows[i]
		y := area.Y + k*rowH
		rect := Rect{area.X, y, area.W, rowH}
		isSel := i == sel
		if isSel {
			if focused {
				tint(buf, rect, selected())
			} else {
				tint(buf, rect, bgs(theme.Bg3))
			}
			for yy := y; yy < y+rowH; yy++ {
				put(buf, area.X, yy, icon(theme.IconBar), fgs(theme.Acc), 1)
			}
		}
		var id int64 = -2
		if row.Action.Kind == ActOpenReciter || row.Action.Kind == ActPlayReciterSurah {
			id = row.Action.ID
		}
		ic, tok := icon(theme.IconDot), theme.Acc
		if rr := m.cat.Reciter(id); rr != nil {
			ic, tok = accessIcon(rr.AccessKind())
		}
		put(buf, area.X+2, y, ic, fgs(tok), 1)
		nst := fgs(theme.Text)
		if isSel {
			nst = bold(theme.Text)
		}
		nw := max(area.W-7, 0)
		put(buf, area.X+4, y, cellAt(row.Cells, 1), nst, nw)
		if playingID == id {
			put(buf, max(area.Right()-2, 0), y, icon(theme.IconNote), bold(theme.Gold), 1)
		}
		if rowH == 2 {
			var parts []string
			second := cellAt(row.Cells, 3)
			if len(row.Cells) > 4 {
				second = row.Cells[4]
			}
			for _, s := range []string{cellAt(row.Cells, 2), second} {
				if s != "" {
					parts = append(parts, s)
				}
			}
			put(buf, area.X+4, y+1, strings.Join(parts, " · "), fgs(theme.Dim), nw)
		}
	}
}

func (m *Model) drawRecDetail(buf *Buffer, r Rect, solo bool, hits *Hits) {
	b := m.b(BRecDetail)
	id, ok := m.recSelected()
	if !ok {
		return
	}
	rec := m.cat.Reciter(id)
	if rec == nil {
		return
	}
	focused := m.curFocus() == FocusDetail
	x0 := r.X + 2
	wmax := max(r.W-4, 0)
	y := r.Y
	if solo {
		backLink(buf, x0, y, hits)
		y++
	}
	tall := r.H >= 18
	mono := tall && wmax >= 50
	if mono {
		hue := theme.Hue(int(id))
		fill(buf, Rect{x0, y, 6, 3}, on(hue, theme.Bg3))
		put(buf, x0+2, y+1, initials(rec.Name), on(hue, theme.Bg3).With(ModBold), 2)
	}
	tx := x0
	if mono {
		tx = x0 + 8
	}
	tw := max(r.Right()-(tx+2), 0)
	fav := m.library.IsFavorite("reciter", id)
	name := rec.Name
	if fav {
		name += " " + icon(theme.IconStar)
	}
	nw := put(buf, tx, y, name, bold(theme.Text), tw)
	ar := arabicName(rec, m.rtl)
	aw := displayWidth(ar)
	if ar != "" && nw+aw+4 <= tw {
		put(buf, max(r.Right()-(aw+2), 0), y, ar, bold(theme.Gold), aw)
	}
	moshafs := usableMoshafs(rec)
	n := int(rec.SurahCount)
	if n == 0 {
		n = len(rec.SurahNumbers)
	}
	ic, tok := accessIcon(rec.AccessKind())
	put(buf, tx, y+1, ic, fgs(tok), 1)
	put(buf, tx+2, y+1, fmt.Sprintf("%s · %d surah · %d riwayat · %s", rec.CountryName, n, len(moshafs), accessLabel(rec)),
		fgs(theme.Text2), max(tw-2, 0))
	x := tx
	if len(moshafs) > 0 {
		cur := min(b.MoshafIdx, len(moshafs)-1)
		for i, mo := range moshafs {
			label := truncateEllipsis(mo.Name, 28)
			if mo.Name == "" {
				label = fmt.Sprintf("#%d", i+1)
			}
			st := chipStyle()
			if i == cur {
				st = activeChip()
			}
			rect, ok := chip(buf, x, y+2, label, st, max(r.Right()-1, 0))
			if !ok {
				break
			}
			hits.push(rect, Hit{Type: HitRiwayat, N: i})
			x = rect.Right() + 1
		}
	}
	if tall {
		y += 4
	} else {
		y += 3
	}
	actionRow(buf, x0, y, r.Right(), []button{
		{icon(theme.IconPlay) + " " + t("play_all"), ActPlayAllBtn, true},
		{icon(theme.IconShuffle) + " " + t("shuffle"), ActShuffleBtn, false},
		{"+ " + tr("Antrean", "Queue"), ActAddAll, false},
		favBtn(fav),
	}, hits)
	if tall {
		y += 2
	} else {
		y++
	}
	table := Rect{r.X, y, r.W, max(r.Bottom()-y, 0)}
	if len(b.Rows) == 0 {
		msg := rec.Reason
		if msg == "" {
			msg = tr("Tidak ada audio publik — hanya di quranify.pro.", "No public audio — quranify.pro only.")
		}
		put(buf, x0, y, msg, fgs(theme.Prem), wmax)
		return
	}
	playing := -1
	if t, ok := m.currentTrack(); ok && t.ReciterID == id {
		playing = t.Surah
	}
	if len(b.Columns) == 6 {
		cols := []Col{rcol(3, false, 0), col(14, true, 0), col(12, true, 2), rcol(4, false, 3), col(9, false, 4), rcol(10, false, 1)}
		header := []string{"#", "Surah", t("meaning"), t("ayahs"), t("place"), t("arabic")}
		rows := browseRows(b, []int{0, 1, 3, 4, 5, 2}, []theme.Tok{theme.Dim, theme.Text, theme.Text2, theme.Dim, theme.Dim, theme.Gold})
		for i := range rows {
			if a := b.Rows[i].Action; a.Kind == ActPlayReciterSurah && a.N == playing {
				rows[i].Mark = &TCell{icon(theme.IconNote), bold(theme.Gold)}
				rows[i].Cells[1].Style = bold(theme.Acc)
			}
		}
		drawTable(buf, table, header, cols, rows, b.Selected, focused, ListRecDetail, hits)
		return
	}
	cols := []Col{rcol(3, false, 0), col(16, true, 0), rcol(10, false, 1), col(12, true, 2)}
	header := []string{"#", t("name"), t("arabic"), t("collections")}
	rows := browseRows(b, []int{0, 1, 2, 3}, []theme.Tok{theme.Dim, theme.Text, theme.Gold, theme.Text2})
	drawTable(buf, table, header, cols, rows, b.Selected, focused, ListRecDetail, hits)
}

// ---- surah ----

func (m *Model) drawSurah(buf *Buffer, area Rect, hits *Hits) {
	list, detail := m.splitPanes(area, 40)
	if list != nil {
		l := *list
		b := m.b(BSurList)
		focused := m.curFocus() == FocusList
		m.listHeader(buf, l, "Surah", b.TrackRows(), b.Query, focused, hits)
		cols := []Col{rcol(3, false, 0), col(12, true, 0), rcol(3, false, 2), rcol(9, false, 1)}
		playing := -1
		if t, ok := m.currentTrack(); ok {
			playing = t.Surah
		}
		rows := browseRows(b, []int{0, 1, 4, 2}, []theme.Tok{theme.Dim, theme.Text, theme.Dim, theme.Gold})
		for i := range rows {
			if a := b.Rows[i].Action; a.Kind == ActOpenSurah && int(a.ID) == playing {
				rows[i].Mark = &TCell{icon(theme.IconNote), bold(theme.Gold)}
			}
		}
		body := Rect{l.X, l.Y + 2, l.W, max(l.H-2, 0)}
		drawTable(buf, body, nil, cols, rows, b.Selected, focused, ListSurList, hits)
	}
	if detail != nil {
		if list != nil {
			vsep(buf, detail.X-1, *detail)
		}
		m.drawSurahDetail(buf, *detail, list == nil, hits)
	}
}

func placeLabel(rev string) string {
	switch strings.ToLower(rev) {
	case "meccan", "makkiyah", "mecca":
		return t("meccan")
	case "medinan", "madaniyah", "medina":
		return t("medinan")
	}
	return ""
}

func (m *Model) drawSurahDetail(buf *Buffer, r Rect, solo bool, hits *Hits) {
	n := m.surSelected()
	s := m.cat.Surah(n)
	if s == nil {
		return
	}
	b := m.b(BSurDetail)
	focused := m.curFocus() == FocusDetail
	x0 := r.X + 2
	wmax := max(r.W-4, 0)
	y := r.Y
	if solo {
		backLink(buf, x0, y, hits)
		y++
	}
	headH := 2
	if r.H >= 17 {
		headH = 4
	}
	header := Rect{r.X, y, r.W, headH}
	fill(buf, header, bgs(theme.GoldSoft))
	baseline := y
	if headH == 4 {
		baseline++
	}
	tw := put(buf, x0, baseline, fmt.Sprintf("%03d  %s", s.ID, s.Transliteration), on(theme.Text, theme.GoldSoft).With(ModBold), wmax)
	ar := rtl.ShapeText(s.NameArabic, m.rtl)
	aw := displayWidth(ar)
	if tw+aw+2 <= wmax {
		put(buf, r.Right()-aw-2, baseline, ar, on(theme.Gold, theme.GoldSoft), aw)
	}
	meta := fmt.Sprintf("%s · %s · %d %s", surahMeaning(m.cat, n), placeLabel(s.RevelationType), s.TotalVerses, t("ayahs"))
	put(buf, x0, baseline+1, meta, on(theme.Text2, theme.GoldSoft), wmax)
	y = header.Bottom()
	active, ok := chip(buf, x0, y, tr("Dengarkan", "Listen"), activeChip(), r.Right())
	if !ok {
		return
	}
	read := tr("Baca", "Read") + "  t"
	if rect, ok := chip(buf, active.Right()+1, y, read, chipStyle(), r.Right()); ok {
		hits.push(rect, Hit{Type: HitAction, Act: ActReadSurah})
	}
	fav := favBtn(m.library.IsFavorite("surah", n))
	fw := displayWidth(fav.label) + 2
	if r.Right()-(fw+1) > active.Right()+displayWidth(read)+4 {
		actionRow(buf, r.Right()-fw-1, y, r.Right(), []button{fav}, hits)
	}
	y++
	sideBySide := r.W >= 76 && r.Bottom()-y >= 8
	cardH := 2
	if r.H >= 17 {
		cardH = 4
	}
	var card, list Rect
	if sideBySide {
		cw := min(max(r.W/3, 26), 38)
		card = Rect{r.Right() - cw, y + 1, cw, 5}
		list = Rect{r.X, y + 1, r.W - cw - 1, r.Bottom() - y - 1}
	} else {
		card = Rect{r.X, y, r.W, cardH}
		list = Rect{r.X, card.Bottom(), r.W, max(r.Bottom()-card.Bottom(), 0)}
	}
	fill(buf, card, bgs(theme.AccSoft))
	cx, cw := card.X+1, max(card.W-2, 0)
	selName, hasSel := "", false
	if b.Selected < len(b.Rows) && len(b.Rows[b.Selected].Cells) > 1 {
		selName, hasSel = b.Rows[b.Selected].Cells[1], true
	}
	label := tr("Qari pilihan", "Selected reciter")
	name := selName
	if !hasSel {
		name = tr("Belum ada qari", "No reciters")
	}
	nameLine, title := card.Y, label+" · "+name
	if card.H >= 4 {
		put(buf, cx, card.Y, label, on(theme.Acc, theme.AccSoft), cw)
		nameLine, title = card.Y+1, name
	}
	put(buf, cx, nameLine, title, on(theme.Text, theme.AccSoft).With(ModBold), cw)
	if hasSel {
		actionRow(buf, cx, card.Bottom()-1, card.Right(), []button{
			{icon(theme.IconPlay) + " " + t("play"), ActPlaySelectedQari, true},
			{"+ " + tr("Antrean", "Queue"), ActQueueSelectedQari, false},
		}, hits)
	}
	if sideBySide {
		if vs := m.verses[n]; len(vs) > 0 {
			v := vs[0]
			top := card.Bottom() + 1
			put(buf, cx, top, tr("Ayat", "Ayah")+" · 1", fgs(theme.Gold), cw)
			lineY := top + 1
			for _, line := range rtl.FormatAyah(v.Arabic, v.Ayah, cw, true, m.rtl) {
				if lineY >= r.Bottom() {
					break
				}
				putArabic(buf, cx, lineY, line, fgs(theme.QuranArabic), cw)
				lineY++
			}
			trans := v.EN
			if isID() {
				trans = v.ID
			}
			for _, line := range wrapPlain(trans, cw) {
				if lineY >= r.Bottom() {
					break
				}
				put(buf, cx, lineY, line, fgs(theme.Text2), cw)
				lineY++
			}
		}
	}
	if list.H <= 0 {
		return
	}
	put(buf, list.X+1, list.Y, fmt.Sprintf("%s · %d", tr("Pilih qari", "Choose reciter"), b.TrackRows()), bold(theme.Text2), max(list.W-2, 0))
	table := Rect{list.X, list.Y + 1, list.W, max(list.H-1, 0)}
	cols := []Col{col(18, true, 0), col(10, false, 1), col(14, true, 2)}
	var hdr []string
	if table.H >= 4 {
		hdr = []string{t("reciter"), t("country"), t("riwayah")}
	}
	rows := browseRows(b, []int{1, 2, 3}, []theme.Tok{theme.Text, theme.Text2, theme.Dim})
	drawTable(buf, table, hdr, cols, rows, b.Selected, focused, ListSurDetail, hits)
}

// ---- collections ----

func subtabs(buf *Buffer, r Rect, labels []string, active int, hits *Hits) {
	x := r.X + 1
	for i, l := range labels {
		st := chipStyle()
		if i == active {
			st = activeChip()
		}
		rect, ok := chip(buf, x, r.Y, l, st, r.Right())
		if !ok {
			break
		}
		hits.push(rect, Hit{Type: HitSubTab, N: i})
		x = rect.Right() + 1
	}
}

func markPremium(rows []TRow, c int) {
	for i := range rows {
		if c < len(rows[i].Cells) && strings.Contains(rows[i].Cells[c].Text, "login") {
			rows[i].Cells[c] = tc(icon(theme.IconLock)+" premium", fgs(theme.Prem))
		}
	}
}

func (m *Model) drawKoleksi(buf *Buffer, area Rect, hits *Hits) {
	labels := []string{t("collections"), t("groups"), tr("Cerita Audio", "Audio Stories"), "MP3Quran", tr("Katalog", "Catalog")}
	if area.W < 72 {
		labels = []string{"Kol", "Grup", tr("Cerita", "Story"), "MP3", "Kat"}
	}
	subtabs(buf, Rect{area.X, area.Y, area.W, 1}, labels, m.kolSub, hits)
	body := Rect{area.X, area.Y + 2, area.W, max(area.H-2, 0)}
	focused := m.curFocus() == FocusList
	switch m.kolSub {
	case kolKoleksi:
		list, detail := m.splitPanes(body, 40)
		if list != nil {
			l := *list
			b := m.b(BColList)
			m.listHeader(buf, l, t("collections"), b.TrackRows(), b.Query, focused, hits)
			rows := browseRows(b, []int{0, 1}, []theme.Tok{theme.Text, theme.Dim})
			drawTable(buf, Rect{l.X, l.Y + 2, l.W, max(l.H-2, 0)}, nil, []Col{col(14, true, 0), rcol(3, false, 1)}, rows, b.Selected, focused, ListColList, hits)
		}
		if detail != nil {
			if list != nil {
				vsep(buf, detail.X-1, *detail)
			}
			m.drawColDetail(buf, *detail, list == nil, hits)
		}
	case kolGrup:
		list, detail := m.splitPanes(body, 36)
		if list != nil {
			l := *list
			b := m.b(BGrpList)
			m.listHeader(buf, l, t("groups"), b.TrackRows(), "", focused, hits)
			rows := browseRows(b, []int{0, 1}, []theme.Tok{theme.Text, theme.Dim})
			drawTable(buf, Rect{l.X, l.Y + 2, l.W, max(l.H-2, 0)}, nil, []Col{col(14, true, 0), rcol(3, false, 1)}, rows, b.Selected, focused, ListGrpList, hits)
		}
		if detail != nil {
			d := *detail
			if list != nil {
				vsep(buf, d.X-1, d)
			}
			b := m.b(BGrpDetail)
			y := d.Y
			if list == nil {
				backLink(buf, d.X+2, y, hits)
				y++
			}
			title := ""
			if g := m.cat.Group(b.View.Slug); g != nil && b.View.Kind == ViewGroup {
				title = g.Title
			}
			put(buf, d.X+2, y, title, bold(theme.Text), max(d.W-4, 0))
			put(buf, d.X+2, y+1, fmt.Sprintf("%d reciter · Enter %s", b.TrackRows(), tr("buka", "open")), fgs(theme.Text2), max(d.W-4, 0))
			y += 3
			m.drawTwoLineList(buf, b, Rect{d.X, y, d.W, max(d.Bottom()-y, 0)}, !focused, ListGrpDetail, hits)
		}
	case kolCerita:
		b := m.b(BStories)
		put(buf, body.X+2, body.Y, tr("Cerita nabi — cuplikan gratis bisa diputar; yang berbayar hanya ditampilkan.",
			"Prophet stories — free previews play; paid ones are listed only."), fgs(theme.Text2), max(body.W-4, 0))
		rows := browseRows(b, []int{0, 1, 2}, []theme.Tok{theme.Text, theme.Acc, theme.Dim})
		markPremium(rows, 1)
		drawTable(buf, Rect{body.X, body.Y + 2, body.W, max(body.H-2, 0)}, nil,
			[]Col{col(18, true, 0), col(14, false, 1), col(14, true, 2)}, rows, b.Selected, true, ListStories, hits)
	case kolMP3:
		m.drawMP3(buf, body, hits)
	default:
		m.drawCatalog(buf, body, hits)
	}
}

func (m *Model) drawColDetail(buf *Buffer, r Rect, solo bool, hits *Hits) {
	b := m.b(BColDetail)
	if b.View.Kind != ViewCollection {
		return
	}
	c := collectionBySlug(m.cat, b.View.Slug)
	if c == nil {
		return
	}
	x0 := r.X + 2
	wmax := max(r.W-4, 0)
	y := r.Y
	if solo {
		backLink(buf, x0, y, hits)
		y++
	}
	fav := m.library.IsFavorite("collection", c.Slug)
	title := c.Title
	if fav {
		title += " " + icon(theme.IconStar)
	}
	put(buf, x0, y, title, bold(theme.Text), wmax)
	sub := c.Subtitle
	if sub == "" {
		sub = c.Description
	}
	put(buf, x0, y+1, fmt.Sprintf("%d %s · %s", c.TrackCount, t("tracks"), sub), fgs(theme.Text2), wmax)
	y += 2
	actionRow(buf, x0, y, r.Right(), []button{
		{icon(theme.IconPlay) + " " + t("play_all"), ActPlayAllBtn, true},
		{icon(theme.IconShuffle) + " " + t("shuffle"), ActShuffleBtn, false},
		{"+ " + tr("Antrean", "Queue"), ActAddAll, false},
		favBtn(fav),
	}, hits)
	y += 2
	tb := Rect{r.X, y, r.W, max(r.Bottom()-y, 0)}
	cols := []Col{rcol(3, false, 0), col(16, true, 0), col(14, true, 1), col(12, false, 2)}
	header := []string{"#", t("name"), t("reciter"), t("status")}
	rows := browseRows(b, []int{0, 1, 2, 3}, []theme.Tok{theme.Dim, theme.Text, theme.Text2, theme.Acc})
	markPremium(rows, 3)
	drawTable(buf, tb, header, cols, rows, b.Selected, m.curFocus() == FocusDetail, ListColDetail, hits)
}
