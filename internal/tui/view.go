package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ohp1x/saleh-cli/internal/i18n"
	"github.com/ohp1x/saleh-cli/internal/theme"
)

type hitKind int

const (
	hSection hitKind = iota
	hSubtab
	hRow
	hAction
	hProgress
	hVolume
	hClose
)

// List ids used by hits beyond the browse lists.
const (
	listQari = 20 + iota
	listMP3Surah
	listCatalog
	listQueue
	listDownloads
	listSettings
	listDrawer
	listPalette
	listTheme
	listAmbient
	listCatTypes
	listHelp
	listReading
)

// Button actions.
const (
	btnPlay = iota
	btnPrev
	btnNext
	btnStop
	btnRepeat
	btnShuffle
	btnMute
	btnAmbient
	btnSpeed
	btnSleep
	btnNowPlaying
	btnDrawer
	btnRead
	btnListen
	btnFilterAll
	btnFilterGroup
	btnFilterCountry
	btnFilterRiwayah
	btnHelp
	btnPalette
	btnMoshaf
	btnComplete
	btnPlayAll
	btnShufflePlay
	btnAddAll
	btnFavorite
	btnDisplay
	btnFollow
	btnRetry
	btnDownload
)

type hitKey struct {
	kind hitKind
	list int
	idx  int
}

type hit struct {
	r   Rect
	key hitKey
}

func (m *Model) addHit(r Rect, kind hitKind, list, idx int) {
	m.hits = append(m.hits, hit{r, hitKey{kind, list, idx}})
}

func base() Sty { return on(theme.Text, theme.Bg0) }

func panel() Sty { return on(theme.Text, theme.Bg1) }

// View renders the screen.
func (m *Model) View() string {
	if m.quitting {
		return ""
	}
	m.hits = m.hits[:0]
	if m.w == 0 || m.h == 0 {
		return ""
	}
	c := NewCanvas(m.w, m.h, base())
	if tooSmall(m.w, m.h) {
		msg := t("tui.tooSmall", MinCols, MinRows)
		lines := wrapWords(msg, max(m.w-2, 1))
		y := max((m.h-len(lines))/2, 0)
		for i, l := range lines {
			c.Put(max((m.w-width(l))/2, 0), y+i, l, fg(theme.Warn).bold(), m.w)
		}
		return c.Render()
	}
	ch := chrome(m.w, m.h)
	y := 0
	m.drawTop(c, Rect{0, y, m.w, ch.Top})
	y += ch.Top
	body := Rect{0, y, m.w, ch.Body(m.h)}
	m.drawBody(c, body)
	y += body.H
	m.drawPlayer(c, Rect{0, y, m.w, ch.Player})
	y += ch.Player
	if ch.Nav > 0 {
		m.drawNav(c, Rect{0, y, m.w, 1})
		y++
	}
	if ch.Hint > 0 {
		m.drawHint(c, Rect{0, y, m.w, 1})
	} else if m.input != nil {
		m.drawHint(c, Rect{0, body.Bottom() - 1, m.w, 1})
	}
	switch m.overlay {
	case OverlayDrawer:
		m.drawDrawer(c, body)
	case OverlayPalette:
		m.drawPalette(c)
	case OverlayHelp:
		m.drawHelp(c)
	case OverlayTheme:
		m.drawThemePicker(c)
	case OverlayAmbient:
		m.drawAmbient(c)
	}
	return c.Render()
}

func spinner() string {
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	if theme.ASCII() {
		frames = []string{"|", "/", "-", "\\"}
	}
	return frames[int(time.Now().UnixMilli()/120)%len(frames)]
}

func glyphPlay() string { return theme.Glyph(theme.IconPlay) }

func (m *Model) drawTop(c *Canvas, r Rect) {
	bar := on(theme.Text, theme.Bg1)
	c.Fill(r, bar)
	x := r.X + 1
	x += c.Put(x, r.Y, "saleh", on(theme.Acc, theme.Bg1).bold(), 6) + 1
	right := ""
	switch {
	case m.catLoading:
		right = spinner() + " " + t("tui.loadingCatalog")
	case m.catErr != "":
		right = t("tui.catalogError")
	case m.catStale:
		right = theme.Glyph(theme.IconOffline) + " " + t("tui.offlineData")
	}
	langTag := strings.ToUpper(string(i18n.Current()))
	rw := width(langTag) + 1
	c.Put(r.Right()-rw, r.Y, langTag, on(theme.Dim, theme.Bg1), rw)
	if right != "" {
		rw += width(right) + 2
		c.Put(r.Right()-rw, r.Y, right, on(theme.Warn, theme.Bg1), width(right))
	}
	avail := r.Right() - rw - x - 1
	if m.w >= wideCols {
		for _, s := range sections {
			label := fmt.Sprintf(" %d %s ", int(s)+1, s.Label())
			if width(label) > avail {
				break
			}
			sty := on(theme.Text2, theme.Bg1)
			if s == m.sec {
				sty = activeChip()
			}
			w := c.Put(x, r.Y, label, sty, avail)
			m.addHit(Rect{x, r.Y, w, 1}, hSection, 0, int(s))
			x += w + 1
			avail -= w + 1
		}
		if m.sec.isReader() && avail > 4 {
			label := " " + m.sec.Label() + " "
			c.Put(x, r.Y, label, activeChip(), avail)
		}
		return
	}
	c.Put(x, r.Y, m.crumb(), on(theme.Text2, theme.Bg1), avail)
}

