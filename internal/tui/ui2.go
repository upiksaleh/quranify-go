package tui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rivo/uniseg"

	"github.com/upiksaleh/quranify-go/internal/httpx"
	"github.com/upiksaleh/quranify-go/internal/player"
	"github.com/upiksaleh/quranify-go/internal/quranify"
	"github.com/upiksaleh/quranify-go/internal/rtl"
	"github.com/upiksaleh/quranify-go/internal/theme"
)

// putArabic writes a visual Arabic line; ayah markers are gold.
func putArabic(buf *Buffer, x, y int, line string, st Style, maxw int) {
	if y < buf.Area.Y || y >= buf.Area.Bottom() {
		return
	}
	gold := st.Patch(fgs(theme.Gold))
	cx := x
	end := min(x+maxw, buf.Area.Right())
	g := uniseg.NewGraphemes(line)
	for g.Next() {
		s := g.Str()
		w := displayWidth(s)
		if cx+w > end {
			break
		}
		marker := true
		for _, c := range s {
			if !(c >= 0x0660 && c <= 0x0669) && c != '(' && c != ')' && c != '﴿' && c != '﴾' {
				marker = false
			}
		}
		if w > 0 {
			use := st
			if marker {
				use = gold
			}
			buf.setStringN(cx, y, s, w, use)
		}
		cx += w
	}
}

