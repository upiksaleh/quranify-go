package tui

import (
	"fmt"
	"strings"

	"github.com/ohp1x/saleh-cli/internal/theme"
)

// modal draws a framed box and returns its inner area.
func (m *Model) modal(c *Canvas, r Rect, title string) Rect {
	c.Fill(r, panel())
	c.Box(r, on(theme.BorderFocus, theme.Bg1))
	if title != "" {
		c.Put(r.X+2, r.Y, " "+title+" ", on(theme.Acc, theme.Bg1).bold(), r.W-4)
	}
	cl := theme.Glyph(theme.IconClose)
	c.Put(r.Right()-3, r.Y, cl, on(theme.Dim, theme.Bg1), 1)
	m.addHit(Rect{r.Right() - 3, r.Y, 1, 1}, hClose, 0, 0)
	return Rect{r.X + 1, r.Y + 1, r.W - 2, r.H - 2}
}

func centered(w, h, sw, sh int) Rect {
	w, h = min(w, sw-2), min(h, sh-2)
	return Rect{(sw - w) / 2, (sh - h) / 2, w, h}
}

func (m *Model) drawDrawer(c *Canvas, body Rect) {
	w := min(max(body.W/2, 40), body.W)
	r := Rect{body.Right() - w, body.Y, w, body.H}
	inner := m.modal(c, r, t("tui.queue"))
	m.drawQueue(c, inner, &m.drawer, listDrawer, true)
}

func (m *Model) drawPalette(c *Canvas) {
	w := min(80, m.w-4)
	h := min(22, m.h-4)
	r := Rect{(m.w - w) / 2, 2, w, h}
	inner := m.modal(c, r, t("tui.pal.title"))
	cursor := "▏"
	if theme.ASCII() {
		cursor = "_"
	}
	prompt := "› "
	x := inner.X + 1
	x += c.Put(x, inner.Y, prompt, on(theme.Acc, theme.Bg1).bold(), 2)
	q := m.pal.query
	if q == "" {
		c.Put(x, inner.Y, cursor+t("tui.pal.placeholder"), on(theme.Dim, theme.Bg1), inner.W-3)
	} else {
		c.Put(x, inner.Y, q+cursor, on(theme.Text, theme.Bg1), inner.W-3)
	}
	c.HLine(inner.X, inner.Y+1, inner.W, on(theme.Border, theme.Bg1))
	items := m.paletteItems()
	area := Rect{inner.X, inner.Y + 2, inner.W, inner.H - 2}
	if len(items) == 0 {
		c.Put(area.X+1, area.Y, t("tui.noMatches", q), on(theme.Dim, theme.Bg1), area.W-2)
		return
	}
	m.pal.list.clampTo(len(items))
	start, end := m.pal.list.window(len(items), area.H)
	for i := start; i < end; i++ {
		it := items[i]
		y := area.Y + i - start
		rect := Rect{area.X, y, area.W, 1}
		sty := on(theme.Text, theme.Bg1)
		hs := on(theme.Dim, theme.Bg1)
		if i == m.pal.list.Sel {
			sty = selected()
			hs = sty
			c.Fill(rect, sty)
		}
		group := padRight(it.group, 16)
		c.Put(area.X+1, y, group, hs, 16)
		hint := it.hint
		hw := min(width(hint), area.W/3)
		c.Put(area.Right()-hw-1, y, truncate(hint, hw), hs, hw)
		c.Put(area.X+18, y, it.label, sty, area.W-hw-20)
		m.addHit(rect, hRow, listPalette, i)
	}
}

func (m *Model) drawHelp(c *Canvas) {
	r := centered(min(m.w-4, 130), m.h-2, m.w, m.h)
	inner := m.modal(c, r, t("tui.helpTitle"))
	type line struct {
		key, text string
		title     bool
	}
	var lines []line
	for _, g := range fullHelp() {
		lines = append(lines, line{title: true, text: g.Title})
		for _, k := range g.Keys {
			lines = append(lines, line{key: k.Key, text: k.Action})
		}
		lines = append(lines, line{})
	}
	keyW := 0
	for _, l := range lines {
		keyW = max(keyW, width(l.key))
	}
	cols := 1
	if inner.W >= 110 {
		cols = 2
	}
	per := (len(lines) + cols - 1) / cols
	if cols == 2 {
		// break at a group boundary near the middle
		for i := per; i < len(lines); i++ {
			if lines[i].title {
				per = i
				break
			}
		}
	}
	colW := inner.W / cols
	maxScroll := max(per-inner.H, 0)
	m.helpScroll = min(m.helpScroll, maxScroll)
	for ci := 0; ci < cols; ci++ {
		part := lines[min(ci*per, len(lines)):min((ci+1)*per, len(lines))]
		for i := m.helpScroll; i < len(part) && i-m.helpScroll < inner.H; i++ {
			l := part[i]
			y := inner.Y + i - m.helpScroll
			x := inner.X + 1 + ci*colW
			if l.title {
				c.Put(x, y, l.text, on(theme.Gold, theme.Bg1).bold(), colW-2)
				continue
			}
			if l.key == "" {
				continue
			}
			kw := min(keyW, 20)
			c.Put(x+1, y, padRight(l.key, kw), on(theme.Acc, theme.Bg1), kw)
			c.Put(x+kw+2, y, l.text, on(theme.Text, theme.Bg1), colW-kw-4)
		}
	}
	m.addHit(inner, hRow, listHelp, 0)
}