// crumb describes where the user is.
func (m *Model) crumb() string {
	if id, ok := m.activeBrowse(); ok {
		if cr := m.b(id).Crumb; cr != "" && id != BHome {
			return cr
		}
	}
	return m.sec.Label()
}

func (m *Model) drawNav(c *Canvas, r Rect) {
	c.Fill(r, on(theme.Text2, theme.Bg1))
	n := len(sections)
	cell := r.W / n
	for i, s := range sections {
		label := s.Label()
		if width(label)+4 > cell {
			label = s.Short()
		}
		label = fmt.Sprintf("%d %s", i+1, label)
		x := r.X + i*cell
		sty := on(theme.Text2, theme.Bg1)
		if s == m.sec {
			sty = activeChip()
			c.Fill(Rect{x, r.Y, cell, 1}, sty)
		}
		lw := min(width(label), cell)
		c.Put(x+(cell-lw)/2, r.Y, label, sty, cell)
		m.addHit(Rect{x, r.Y, cell, 1}, hSection, 0, int(s))
	}
}

func (m *Model) drawHint(c *Canvas, r Rect) {
	c.Fill(r, base())
	if in := m.input; in != nil {
		prompt := in.prompt + ": "
		x := r.X + 1
		x += c.Put(x, r.Y, prompt, fg(theme.Acc).bold(), r.W-2)
		cursor := "▏"
		if theme.ASCII() {
			cursor = "_"
		}
		c.Put(x, r.Y, in.buffer+cursor, fg(theme.Text), r.Right()-x-1)
		return
	}
	if msg := m.activeToast(); msg != "" {
		c.Put(r.X+1, r.Y, msg, fg(theme.Info), r.W-2)
		return
	}
	x := r.X + 1
	for _, hnt := range fitHints(m.hints(), r.W-2) {
		x += c.Put(x, r.Y, hnt.Key, fg(theme.Acc).bold(), r.Right()-x)
		x += c.Put(x+1, r.Y, hnt.Action, fg(theme.Dim), r.Right()-x-1) + 1
		x += 3
	}
}