// wrapPlain wraps Latin text by words.
func wrapPlain(text string, width int) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(text) {
		w := displayWidth(word)
		if line != "" && displayWidth(line)+1+w > width {
			out = append(out, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		if w > width {
			line += truncateEllipsis(word, width)
		} else {
			line += word
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

// readingIsPlaying reports whether the surah being read is playing.
func (m *Model) readingIsPlaying() bool {
	t, ok := m.currentTrack()
	return m.tab != TabReading && ok && t.Surah == m.text.surah
}

// activeAyah is the estimated playing ayah (0-based) or -1.
func (m *Model) activeAyah() int {
	if !m.readingIsPlaying() || m.status == nil || !m.status.HasPos || !m.status.HasDur {
		return -1
	}
	vs, ok := m.verses[m.text.surah]
	if !ok {
		return -1
	}
	return estimateAyah(vs, m.text.surah, m.status.Position, m.status.Duration, true)
}

type textLine struct {
	text   string
	style  Style
	arabic bool
}

type ayahBlock struct {
	idx   int
	lines []textLine
}

func (m *Model) drawNowPlaying(buf *Buffer, area Rect, hits *Hits) {
	dock := m.tab == TabNowPlaying && area.W >= 120
	main := area
	if dock {
		dw := 40
		main = Rect{area.X, area.Y, area.W - dw - 1, area.H}
		d := Rect{area.Right() - dw, area.Y, dw, area.H}
		fill(buf, d, on(theme.Text, theme.Bg1))
		m.drawQueuePanel(buf, d, ListDrawer, false, hits)
	}
	colw := min(max(main.W-4, 0), 100)
	x0 := main.X + max(main.W-colw, 0)/2
	n := m.text.surah
	s := m.cat.Surah(n)
	y := main.Y
	backLink(buf, x0, y, hits)
	type tchip struct {
		label string
		on    bool
		act   Act
	}
	chips := []tchip{
		{"عربي", m.text.showArabic, ActToggleArabic},
		{"ID", m.text.showID, ActToggleID},
		{"EN", m.text.showEN, ActToggleEN},
		{"≈ " + tr("Ikuti", "Follow"), m.text.follow, ActFollow},
	}
	if m.tab == TabReading {
		chips = chips[:3]
	}
	total := 0
	for _, c := range chips {
		total += displayWidth(c.label) + 3
	}
	cx := max(x0+colw-total, 0)
	if cx > x0+16 {
		for _, c := range chips {
			label := c.label
			if label == "عربي" {
				label = rtl.ShapeText(label, m.rtl)
			}
			st := chipStyle()
			if c.on {
				st = activeChip()
			}
			if r, ok := chip(buf, cx, y, label, st, x0+colw+1); ok {
				hits.push(r, Hit{Type: HitAction, Act: c.act})
				cx = r.Right() + 1
			}
		}
	}
	y++
	if s != nil {
		if main.H >= 14 {
			y++
		}
		title := s.Transliteration + " · " + surahMeaning(m.cat, n)
		tw := put(buf, x0, y, title, bold(theme.Text), colw)
		ar := rtl.ShapeText(s.NameArabic, m.rtl)
		aw := displayWidth(ar)
		if tw+aw+3 <= colw {
			put(buf, x0+colw-aw, y, ar, bold(theme.Gold), aw)
		}
		y++
		var meta []string
		if m.readingIsPlaying() {
			if _, _, mt, ok := m.trackTitle(); ok {
				meta = append(meta, mt)
			}
		} else if m.tab != TabReading {
			meta = append(meta, tr("Teks saja (tidak sedang diputar)", "Text only (not playing)"))
		}
		meta = append(meta, fmt.Sprintf("%d %s", s.TotalVerses, t("ayahs")))
		if a := m.activeAyah(); a >= 0 {
			meta = append(meta, fmt.Sprintf("≈ %s %d %s", tr("ayat", "ayah"), a+1, tr("(perkiraan)", "(estimate)")))
		}
		put(buf, x0, y, strings.Join(meta, " · "), fgs(theme.Dim), colw)
		y++
		hline(buf, x0, y, colw, fgs(theme.Border))
		y++
	}
	view := Rect{main.X, y, main.W, max(main.Bottom()-y, 0)}
	hits.push(view, Hit{Type: HitArea, List: ListReading})
	verses, ok := m.verses[n]
	if !ok {
		msg := t("loading")
		if !m.text.loading && m.text.err != "" {
			msg = m.text.err
		}
		put(buf, x0, y, msg, fgs(theme.Dim), colw)
		return
	}
	active := m.activeAyah()
	tw := max(colw-2, 0)
	blocks := make([]ayahBlock, 0, len(verses))
	for i, v := range verses {
		arTok := theme.QuranArabic
		if active == i {
			arTok = theme.Gold
		} else if active >= 0 && i < active {
			arTok = theme.Text2
		}
		var lines []textLine
		if m.text.showArabic {
			for _, l := range rtl.FormatAyah(v.Arabic, v.Ayah, tw, true, m.rtl) {
				lines = append(lines, textLine{l, fgs(arTok), true})
			}
		}
		first := true
		for _, p := range []struct {
			on   bool
			text string
			tok  theme.Tok
		}{{m.text.showID, v.ID, theme.Text2}, {m.text.showEN, v.EN, theme.Dim}} {
			if !p.on || p.text == "" {
				continue
			}
			body := p.text
			if first || !m.text.showArabic {
				body = fmt.Sprintf("%d. %s", v.Ayah, p.text)
			}
			first = false
			for _, l := range wrapPlain(body, tw) {
				lines = append(lines, textLine{l, fgs(p.tok), false})
			}
		}
		if len(lines) == 0 {
			lines = append(lines, textLine{strconv.Itoa(v.Ayah), fgs(theme.Dim), false})
		}
		blocks = append(blocks, ayahBlock{i, lines})
	}
	starts := make([]int, len(blocks))
	acc := 0
	for i, b := range blocks {
		starts[i] = acc
		acc += len(b.lines) + 1
	}
	maxScroll := max(acc-view.H, 0)
	scroll := min(m.text.scroll, maxScroll)
	switch {
	case m.text.follow && active >= 0 && len(starts) > 0:
		scroll = min(max(starts[min(active, len(starts)-1)]-view.H/3, 0), maxScroll)
	case m.text.cursor >= 0 && len(starts) > 0:
		c := min(m.text.cursor, len(starts)-1)
		h := len(blocks[c].lines)
		if starts[c] < scroll || starts[c]+h > scroll+view.H {
			scroll = min(max(starts[c]-2, 0), maxScroll)
		}
	}
	m.text.viewScroll = scroll
	for bi, b := range blocks {
		start := starts[bi]
		h := len(b.lines)
		if start+h <= scroll || start >= scroll+view.H {
			continue
		}
		isActive := active == b.idx
		isCursor := m.text.cursor == b.idx
		top := view.Y + start - scroll
		visTop := max(top, view.Y)
		visBot := min(top+h, view.Bottom())
		rect := Rect{max(x0-1, 0), visTop, colw + 2, max(visBot-visTop, 0)}
		bgst := Style{}
		if isActive {
			fill(buf, rect, bgs(theme.QuranActiveBg))
			bgst = bgs(theme.QuranActiveBg)
		} else if isCursor {
			fill(buf, rect, bgs(theme.Bg2))
			bgst = bgs(theme.Bg2)
		}
		for k, l := range b.lines {
			ly := top + k
			if ly < view.Y || ly >= view.Bottom() {
				continue
			}
			st := l.style.Patch(bgst)
			if l.arabic {
				if isActive {
					st = st.With(ModBold)
				}
				putArabic(buf, x0+1, ly, l.text, st, colw-1)
			} else {
				put(buf, x0+1, ly, l.text, st, colw-1)
			}
			if isActive {
				put(buf, max(x0-1, 0), ly, icon(theme.IconBar), on(theme.Gold, theme.GoldSoft), 1)
			}
		}
		if rect.H > 0 {
			hits.push(rect, Hit{Type: HitRow, List: ListReading, N: b.idx})
		}
	}
}

// ---- queue ----

// drawQueuePanel is the queue drawer, the docked queue and Library › Queue.
func (m *Model) drawQueuePanel(buf *Buffer, r Rect, list ListID, full bool, hits *Hits) {
	x0 := r.X + 2
	w := max(r.W-4, 0)
	y := r.Y
	n := m.queueLen()
	put(buf, x0, y, fmt.Sprintf("%s  %d", tr("Antrean", "Queue"), n), bold(theme.Text), w)
	if list == ListDrawer && m.overlay == OverlayDrawer {
		cl := icon(theme.IconClose) + " q"
		cw := displayWidth(cl)
		cx := max(r.Right()-(cw+2), 0)
		put(buf, cx, y, cl, fgs(theme.Dim), cw)
		hits.push(Rect{cx, y, cw, 1}, Hit{Type: HitAction, Act: ActCloseOverlay})
	}
	y += 2
	mode := m.repeatMode()
	modes := []struct {
		label string
		mode  player.RepeatMode
		act   Act
	}{
		{tr("Beruntun", "Continuous"), player.Continuous, ActModeContinuous},
		{tr("Ulang 1", "Repeat 1"), player.RepeatOne, ActModeRepeatOne},
		{tr("Mati", "Off"), player.PlayOnce, ActModeOff},
	}
	x := x0
	maxX := max(r.Right()-1, 0)
	for _, md := range modes {
		st := chipStyle()
		if mode == md.mode {
			st = activeChip()
		}
		if rect, ok := chip(buf, x, y, md.label, st, maxX); ok {
			hits.push(rect, Hit{Type: HitAction, Act: md.act})
			x = rect.Right() + 1
		}
	}
	if rect, ok := chip(buf, x+1, y, icon(theme.IconShuffle)+" "+t("shuffle"), chipStyle(), maxX); ok {
		hits.push(rect, Hit{Type: HitCtrl, Ctrl: CtrlShuffle})
		x = rect.Right() + 1
	}
	if full {
		if rect, ok := chip(buf, x+1, y, tr("Kosongkan berikutnya", "Clear upcoming"), chipStyle(), maxX); ok {
			hits.push(rect, Hit{Type: HitAction, Act: ActClearQueue})
		}
	}
	y += 2
	if m.ctl == nil || len(m.ctl.Playlist.Tracks) == 0 {
		put(buf, x0, y, tr("Antrean kosong. Tekan a pada surah/koleksi untuk menambah.",
			"Queue is empty. Press a on a surah/collection to add."), fgs(theme.Dim), w)
		return
	}
	cur := m.ctl.Playlist.Index
	area := Rect{r.X, y, r.W, max(r.Bottom()-y, 0)}
	visible := area.H
	sel := min(m.playSel, max(n-1, 0))
	offset := hits.viewOffset(list, sel, n, visible)
	hits.push(area, Hit{Type: HitArea, List: list})
	for k, i := 0, offset; i < n && k < visible; k, i = k+1, i+1 {
		t := m.ctl.Playlist.Tracks[i]
		ly := area.Y + k
		isSel := i == sel
		if isSel {
			tint(buf, Rect{r.X, ly, r.W, 1}, selected())
			put(buf, r.X, ly, icon(theme.IconBar), fgs(theme.Acc), 1)
		}
		mark, mst := strconv.Itoa(i+1), fgs(theme.Dim)
		if i == cur {
			mark, mst = icon(theme.IconNote), bold(theme.Gold)
		}
		put(buf, x0, ly, mark, mst, 3)
		title := t.SurahName
		if t.Surah > 0 {
			title = fmt.Sprintf("%d %s", t.Surah, t.SurahName)
		}
		btnW := 0
		if full || isSel {
			btnW = 8
		}
		tw := max(w-(4+btnW), 0)
		tst := fgs(theme.Text)
		if i == cur {
			tst = bold(theme.Acc)
		}
		used := put(buf, x0+4, ly, title, tst, tw)
		if full {
			put(buf, x0+5+used, ly, t.ReciterName, fgs(theme.Dim), max(tw-(used+1), 0))
		}
		hits.push(Rect{r.X, ly, max(r.W-(btnW+2), 0), 1}, Hit{Type: HitRow, List: list, N: i})
		if btnW > 0 {
			bx := max(r.Right()-(btnW+1), 0)
			up, dn := "↑", "↓"
			if theme.ASCII() {
				up, dn = "^", "v"
			}
			put(buf, bx+1, ly, up, fgs(theme.Text2), 1)
			hits.push(Rect{bx, ly, 3, 1}, Hit{Type: HitQueueUp, N: i})
			put(buf, bx+3, ly, dn, fgs(theme.Text2), 1)
			hits.push(Rect{bx + 3, ly, 2, 1}, Hit{Type: HitQueueDown, N: i})
			put(buf, bx+6, ly, icon(theme.IconClose), fgs(theme.Danger), 1)
			hits.push(Rect{bx + 5, ly, 3, 1}, Hit{Type: HitQueueRemove, N: i})
		}
	}
}

func (m *Model) drawDrawerOverlay(buf *Buffer, full, body Rect, hits *Hits) {
	hits.push(full, Hit{Type: HitAbsorb})
	w := max(min(body.W, 48), min(body.W, 36))
	r := Rect{max(body.Right()-w, 0), body.Y, w, body.H}
	fill(buf, r, on(theme.Text, theme.Bg1))
	if theme.Rich() {
		for y := r.Y; y < r.Bottom(); y++ {
			put(buf, r.X, y, "▏", on(theme.Acc, theme.Bg1), 1)
		}
	}
	hits.push(r, Hit{Type: HitArea, List: ListDrawer})
	m.drawQueuePanel(buf, Rect{r.X + 1, r.Y, max(r.W-1, 0), r.H}, ListDrawer, false, hits)
}

// ---- palette & help ----

func overlayBox(buf *Buffer, full Rect, w, h, y int, hits *Hits) Rect {
	hits.push(full, Hit{Type: HitAbsorb})
	w = min(w, max(full.W-2, 0))
	h = min(h, max(full.H-(y+1), 0))
	r := Rect{full.X + (full.W-w)/2, full.Y + y, w, h}
	fill(buf, r, on(theme.Text, theme.Bg2))
	if theme.Rich() && r.H >= 3 {
		for x := r.X; x < r.Right(); x++ {
			put(buf, x, r.Y, "▔", on(theme.Acc, theme.Bg2), 1)
		}
	}
	hits.push(r, Hit{Type: HitArea, List: ListPalette})
	return r
}

func (m *Model) drawPalette(buf *Buffer, full Rect, hits *Hits) {
	top := 1
	if full.H >= 20 {
		top = 2
	}
	r := overlayBox(buf, full, 84, 22, top, hits)
	x0 := r.X + 2
	w := max(r.W-4, 0)
	y := r.Y + 1
	q := m.palette.query
	shown := q
	pst := on(theme.Text, theme.Bg3).With(ModBold)
	if q == "" {
		shown = tr("Ketik untuk mencari…  > perintah  @ reciter  # surah  : ayat", "Type to search…  > cmd  @ reciter  # surah  : ayah")
		pst = on(theme.Dim, theme.Bg3)
	}
	fill(buf, Rect{x0, y, w, 1}, bgs(theme.Bg3))
	used := put(buf, x0+1, y, icon(theme.IconMore)+" "+shown, pst, max(w-2, 0))
	if q != "" {
		put(buf, x0+1+used, y, "▏", on(theme.Acc, theme.Bg3), 1)
	}
	items := m.paletteItems(q)
	area := Rect{r.X, y + 2, r.W, max(r.Bottom()-(y+2), 0)}
	visible := area.H
	sel := min(m.palette.selected, max(len(items)-1, 0))
	offset := hits.viewOffset(ListPalette, sel, len(items), visible)
	if len(items) == 0 {
		put(buf, x0, area.Y, tr("Tidak ada hasil.", "No results."), on(theme.Dim, theme.Bg2), w)
	}
	for k, i := 0, offset; i < len(items) && k < visible; k, i = k+1, i+1 {
		it := items[i]
		ly := area.Y + k
		line := Rect{r.X + 1, ly, max(r.W-2, 0), 1}
		isSel := i == sel
		bgt := theme.Bg2
		if isSel {
			bgt = theme.Sel
			fill(buf, line, bgs(theme.Sel))
		}
		put(buf, x0, ly, padTo(it.group, 12), on(theme.Dim, bgt), 12)
		hw := displayWidth(it.hint)
		lw := max(w-(14+hw+2), 0)
		lst := on(theme.Text, bgt)
		if isSel {
			lst = lst.With(ModBold)
		}
		put(buf, x0+13, ly, it.label, lst, lw)
		if hw > 0 && hw < w/2 {
			ht := theme.Dim
			if it.group == "Surah" {
				ht = theme.Gold
			}
			put(buf, x0+w-hw, ly, it.hint, on(ht, bgt), hw)
		}
		hits.push(line, Hit{Type: HitRow, List: ListPalette, N: i})
	}
}

type styledText struct {
	text  string
	style Style
}

func (m *Model) drawHelp(buf *Buffer, full Rect, hits *Hits) {
	groups := fullHelp()
	r := overlayBox(buf, full, 100, max(full.H-2, 0), 1, hits)
	two := r.W >= 90
	colw := max(r.W-4, 0)
	if two {
		colw = (r.W - 6) / 2
	}
	var lines [][]styledText
	osLabel := tr("mati", "off")
	if m.mediaWant {
		osLabel = m.mediaStatus.Label(isID())
	}
	termLabel := tr("tidak tersedia di terminal ini", "not available in this terminal")
	if m.kbMedia {
		termLabel = tr("protokol kitty aktif", "kitty protocol on")
	}
	th := theme.Current()
	for _, kv := range [][2]string{
		{tr("Media OS", "OS media"), osLabel},
		{tr("Media terminal", "Terminal media"), termLabel},
		{tr("Tema", "Theme"), fmt.Sprintf("%s %s · %s · Ctrl+T", th.Name, th.Kind.Icon(), theme.CurrentProfile().Label())},
	} {
		lines = append(lines, []styledText{{padTo(kv[0], 18), on(theme.Dim, theme.Bg2)}, {kv[1], on(theme.Dim, theme.Bg2)}})
	}
	lines = append(lines, nil)
	for _, g := range groups {
		lines = append(lines, []styledText{{g.Title, on(theme.Gold, theme.Bg2).With(ModBold)}})
		for _, k := range g.Keys {
			lines = append(lines, []styledText{{padTo(k.Key, 18), on(theme.Acc, theme.Bg2)}, {k.Action, on(theme.Text2, theme.Bg2)}})
		}
		lines = append(lines, nil)
	}
	put(buf, r.X+2, r.Y+1, tr("Pintasan tombol — Esc untuk menutup", "Keyboard shortcuts — Esc to close"),
		on(theme.Text, theme.Bg2).With(ModBold), max(r.W-4, 0))
	bodyH := max(r.H-3, 0)
	cols := [][][]styledText{lines}
	if two {
		perCol := max((len(lines)+1)/2, min(bodyH, len(lines)))
		split := min(perCol, len(lines))
		cut := split
		for cut > 0 && cut < len(lines) && len(lines[cut-1]) != 0 {
			cut--
		}
		if cut == 0 {
			cut = split
		}
		cols = [][][]styledText{lines[:cut], lines[cut:]}
	}
	scroll := m.helpScroll
	for ci, c := range cols {
		x := r.X + 2 + ci*(colw+2)
		for k := 0; k < bodyH && scroll+k < len(c); k++ {
			y := r.Y + 3 + k
			cx := x
			for _, p := range c[scroll+k] {
				cx += put(buf, cx, y, p.text, p.style, max(x+colw-cx, 0))
			}
		}
	}
}

// ---- library ----

func (m *Model) drawPustaka(buf *Buffer, area Rect, hits *Hits) {
	dl := len(m.queue.items)
	dlLabel := tr("Unduhan", "Downloads")
	if dl > 0 {
		dlLabel = fmt.Sprintf("%s %d", dlLabel, dl)
	}
	labels := []string{tr("Favorit & Riwayat", "Favorites & History"), fmt.Sprintf("%s %d", tr("Antrean", "Queue"), m.queueLen()), dlLabel}
	if area.W < 60 {
		labels = []string{tr("Favorit", "Favs"), tr("Antrean", "Queue"), tr("Unduhan", "DL")}
	}
	subtabs(buf, Rect{area.X, area.Y, area.W, 1}, labels, m.pusSub, hits)
	body := Rect{area.X, area.Y + 2, area.W, max(area.H-2, 0)}
	switch m.pusSub {
	case pusLibrary:
		b := m.b(BLibrary)
		rows := browseRows(b, []int{0, 1}, []theme.Tok{theme.Text, theme.Dim})
		if b.TrackRows() == 0 {
			put(buf, body.X+2, body.Y, tr("Belum ada favorit. Tekan f pada reciter/surah/koleksi untuk menandai ★.",
				"No favorites yet. Press f on a reciter/surah/collection to star it."), fgs(theme.Dim), max(body.W-4, 0))
		}
		drawTable(buf, Rect{body.X, body.Y + 1, body.W, max(body.H-1, 0)}, nil,
			[]Col{col(20, true, 0), col(10, false, 1)}, rows, b.Selected, true, ListLibrary, hits)
	case pusQueue:
		m.drawQueuePanel(buf, body, ListPlayQueue, true, hits)
	default:
		m.drawDownloads(buf, body, hits)
	}
}

func (m *Model) dlPending(status string) bool {
	return status == tr("antre", "queued") || status == tr("mengunduh", "downloading")
}

func (m *Model) drawDownloads(buf *Buffer, r Rect, hits *Hits) {
	q := &m.queue
	x0 := r.X + 2
	w := max(r.W-4, 0)
	done := 0
	var bytes int64
	for _, it := range q.items {
		if !m.dlPending(it.Status) {
			done++
		}
		bytes += it.Bytes
	}
	total := len(q.items)
	ratio := 0.0
	if total > 0 {
		ratio = float64(done) / float64(total)
	}
	running := ""
	if q.running {
		running = tr(" · berjalan (x berhenti)", " · running (x to stop)")
	}
	info := fmt.Sprintf("%d/%d %s · %s%s", done, total, tr("berkas", "files"), httpx.FormatBytes(bytes), running)
	iw := put(buf, x0, r.Y, info, fgs(theme.Text2), w)
	barW := min(max(w-(iw+2), 0), 40)
	if barW >= 6 {
		filled := int(math.Round(float64(barW) * ratio))
		onCh, offCh := "━", "─"
		if theme.ASCII() {
			onCh, offCh = "#", "-"
		}
		bx := x0 + iw + 2
		for i := 0; i < barW; i++ {
			if i < filled {
				put(buf, bx+i, r.Y, onCh, fgs(theme.Acc), 1)
			} else {
				put(buf, bx+i, r.Y, offCh, fgs(theme.Border), 1)
			}
		}
	}
	dest := fmt.Sprintf("MP3Quran → %s  ·  %s", filepath.Join(m.settings.OutPath(), "audio"),
		tr("quranify.pro hanya diputar (stream), tidak diunduh", "quranify.pro is stream-only, never downloaded"))
	put(buf, x0, r.Y+1, dest, fgs(theme.Dim), w)
	tb := Rect{r.X, r.Y + 3, r.W, max(r.H-3, 0)}
	if len(q.items) == 0 {
		put(buf, x0, tb.Y, tr("Belum ada unduhan. Koleksi › MP3Quran: pilih qari lalu d.",
			"No downloads. Collections › MP3Quran: pick a reciter, then d."), fgs(theme.Dim), w)
		return
	}
	cols := []Col{col(20, true, 0), col(10, false, 1), rcol(9, false, 2), rcol(4, false, 1)}
	rows := make([]TRow, len(q.items))
	failed := tr("gagal", "failed")
	stopped := tr("dihentikan", "stopped")
	for i, it := range q.items {
		pct := ""
		if it.Expected > 0 {
			pct = fmt.Sprintf("%d%%", min(it.Bytes*100/it.Expected, 100))
		}
		stok := theme.Acc
		switch {
		case it.Status == tr("antre", "queued"):
			stok = theme.Dim
		case strings.HasPrefix(it.Status, failed) || it.Status == stopped:
			stok = theme.Danger
		}
		rows[i] = TRow{Cells: []TCell{
			tc(it.Name, fgs(theme.Text)),
			tc(it.Status, fgs(stok)),
			tc(httpx.FormatBytes(it.Bytes), fgs(theme.Text2)),
			tc(pct, fgs(theme.Dim)),
		}}
	}
	header := []string{tr("Berkas", "File"), t("status"), tr("Ukuran", "Size"), "%"}
	drawTable(buf, tb, header, cols, rows, q.selected, true, ListDownloads, hits)
}

// ---- settings ----

func settingLabel(key string) (string, string) {
	switch key {
	case "ui_lang":
		return tr("Bahasa antarmuka", "Interface language"), "id / en"
	case "theme":
		return tr("Tema", "Theme"), tr("Enter: pilih dengan pratinjau · Ctrl+T", "Enter: pick with preview · Ctrl+T")
	case "theme_auto":
		return tr("Ikuti terang/gelap terminal", "Follow terminal light/dark"), tr("saat start: Fajar / Malam Madinah", "at start: Fajar / Malam Madinah")
	case "mouse":
		return tr("Tetikus", "Mouse"), tr("mati: seleksi teks terminal biasa", "off: plain terminal selection")
	case "media_controls":
		return tr("Kontrol media OS", "OS media controls"), tr("tombol media, Pusat Kontrol, AirPods", "media keys, Control Center, AirPods")
	case "rtl_mode":
		return tr("Teks Arab (RTL)", "Arabic text (RTL)"), ""
	case "arabic_script":
		return tr("Naskah", "Script"), "simple / simple-clean / uthmani"
	case "show_harakat":
		return tr("Harakat", "Diacritics"), ""
	case "ayah_marker":
		return tr("Penanda ayat", "Ayah marker"), "paren (١) / ornament ﴿١﴾"
	case "lang":
		return tr("Bahasa nama qari", "Reciter name language"), "eng / ar"
	case "out_dir":
		return tr("Folder unduhan", "Download folder"), "MP3Quran / Tanzil"
	case "workers":
		return tr("Unduhan paralel", "Parallel downloads"), "1–16"
	}
	return tr("Minimal ruang bebas (GB)", "Min free space (GB)"), ""
}

func (m *Model) rtlModeLabel() string {
	switch m.rtlMode() {
	case rtl.Shape:
		return tr("Bentuk (bawaan)", "Shape (default)")
	case rtl.Off:
		return tr("Mati — terminal RTL asli", "Off — native RTL terminal")
	}
	native, why := rtl.TerminalBidi(os.Getenv)
	how := tr("dibentuk", "shaped")
	if native {
		how = tr("bidi terminal", "terminal bidi")
	}
	return fmt.Sprintf("%s — %s: %s", tr("Otomatis", "Auto"), why, how)
}

func (m *Model) drawSettings(buf *Buffer, area Rect, hits *Hits) {
	type sline struct {
		idx  int // -1 for titles and blanks
		text string
	}
	groups := []struct {
		title    string
		from, to int
	}{
		{tr("Tampilan", "Display"), 0, 5},
		{tr("Teks Arab", "Arabic text"), 5, 9},
		{tr("Unduhan MP3Quran", "MP3Quran downloads"), 9, len(settingKeys)},
	}
	var lines []sline
	for _, g := range groups {
		if len(lines) > 0 {
			lines = append(lines, sline{-1, ""})
		}
		lines = append(lines, sline{-1, g.title})
		for i := g.from; i < g.to; i++ {
			lines = append(lines, sline{i, ""})
		}
	}
	lines = append(lines, sline{-1, ""})
	lines = append(lines, sline{-1, fmt.Sprintf("%s: %s · Enter %s · %s", tr("Warna", "Colors"), theme.CurrentProfile().Label(),
		tr("ubah", "change"), tr("disimpan otomatis", "saved automatically"))})
	x0 := area.X + 2
	w := max(area.W-4, 0)
	lw := min(max(w/3, 14), 26)
	visible := area.H
	selLine := 0
	for i, l := range lines {
		if l.idx == m.settingsSel {
			selLine = i
			break
		}
	}
	offset := hits.viewOffset(ListSettings, selLine, len(lines), visible)
	hits.push(area, Hit{Type: HitArea, List: ListSettings})
	for k := offset; k < len(lines) && k < offset+visible; k++ {
		l := lines[k]
		y := area.Y + k - offset
		switch {
		case l.idx < 0 && l.text == "":
		case l.idx < 0 && k+1 == len(lines):
			put(buf, x0, y, l.text, fgs(theme.Dim), w)
		case l.idx < 0:
			put(buf, x0, y, l.text, bold(theme.Gold), w)
		default:
			i := l.idx
			line := Rect{area.X, y, area.W, 1}
			sel := i == m.settingsSel
			if sel {
				tint(buf, line, selected())
				put(buf, area.X, y, icon(theme.IconBar), fgs(theme.Acc), 1)
			}
			key := settingKeys[i]
			label, desc := settingLabel(key)
			lst := fgs(theme.Text)
			if sel {
				lst = bold(theme.Text)
			}
			put(buf, x0, y, padTo(label, lw), lst, lw)
			value := m.settingValue(i)
			if key == "rtl_mode" {
				value = m.rtlModeLabel()
			}
			vw := put(buf, x0+lw+1, y, value, fgs(theme.Acc), max(w-(lw+1), 0))
			dx := x0 + lw + 3 + vw
			if desc != "" && dx+8 < x0+w {
				put(buf, dx, y, desc, fgs(theme.Dim), x0+w-dx)
			}
			hits.push(line, Hit{Type: HitRow, List: ListSettings, N: i})
		}
	}
}

// ---- MP3Quran ----

func (m *Model) drawMP3(buf *Buffer, area Rect, hits *Hits) {
	list, detail := m.splitPanes(area, 44)
	focused := m.curFocus() == FocusList
	if m.mp3 == nil {
		msg := m.mp3Status
		if msg == "" {
			msg = t("loading")
		}
		put(buf, area.X+2, area.Y, msg, fgs(theme.Dim), max(area.W-4, 0))
		return
	}
	if list != nil {
		l := *list
		qs := m.qariList()
		m.listHeader(buf, l, "MP3Quran", len(qs), m.qari.query, focused, hits)
		info := []string{fmt.Sprintf("l %s: %s", tr("lengkap", "complete"), onOff(m.qari.completeOnly))}
		if len(m.qari.marked) > 0 {
			info = append(info, fmt.Sprintf("%d %s · d %s", len(m.qari.marked), t("selected"), tr("unduh", "download")))
		}
		put(buf, l.X+1, l.Y+1, strings.Join(info, " · "), fgs(theme.Dim), max(l.W-2, 0))
		cols := []Col{col(1, false, 0), col(16, true, 0), rcol(2, false, 2), col(3, false, 1)}
		rows := make([]TRow, len(qs))
		for i, r := range qs {
			mark := " "
			if m.qari.marked[r.ID] {
				mark = icon(theme.IconDot)
			}
			full := ""
			if r.HasComplete() {
				full = "114"
			}
			rows[i] = TRow{Cells: []TCell{
				tc(mark, fgs(theme.Gold)),
				tc(r.DisplayName(), fgs(theme.Text)),
				tc(strconv.Itoa(len(r.Moshafs)), fgs(theme.Dim)),
				tc(full, fgs(theme.Acc)),
			}}
		}
		drawTable(buf, Rect{l.X, l.Y + 2, l.W, max(l.H-2, 0)}, nil, cols, rows, m.qari.selected, focused, ListQari, hits)
	}
	if detail == nil {
		return
	}
	d := *detail
	if list != nil {
		vsep(buf, d.X-1, d)
	}
	x0 := d.X + 2
	w := max(d.W-4, 0)
	y := d.Y
	if list == nil {
		backLink(buf, x0, y, hits)
		y++
	}
	mo := m.surahMoshaf()
	rec := m.surahReciter()
	if rec == nil {
		put(buf, x0, y, tr("Pilih qari (Enter) untuk melihat surah.", "Pick a reciter (Enter) to see surahs."), fgs(theme.Dim), w)
		return
	}
	put(buf, x0, y, rec.DisplayName(), bold(theme.Text), w)
	if mo != nil {
		put(buf, x0, y+1, fmt.Sprintf("%s · %d surah · m %s", mo.Name, mo.SurahCount, tr("ganti mushaf", "switch moshaf")), fgs(theme.Text2), w)
	}
	y += 2
	marked := len(m.surah.marked)
	down := "↓"
	if theme.ASCII() {
		down = "v"
	}
	actionRow(buf, x0, y, d.Right(), []button{
		{icon(theme.IconPlay) + " " + tr("Putar", "Play"), ActPlayAllBtn, true},
		{down + " " + tr("Unduh", "Download"), ActDownload, false},
	}, hits)
	if marked > 0 {
		put(buf, x0+26, y, fmt.Sprintf("%d %s", marked, t("selected")), fgs(theme.Gold), max(w-26, 0))
	}
	y += 2
	cols := []Col{col(1, false, 0), rcol(3, false, 0), col(12, true, 0), col(12, true, 2), rcol(4, false, 1), col(1, false, 1), col(8, false, 3)}
	rows := make([]TRow, len(m.cat.Surahs))
	for i, s := range m.cat.Surahs {
		av, at := "", theme.Dim
		if mo != nil {
			if mo.Has(s.ID) {
				av, at = icon(theme.IconDone), theme.Acc
			} else {
				av = "·"
			}
		}
		mark := " "
		if m.surah.marked[s.ID] {
			mark = icon(theme.IconDot)
		}
		rows[i] = TRow{Cells: []TCell{
			tc(mark, fgs(theme.Gold)),
			tc(strconv.Itoa(s.ID), fgs(theme.Dim)),
			tc(s.Transliteration, fgs(theme.Text)),
			tc(surahMeaning(m.cat, s.ID), fgs(theme.Text2)),
			tc(strconv.Itoa(s.TotalVerses), fgs(theme.Dim)),
			tc(av, fgs(at)),
			tc(rtl.ShapeText(s.NameArabic, m.rtl), fgs(theme.Gold)),
		}}
	}
	header := []string{"", "#", t("latin"), t("meaning"), t("ayahs"), "", t("arabic")}
	drawTable(buf, Rect{d.X, y, d.W, max(d.Bottom()-y, 0)}, header, cols, rows, m.surah.selected, !focused, ListQariSurah, hits)
}

// ---- catalog ----

func (m *Model) drawCatalog(buf *Buffer, area Rect, hits *Hits) {
	x := area.X + 1
	for i, typ := range catalogTypes {
		st := chipStyle()
		if i == m.catalogType {
			st = activeChip()
		}
		r, ok := chip(buf, x, area.Y, typ, st, area.Right())
		if !ok {
			break
		}
		hits.push(r, Hit{Type: HitFilter, N: i})
		x = r.Right() + 1
	}
	put(buf, area.X+2, area.Y+1, tr("{ } ganti jenis · Enter buka · data katalog publik", "{ } switch type · Enter open · public catalog data"),
		fgs(theme.Dim), max(area.W-4, 0))
	cols := []Col{col(4, false, 1), col(16, true, 0), col(6, false, 2), col(6, false, 3), col(10, true, 4)}
	toks := []theme.Tok{theme.Dim, theme.Text, theme.Text2, theme.Acc, theme.Dim}
	src := m.catalogRows()
	rows := make([]TRow, len(src))
	for i, r := range src {
		cells := make([]TCell, len(r))
		for k, c := range r {
			cells[k] = tc(c, fgs(toks[min(k, 4)]))
		}
		rows[i] = TRow{Cells: cells}
	}
	header := []string{"ID", t("name"), "", "", ""}
	drawTable(buf, Rect{area.X, area.Y + 3, area.W, max(area.H-3, 0)}, header, cols, rows, m.catalogSel, true, ListCatalog, hits)
}

func accessDebug(a quranify.AccessKind) string {
	switch a {
	case quranify.AccessStream:
		return "Stream"
	case quranify.AccessCollection:
		return "StreamCollection"
	}
	return "NoAudio"
}

func (m *Model) catalogRows() [][]string {
	cat := m.cat
	var out [][]string
	switch catalogTypes[m.catalogType] {
	case "reciters":
		for i := range cat.Reciters {
			r := &cat.Reciters[i]
			out = append(out, []string{strconv.FormatInt(r.ID, 10), r.Name, r.CountryCode, accessDebug(r.AccessKind()), r.Slug})
		}
	case "collections":
		for _, c := range cat.SurahCollections {
			out = append(out, []string{c.Slug, c.Title, strconv.Itoa(c.TrackCount), strconv.FormatBool(c.IsSpecial), c.Page})
		}
	case "reciter-collections":
		for _, g := range cat.ReciterCollections {
			out = append(out, []string{g.Slug, g.Title, strconv.Itoa(len(g.ReciterIDs)), "", g.Page})
		}
	case "stories":
		for i := range cat.AudioStories {
			s := &cat.AudioStories[i]
			st := "gated"
			if s.IsFreePreview() {
				st = "free preview"
			}
			d := []rune(s.Description)
			out = append(out, []string{strconv.FormatInt(s.ID, 10), s.Title, st, strconv.Itoa(len(s.Languages)), string(d[:min(60, len(d))])})
		}
	case "surahs":
		for _, s := range cat.Surahs {
			out = append(out, []string{strconv.Itoa(s.ID), s.Transliteration, rtl.ShapeText(s.NameArabic, m.rtl), strconv.Itoa(s.TotalVerses), s.Translation})
		}
	default:
		for _, l := range cat.SiteLanguages {
			out = append(out, []string{l.Code, l.Name, rtl.ShapeText(l.Native, m.rtl), l.Dir, l.URL})
		}
	}
	return out
}

// ---- Settings › Theme ----

func (m *Model) drawThemePicker(buf *Buffer, full Rect, hits *Hits) {
	themes := m.themes.Themes
	h := max(len(themes)+8, 18)
	top := 1
	if full.H >= h+4 {
		top = 2
	}
	r := overlayBox(buf, full, 88, h, top, hits)
	hits.push(r, Hit{Type: HitArea, List: ListThemes})
	sel := 0
	if m.themePick != nil {
		sel = m.themePick.sel
	}
	cur := theme.Current()
	mark := "◐"
	if theme.ASCII() {
		mark = "*"
	}
	put(buf, r.X+2, r.Y+1, mark+" "+tr("Tema", "Theme"), on(theme.Gold, theme.Bg2).With(ModBold), 20)
	note := tr("pratinjau langsung", "live preview")
	nw := displayWidth(note)
	if r.W > nw+24 {
		put(buf, r.Right()-nw-2, r.Y+1, note, on(theme.Dim, theme.Bg2), nw)
	}
	two := r.W >= 70
	lw := max(r.W-4, 0)
	if two {
		lw = min(38, lw)
	}
	x0 := r.X + 2
	topY := r.Y + 3
	bodyH := max(r.H-6, 0)
	scroll := max(sel-max(bodyH-1, 0), 0)
	block := "█"
	if theme.ASCII() {
		block = "#"
	}
	for i := scroll; i < len(themes); i++ {
		th := themes[i]
		y := topY + i - scroll
		if y >= topY+bodyH {
			break
		}
		isSel := i == sel
		bgt := theme.Bg2
		if isSel {
			bgt = theme.Sel
		}
		line := Rect{x0, y, lw, 1}
		if isSel {
			tint(buf, line, selected())
			put(buf, x0, y, "▌", on(theme.BorderFocus, bgt), 1)
		}
		x := x0 + 2
		for _, tok := range []theme.Tok{theme.Bg0, theme.Bg2, theme.Acc, theme.Gold, theme.Text} {
			put(buf, x, y, block, Style{FG: th.Get(tok).Color(theme.CurrentProfile())}, 1)
			x++
		}
		saved := m.settings.Theme == th.ID
		name := th.Name
		if th.IsCustom() {
			name += tr(" ·kustom", " ·custom")
		}
		if len(m.themes.WarningsFor(th)) > 0 {
			name += " ⚠"
		}
		nst := on(theme.Text2, theme.Bg2)
		tst := on(theme.Dim, theme.Bg2)
		if isSel {
			nst, tst = selected(), selected()
		}
		tag := th.Kind.Icon() + " " + th.Kind.Label()
		if saved {
			tag = "✓ " + tag
		}
		tw := displayWidth(tag)
		put(buf, x+1, y, name, nst, max(lw-(x-x0+2+tw), 0))
		put(buf, x0+lw-tw, y, tag, tst, tw)
		hits.push(line, Hit{Type: HitRow, List: ListThemes, N: i})
	}
	if two {
		rx := x0 + lw + 3
		rw := max(r.Right()-(rx+2), 0)
		bar := "│"
		if theme.ASCII() {
			bar = "|"
		}
		for y := topY; y < topY+bodyH; y++ {
			put(buf, rx-2, y, bar, on(theme.Border, theme.Bg2), 1)
		}
		th := cur
		if sel < len(themes) {
			th = themes[sel]
		}
		y := topY
		nm := put(buf, rx, y, th.Name, on(theme.Text, theme.Bg2).With(ModBold), rw)
		origin := fmt.Sprintf("· %s · %s", th.Kind.Label(), tr("bawaan", "built-in"))
		if th.IsCustom() && th.Extends != "" {
			origin = fmt.Sprintf("· %s · %s %s", th.Kind.Label(), tr("mewarisi", "extends"), th.Extends)
		}
		put(buf, rx+nm+1, y, origin, on(theme.Dim, theme.Bg2), max(rw-(nm+1), 0))
		y += 2
		for i, l := range wrapPlain(th.Describe(), rw) {
			if i >= 2 {
				break
			}
			put(buf, rx, y, l, on(theme.Text2, theme.Bg2), rw)
			y++
		}
		y++
		bg := th.Get(theme.Bg0).RGB
		for _, row := range []struct {
			label string
			tok   theme.Tok
		}{
			{tr("Teks", "Text"), theme.Text}, {tr("Teks 2", "Text 2"), theme.Text2}, {tr("Redup", "Dim"), theme.Dim},
			{tr("Aksen", "Accent"), theme.Acc}, {tr("Emas", "Gold"), theme.Gold},
		} {
			if y >= topY+bodyH {
				break
			}
			c := theme.Contrast(th.Get(row.tok).RGB, bg)
			grade := "<AA"
			if c >= 7 {
				grade = "AAA"
			} else if c >= 4.5 {
				grade = "AA"
			}
			sw := "██"
			if theme.ASCII() {
				sw = "##"
			}
			put(buf, rx, y, sw, on(row.tok, theme.Bg2), 2)
			put(buf, rx+3, y, row.label, on(row.tok, theme.Bg2), 9)
			put(buf, rx+13, y, fmt.Sprintf("%.1f:1 %s", c, grade), on(theme.Dim, theme.Bg2), max(rw-13, 0))
			y++
		}
		y++
		if y < topY+bodyH {
			put(buf, rx, y, tr("Ikuti terang/gelap terminal", "Follow terminal light/dark")+": "+onOff(m.settings.ThemeAuto), on(theme.Text2, theme.Bg2), rw)
			y++
		}
		if y < topY+bodyH {
			put(buf, rx, y, tr("Mode warna", "Colors")+": "+theme.CurrentProfile().Label(), on(theme.Dim, theme.Bg2), rw)
			y++
		}
		if theme.CurrentProfile() == theme.Mono && y < topY+bodyH {
			put(buf, rx, y, tr("NO_COLOR aktif — tema tidak dipakai", "NO_COLOR set — themes have no effect"), on(theme.Warn, theme.Bg2), rw)
			y++
		}
		for i, wmsg := range m.themes.WarningsFor(th) {
			if i >= 2 || y >= topY+bodyH {
				break
			}
			short := wmsg
			if k := strings.LastIndex(wmsg, ": "); k >= 0 {
				short = wmsg[k+2:]
			}
			put(buf, rx, y, "⚠ "+short, on(theme.Warn, theme.Bg2), rw)
			y++
		}
	}
	fy := max(r.Bottom()-2, 0)
	put(buf, x0, fy, fmt.Sprintf("+ %s: %s/<%s>.toml", tr("kustom", "custom"), m.themesDir(), tr("nama", "name")), on(theme.Dim, theme.Bg2), max(r.W-4, 0))
}