func (m *Model) drawThemePicker(c *Canvas) {
	if m.pick == nil {
		return
	}
	n := len(m.themes.Themes)
	r := centered(64, n+8, m.w, m.h)
	inner := m.modal(c, r, t("tui.themeTitle"))
	cur := theme.Current()
	desc := cur.Describe()
	c.Put(inner.X+1, inner.Y, desc, on(theme.Text2, theme.Bg1), inner.W-2)
	sw := []theme.Tok{theme.Bg0, theme.Bg2, theme.Acc, theme.Gold, theme.Info, theme.Warn, theme.Danger, theme.QuranArabic}
	x := inner.X + 1
	for _, tok := range sw {
		x += c.Put(x, inner.Y+1, "  ", Sty{BG: theme.Color(tok), Rev: !theme.Rich()}, 2) + 1
	}
	area := Rect{inner.X, inner.Y + 3, inner.W, inner.H - 3}
	start, end := m.pick.list.window(n, area.H)
	for i := start; i < end; i++ {
		th := m.themes.Themes[i]
		y := area.Y + i - start
		rect := Rect{area.X, y, area.W, 1}
		sty := on(theme.Text, theme.Bg1)
		if i == m.pick.list.Sel {
			sty = selected()
			c.Fill(rect, sty)
		}
		label := th.Name + " " + th.Kind.Icon()
		if th.IsCustom() {
			label += " · " + t("tui.customTheme")
		}
		if th.ID == m.pick.original.ID {
			label += "  " + theme.Glyph(theme.IconDot)
		}
		c.Put(area.X+2, y, label, sty, area.W-4)
		m.addHit(rect, hRow, listTheme, i)
	}
}

func (m *Model) drawAmbient(c *Canvas) {
	choices := ambientChoices()
	r := centered(46, len(choices)+7, m.w, m.h)
	inner := m.modal(c, r, t("tui.ambientTitle"))
	cur := ""
	vol := m.settings.AmbientVolume
	if m.eng != nil {
		src, v := m.eng.Ambient()
		vol = v
		if !src.IsZero() {
			cur = src.Label()
		}
	}
	labels := make([]string, 0, len(choices)+1)
	for _, ch := range choices {
		if ch.IsZero() {
			labels = append(labels, t("ambient.off"))
		} else {
			labels = append(labels, ch.Label())
		}
	}
	labels = append(labels, t("tui.ambientLocal"))
	m.ambSel = min(max(m.ambSel, 0), len(labels)-1)
	for i, l := range labels {
		y := inner.Y + i
		rect := Rect{inner.X, y, inner.W, 1}
		sty := on(theme.Text, theme.Bg1)
		if i == m.ambSel {
			sty = selected()
			c.Fill(rect, sty)
		}
		mark := checkbox(cur != "" && l == cur || cur == "" && i == 0)
		c.Put(inner.X+2, y, mark+" "+l, sty, inner.W-4)
		m.addHit(rect, hRow, listAmbient, i)
	}
	y := inner.Y + len(labels) + 1
	segs := inner.W - 16
	fill := segs * vol / 100
	bar := strings.Repeat(theme.Glyph(theme.IconVolOn), fill) + strings.Repeat(theme.Glyph(theme.IconVolOff), max(segs-fill, 0))
	c.Put(inner.X+2, y, fmt.Sprintf("%s %3d%%", bar, vol), on(theme.Acc, theme.Bg1), inner.W-4)
	if m.eng != nil && !m.eng.SupportsSpeed() {
		c.Put(inner.X+2, y+1, t("ambient.needsMPV"), on(theme.Warn, theme.Bg1), inner.W-4)
	}
}