// hints are the context key hints, most important first.
func (m *Model) hints() []Hint {
	switch m.overlay {
	case OverlayPalette:
		return []Hint{h("↑↓", "select"), h("Enter", "open"), h("Esc", "close"), {"> @ # :", t("hint.prefixes")}}
	case OverlayAmbient:
		return []Hint{h("↑↓", "select"), h("Enter", "choose"), h("← →", "bgVolume"), h("Esc", "close")}
	case OverlayHelp:
		return []Hint{h("Esc", "close"), h("↑↓", "scroll")}
	case OverlayTheme:
		return []Hint{h("↑↓", "preview"), h("Enter", "save"), h("Esc", "cancel"), h("Ctrl+T", "nextTheme")}
	case OverlayDrawer:
		return []Hint{h("Enter", "play"), h("x", "remove"), h("K/J", "move"), h("C", "clear"), h("r", "mode"), h("s", "shuffle"), h("q", "close")}
	}
	var v []Hint
	switch m.sec {
	case SecHome:
		v = []Hint{h("←↑↓→", "move"), h("Enter", "open"), h("p", "play"), h("c", "continue"), h("a", "queueAdd"), h("f", "favorite"), h("t", "read")}
	case SecReciter, SecSurah:
		if m.curFocus() == FocusList {
			v = []Hint{h("↑↓", "move"), h("Enter", "open"), h("/", "filter"), h("p", "play")}
			if m.sec == SecReciter {
				v = append(v, h("g o w", "filters"))
			} else {
				v = append(v, h("t", "read"))
			}
			v = append(v, h("Tab", "pane"))
		} else {
			v = []Hint{h("Enter", "play"), h("a", "queueAdd"), h("P", "playAll"), h("x", "shuffle"), h("f", "favorite")}
			if m.sec == SecReciter {
				v = append(v, h("m", "riwayah"))
			} else {
				v = append(v, h("t", "read"))
			}
			v = append(v, h("Esc", "back"))
		}
	case SecCollections:
		v = []Hint{h("[ ]", "subtab")}
		switch m.colSub {
		case ColMP3:
			if m.curFocus() == FocusList {
				v = append(v, h("Enter", "pickReciter"), h("/", "search"), Hint{t("key.space"), t("hint.mark")}, h("d", "download"), h("l", "complete"))
			} else {
				v = append(v, h("Enter", "play"), Hint{t("key.space"), t("hint.mark")}, h("e", "range"), h("m", "moshaf"), h("d", "download"), h("t", "read"))
			}
		case ColCatalog:
			v = append(v, h("{ }", "type"), h("Enter", "open"))
		case ColStories:
			v = append(v, h("Enter", "play"), h("f", "favorite"))
		default:
			v = append(v, h("Enter", "open"), h("p", "play"), h("a", "queueAdd"), h("f", "favorite"))
		}
	case SecLibrary:
		v = []Hint{h("[ ]", "subtab")}
		switch m.libSub {
		case LibLibrary:
			v = append(v, h("Enter", "open"), h("p", "play"), h("f", "unfavorite"), h("x", "remove"), h("C", "clearHistory"))
		case LibQueue:
			v = append(v, h("Enter", "play"), h("x", "remove"), h("K/J", "move"), h("C", "clear"))
		case LibDownloads:
			v = append(v, h("x", "stop"))
		}
	case SecSettings:
		v = []Hint{h("↑↓", "move"), h("Enter", "change")}
	case SecReading:
		v = []Hint{h("j/k", "scroll"), h("[ ]", "ayah"), h("t", "display"), h("{ }", "surah"), h("p", "listen"), h("Esc", "back")}
	case SecNowPlaying:
		v = []Hint{h("j/k", "scroll"), h("[ ]", "ayah"), h("t", "display"), h("f", "follow"), h("{ }", "surah"), h("Esc", "back")}
	}
	return append(v, Hint{t("key.space"), t("hint.playPause")}, h("q", "queue"), h("n", "nowPlaying"), h("Ctrl+P", "search"), h("?", "help"), h("Q", "quit"))
}

func (m *Model) drawBody(c *Canvas, r Rect) {
	c.Fill(r, base())
	if r.H <= 0 {
		return
	}
	switch m.sec {
	case SecHome:
		m.drawHome(c, r)
	case SecReciter:
		m.drawPanes(c, r, BRecList, BRecDetail)
	case SecSurah:
		m.drawPanes(c, r, BSurList, BSurDetail)
	case SecCollections:
		m.drawCollections(c, r)
	case SecLibrary:
		m.drawLibrary(c, r)
	case SecSettings:
		m.drawSettings(c, r)
	case SecNowPlaying, SecReading:
		m.drawReader(c, r)
	}
}

// catalogNotice draws the loading or error state; true when drawn.
func (m *Model) catalogNotice(c *Canvas, r Rect) bool {
	if len(m.cat.Reciters) > 0 {
		return false
	}
	var lines []string
	sty := fg(theme.Text2)
	switch {
	case m.catLoading:
		lines = []string{spinner() + " " + t("tui.loadingCatalog")}
	case m.catErr != "":
		lines = []string{t("tui.catalogError"), m.catErr, t("tui.retryHint")}
		sty = fg(theme.Warn)
	default:
		return false
	}
	y := r.Y + max(r.H/2-len(lines)/2, 0)
	for i, l := range lines {
		l = truncate(l, r.W-4)
		c.Put(r.X+max((r.W-width(l))/2, 0), y+i, l, sty, r.W)
	}
	return true
}

// subtabBar draws chips for sub-tabs and returns the remaining area.
func (m *Model) subtabBar(c *Canvas, r Rect, labels []string, cur int) Rect {
	x := r.X + 1
	for i, l := range labels {
		label := " " + l + " "
		sty := on(theme.Text2, theme.Bg3)
		if i == cur {
			sty = activeChip()
		}
		if x+width(label) > r.Right() {
			label = " " + truncate(l, 3) + " "
		}
		w := c.Put(x, r.Y, label, sty, r.Right()-x)
		m.addHit(Rect{x, r.Y, w, 1}, hSubtab, 0, i)
		x += w + 1
	}
	return Rect{r.X, r.Y + 2, r.W, max(r.H-2, 0)}
}
