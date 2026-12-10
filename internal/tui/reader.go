package tui

import (
	"fmt"
	"strings"

	"github.com/ohp1x/saleh-cli/internal/quran"
	"github.com/ohp1x/saleh-cli/internal/rtl"
	"github.com/ohp1x/saleh-cli/internal/theme"
)

type readLine struct {
	text  string
	sty   Sty
	verse int // -1 for headings
}

// wrapWords breaks s into lines of at most w cells.
func wrapWords(s string, w int) []string {
	if w <= 0 {
		return nil
	}
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		for width(word) > w {
			if line != "" {
				out = append(out, line)
				line = ""
			}
			cut := truncate(word, w)
			cut = strings.TrimSuffix(cut, "…")
			if cut == "" {
				break
			}
			out = append(out, cut)
			word = word[len(cut):]
		}
		switch {
		case line == "":
			line = word
		case width(line)+1+width(word) <= w:
			line += " " + word
		default:
			out = append(out, line)
			line = word
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

func (m *Model) readerLines(n, w int) []readLine {
	vs := m.verses[n]
	var out []readLine
	if b := m.basmala[n]; b != "" && m.text.showAR {
		line := rtl.ShapeText(b, m.rtl)
		pad := max((w-width(line))/2, 0)
		out = append(out, readLine{strings.Repeat(" ", pad) + line, fg(theme.Gold), -1}, readLine{"", Sty{}, -1})
	}
	for i, v := range vs {
		if m.text.showAR {
			for _, l := range rtl.FormatAyah(v.Arabic, v.Ayah, w, true, m.rtl) {
				out = append(out, readLine{l, fg(theme.QuranArabic), i})
			}
		}
		num := fmt.Sprintf("%d. ", v.Ayah)
		add := func(s string, sty Sty) {
			if s == "" {
				return
			}
			lines := wrapWords(s, w-width(num))
			for j, l := range lines {
				prefix := strings.Repeat(" ", width(num))
				if j == 0 {
					prefix = num
				}
				out = append(out, readLine{prefix + l, sty, i})
			}
		}
		if m.text.showID {
			add(v.ID, fg(theme.Text))
		}
		if m.text.showEN {
			sty := fg(theme.Text2)
			if !m.text.showID {
				sty = fg(theme.Text)
			}
			add(v.EN, sty)
		}
		out = append(out, readLine{"", Sty{}, -1})
	}
	return out
}

func (m *Model) drawReader(c *Canvas, r Rect) {
	n := m.text.surah
	s, _ := quran.Get(n)
	y := r.Y
	showQueue := m.sec == SecNowPlaying && r.W >= 120 && m.queueLen() > 0
	main := r
	if showQueue {
		qw := min(r.W/3, 48)
		main = Rect{r.X, r.Y, r.W - qw - 1, r.H}
		m.vsep(c, main.Right(), r.Y, r.H)
		m.drawQueue(c, Rect{main.Right() + 1, r.Y, qw, r.H}, &m.playList, listQueue, false)
	}
	title := fmt.Sprintf("%d %s  %s", s.Number, s.Name, rtl.ShapeText(s.Arabic, m.rtl))
	c.Put(main.X+2, y, title, fg(theme.Gold).bold(), main.W-4)
	meta := []string{s.Meaning(currentLang()), s.RevelationLabel(), t("tui.nAyahs", s.Verses)}
	if m.sec == SecNowPlaying {
		if a := m.activeAyah(); a >= 0 {
			meta = append(meta, t("tui.approxAyah", a+1, len(m.verses[n])))
			if m.text.follow {
				meta = append(meta, t("tui.following"))
			}
		}
	} else if m.sec == SecReading {
		meta = append(meta, t("tui.textOnly"))
	}
	y++
	c.Put(main.X+2, y, fitParts(meta, main.W-4, " · "), fg(theme.Dim), main.W-4)
	if m.sec == SecNowPlaying && main.H > 6 {
		y++
		if tr, ok := m.current(); ok {
			line := tr.ReciterName
			if tr.MoshafName != "" {
				line += " · " + tr.MoshafName
			}
			if tr.Surah != n {
				line = t("tui.playingOther", tr.Label())
			}
			c.Put(main.X+2, y, line, fg(theme.Text2), main.W-4)
		} else {
			c.Put(main.X+2, y, t("tui.nothingPlaying"), fg(theme.Dim), main.W-4)
		}
	}
	y += 2
	area := Rect{main.X + 2, y, main.W - 4, main.Bottom() - y}
	if area.H <= 0 {
		return
	}
	if _, ok := m.verses[n]; !ok {
		msg := spinner() + " " + t("tui.loadingText")
		if m.text.err != "" && !m.text.loading {
			msg = m.text.err
		}
		c.Put(area.X, area.Y, msg, fg(theme.Dim), area.W)
		return
	}
	lines := m.readerLines(n, area.W-1)
	active := m.activeAyah()
	focus := m.text.cursor
	if focus < 0 && m.text.follow {
		focus = active
	}
	off := m.text.scroll
	if focus >= 0 {
		first := -1
		for i, l := range lines {
			if l.verse == focus {
				first = i
				break
			}
		}
		if first >= 0 {
			off = max(first-area.H/3, 0)
		}
	}
	off = min(max(off, 0), max(len(lines)-area.H, 0))
	m.text.viewScroll = off
	if m.text.cursor < 0 && !m.text.follow {
		m.text.scroll = off
	}
	m.addHit(area, hRow, listReading, 0)
	for i := off; i < len(lines) && i-off < area.H; i++ {
		l := lines[i]
		ly := area.Y + i - off
		sty := l.sty
		if l.verse >= 0 && (l.verse == active || l.verse == m.text.cursor) {
			bg := theme.QuranActiveBg
			sty = sty.withBG(bg)
			c.Fill(Rect{area.X - 1, ly, area.W + 1, 1}, Sty{BG: theme.Color(bg)})
			if !theme.Rich() {
				c.Put(area.X-1, ly, theme.Glyph(theme.IconBar), fg(theme.Acc), 1)
			}
		}
		c.Put(area.X, ly, l.text, sty, area.W)
	}
	if len(lines) > area.H {
		m.scrollbar(c, Rect{main.Right() - 1, area.Y, 1, area.H}, off, area.H, len(lines))
	}
}
