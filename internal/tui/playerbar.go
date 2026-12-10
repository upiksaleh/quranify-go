package tui

import (
	"fmt"
	"strings"

	"github.com/ohp1x/saleh-cli/internal/player"
	"github.com/ohp1x/saleh-cli/internal/quran"
	"github.com/ohp1x/saleh-cli/internal/rtl"
	"github.com/ohp1x/saleh-cli/internal/theme"
)

// shortTime formats seconds as m:ss or h:mm:ss.
func shortTime(secs float64, ok bool) string {
	if !ok || secs < 0 {
		return "-:--"
	}
	s := int(secs + 0.5)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (m *Model) barTitle(short bool) (string, Sty) {
	st := m.status
	switch {
	case st.State == player.Errored:
		return theme.Glyph(theme.IconClose) + " " + t("bar.error"), fg(theme.Danger).bold()
	case st.Buffering:
		return spinner() + " " + t("bar.loading"), fg(theme.Info).bold()
	case st.State == player.Playing:
		if short {
			return glyphPlay() + " " + t("bar.playingShort"), fg(theme.Acc).bold()
		}
		return glyphPlay() + " " + t("bar.playing"), fg(theme.Acc).bold()
	case st.State == player.Paused:
		return theme.Glyph(theme.IconPause) + " " + t("bar.paused"), fg(theme.Warn).bold()
	}
	return theme.Glyph(theme.IconStop) + " " + t("bar.ready"), fg(theme.Dim)
}

// progressTrack draws a bar of w cells filled to ratio.
func (m *Model) progressTrack(c *Canvas, x, y, w int, ratio float64, ok bool) {
	if w <= 0 {
		return
	}
	fill := 0
	if ok {
		fill = int(min(max(ratio, 0), 1)*float64(w) + 0.5)
	}
	done, rest := "━", "─"
	if theme.ASCII() {
		done, rest = "=", "-"
	}
	c.Put(x, y, strings.Repeat(done, fill), fg(theme.ProgressFill), fill)
	c.Put(x+fill, y, strings.Repeat(rest, w-fill), fg(theme.ProgressTrack), w-fill)
	if ok && fill < w {
		c.Put(x+max(fill-1, 0), y, theme.Glyph(theme.IconKnob), fg(theme.ProgressFill), 1)
	}
	m.addHit(Rect{x, y, w, 1}, hProgress, 0, 0)
}

func (m *Model) progressRow(c *Canvas, r Rect) {
	st := m.status
	left := shortTime(st.Position, st.HasPos)
	right := "-" + shortTime(st.Duration-st.Position, st.HasPos && st.HasDur)
	if !st.HasDur {
		right = shortTime(0, false)
	}
	lw := max(width(left), 5)
	rw := max(width(right), 6)
	c.Put(r.X, r.Y, padLeft(left, lw), fg(theme.Text2), lw)
	c.Put(r.Right()-rw, r.Y, padLeft(right, rw), fg(theme.Text2), rw)
	ratio := 0.0
	if st.HasDur && st.Duration > 0 {
		ratio = st.Position / st.Duration
	}
	m.progressTrack(c, r.X+lw+1, r.Y, r.W-lw-rw-2, ratio, st.HasPos && st.HasDur)
}

type barBtn struct {
	label string
	id    int
	on    bool
}

func (m *Model) transport() []barBtn {
	play := glyphPlay()
	if m.status.State == player.Playing {
		play = theme.Glyph(theme.IconPause)
	}
	return []barBtn{
		{theme.Glyph(theme.IconShuffle), btnShuffle, false},
		{theme.Glyph(theme.IconPrev), btnPrev, false},
		{play, btnPlay, true},
		{theme.Glyph(theme.IconNext), btnNext, false},
		{theme.Glyph(theme.IconRepeat), btnRepeat, m.repeatMode() == player.RepeatOne},
	}
}

func (m *Model) drawBtns(c *Canvas, x, y int, btns []barBtn, gap int) int {
	start := x
	for _, b := range btns {
		label := " " + b.label + " "
		sty := on(theme.PillFg, theme.PillBg)
		if b.on {
			sty = activeChip()
		}
		if !theme.Rich() {
			sty = fg(theme.Text)
			if b.on {
				sty = fg(theme.Acc).bold()
			}
		}
		w := c.Put(x, y, label, sty, width(label))
		m.addHit(Rect{x, y, w, 1}, hAction, 0, b.id)
		x += w + gap
	}
	return x - start - gap
}

func btnsWidth(btns []barBtn, gap int) int {
	w := 0
	for _, b := range btns {
		w += width(b.label) + 2 + gap
	}
	return max(w-gap, 0)
}

// chips are the mode, speed, sleep and ambient indicators.
func (m *Model) chips() []barBtn {
	var out []barBtn
	out = append(out, barBtn{m.repeatMode().Label(), btnRepeat, false})
	if sp := m.status.Speed; sp != 0 && sp != 1 {
		out = append(out, barBtn{speedLabel(sp), btnSpeed, true})
	}
	if n := m.sleepMinutes(); n > 0 {
		out = append(out, barBtn{theme.Glyph(theme.IconMoon) + " " + t("bar.sleep", n), btnSleep, true})
	}
	if m.eng != nil {
		if src, _ := m.eng.Ambient(); !src.IsZero() {
			out = append(out, barBtn{"~ " + src.Label(), btnAmbient, true})
		}
	}
	return out
}

func (m *Model) volumeLabel() string {
	if m.status.Muted {
		return theme.Glyph(theme.IconVolOff) + " " + t("bar.muted")
	}
	v := m.status.Volume
	if m.eng == nil {
		v = m.settings.Volume
	}
	return fmt.Sprintf("%s %d", theme.Glyph(theme.IconVolOn), v)
}

func (m *Model) identity() (title, arabic string) {
	tr, ok := m.current()
	if !ok {
		return t("bar.idle"), ""
	}
	if tr.Surah > 0 {
		title = fmt.Sprintf("%d %s", tr.Surah, tr.Title())
	} else {
		title = tr.Title()
	}
	if tr.SurahNameAr != "" {
		arabic = rtl.ShapeText(tr.SurahNameAr, m.rtl)
	}
	return
}

func (m *Model) metaLine() string {
	tr, ok := m.current()
	if !ok {
		return t("bar.hint")
	}
	if m.status.State == player.Errored && m.status.Err != "" {
		return m.status.Err
	}
	var parts []string
	if s, ok := quran.Get(tr.Surah); ok {
		parts = append(parts, s.Meaning(currentLang()), s.RevelationLabel(), t("tui.nAyahs", s.Verses))
		if a := m.activeAyahFor(tr.Surah); a >= 0 {
			parts = append(parts, t("tui.approxAyah", a+1, s.Verses))
		}
	}
	parts = append([]string{tr.ReciterName}, parts...)
	return strings.Join(nonEmpty(parts), " · ")
}

func nonEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (m *Model) activeAyahFor(surah int) int {
	vs := m.verses[surah]
	if len(vs) == 0 || !m.status.HasPos || !m.status.HasDur {
		return -1
	}
	return estimateAyah(vs, surah, m.status.Position, m.status.Duration)
}

func (m *Model) badge() string {
	tr, ok := m.current()
	if !ok {
		return ""
	}
	switch {
	case tr.Origin == "local":
		return theme.Glyph(theme.IconOffline) + " " + t("bar.local")
	case tr.IsQuranify():
		return t("bar.streamQuranify")
	}
	return t("bar.stream")
}

func (m *Model) queueLabel() string {
	if m.queueLen() == 0 {
		return theme.Glyph(theme.IconQueue) + " 0"
	}
	return fmt.Sprintf("%s %d/%d", theme.Glyph(theme.IconQueue), m.ctl.Playlist.Index+1, m.queueLen())
}

func (m *Model) drawPlayer(c *Canvas, r Rect) {
	if r.H <= 0 {
		return
	}
	if r.H == 1 {
		m.drawPlayerLine(c, r)
		return
	}
	card := Rect{r.X + 1, r.Y, r.W - 2, r.H}
	c.Fill(r, base())
	c.Fill(card, on(theme.Text, theme.BarBg))
	c.Box(card, on(theme.BarBorder, theme.BarBg))
	title, tsty := m.barTitle(card.W < 52)
	c.Put(card.X+2, card.Y, " "+title+" ", tsty.withBG(theme.BarBg), card.W-4)
	m.addHit(Rect{card.X + 2, card.Y, width(title) + 2, 1}, hAction, 0, btnNowPlaying)
	inner := Rect{card.X + 3, card.Y + 1, card.W - 6, card.H - 2}
	bar := func(s Sty) Sty { return s.withBG(theme.BarBg) }
	// row 0: identity left, chips and volume right
	ttl, ar := m.identity()
	tb := m.transport()
	tw := btnsWidth(tb, 2)
	right := inner.Right()
	vol := m.volumeLabel()
	vw := width(vol)
	if right-vw > inner.X+20 {
		c.Put(right-vw, inner.Y, vol, bar(fg(theme.Text2)), vw)
		m.addHit(Rect{right - vw, inner.Y, vw, 1}, hAction, 0, btnMute)
		right -= vw + 2
	}
	if inner.H >= 4 {
		for _, ch := range m.chips() {
			w := width(ch.label) + 2
			if right-w < inner.X+24 {
				break
			}
			sty := on(theme.Text2, theme.Bg3)
			if ch.on {
				sty = activeChip()
			}
			c.Put(right-w, inner.Y, " "+ch.label+" ", sty, w)
			m.addHit(Rect{right - w, inner.Y, w, 1}, hAction, 0, ch.id)
			right -= w + 1
		}
	} else {
		ql := m.queueLabel()
		if right-width(ql) > inner.X+20 {
			c.Put(right-width(ql), inner.Y, ql, bar(fg(theme.Text2)), width(ql))
			m.addHit(Rect{right - width(ql), inner.Y, width(ql), 1}, hAction, 0, btnDrawer)
			right -= width(ql) + 2
		}
	}
	x := inner.X
	x += c.Put(x, inner.Y, ttl, bar(fg(theme.Text).bold()), right-x-1)
	if ar != "" && right-x > width(ar)+3 {
		c.Put(x+2, inner.Y, ar, bar(fg(theme.Gold)), right-x-3)
	}
	// row 1: transport centred
	if inner.H >= 2 {
		m.drawBtns(c, inner.X+max((inner.W-tw)/2, 0), inner.Y+1, tb, 2)
	}
	// row 2: progress
	if inner.H >= 3 {
		m.progressRow(c, Rect{inner.X, inner.Y + 2, inner.W, 1})
	}
	// row 3: meta left, badge and queue right
	if inner.H >= 4 {
		y := inner.Y + 3
		rx := inner.Right()
		ql := m.queueLabel()
		c.Put(rx-width(ql), y, ql, bar(fg(theme.Text2)), width(ql))
		m.addHit(Rect{rx - width(ql), y, width(ql), 1}, hAction, 0, btnDrawer)
		rx -= width(ql) + 2
		if b := m.badge(); b != "" && rx-width(b)-2 > inner.X+16 {
			w := width(b) + 2
			c.Put(rx-w, y, " "+b+" ", on(theme.BadgeStreamFg, theme.BadgeStreamBg), w)
			rx -= w + 2
		}
		msty := fg(theme.Dim)
		if m.status.State == player.Errored {
			msty = fg(theme.Danger)
		}
		c.Put(inner.X, y, m.metaLine(), bar(msty), rx-inner.X)
	}
}

func (m *Model) drawPlayerLine(c *Canvas, r Rect) {
	c.Fill(r, on(theme.Text, theme.BarBg))
	icon, sty := m.barTitle(true)
	x := r.X + 1
	ttl, _ := m.identity()
	x += c.Put(x, r.Y, strings.Fields(icon + " ")[0], sty.withBG(theme.BarBg), 3) + 1
	m.addHit(Rect{r.X, r.Y, 3, 1}, hAction, 0, btnPlay)
	right := shortTime(m.status.Position, m.status.HasPos) + "/" + shortTime(m.status.Duration, m.status.HasDur) + "  " + m.queueLabel()
	rw := width(right)
	c.Put(r.Right()-rw-1, r.Y, right, on(theme.Text2, theme.BarBg), rw)
	avail := r.Right() - rw - 2 - x
	tw := min(width(ttl), avail/2+avail/4)
	x += c.Put(x, r.Y, ttl, on(theme.Text, theme.BarBg).bold(), tw) + 1
	if left := r.Right() - rw - 2 - x; left > 6 {
		ratio := 0.0
		if m.status.HasDur && m.status.Duration > 0 {
			ratio = m.status.Position / m.status.Duration
		}
		m.progressTrack(c, x, r.Y, left, ratio, m.status.HasPos && m.status.HasDur)
	}
}
