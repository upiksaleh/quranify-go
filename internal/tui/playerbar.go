package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/player"
	"github.com/upiksaleh/quranify-go/internal/theme"
	"github.com/upiksaleh/quranify-go/internal/track"
)

// subCells are the sub-cell progress glyphs, indexed by eighths filled.
var subCells = []string{" ", "▏", "▎", "▍", "▌", "▋", "▊", "▉", "█"}

// barStateKind is what the player bar shows.
type barStateKind int

const (
	barIdle barStateKind = iota
	barReady
	barLoading
	barPlaying
	barPaused
	barError
)

func (m *Model) barState() barStateKind {
	st := m.status
	if st != nil && st.State == player.Errored {
		return barError
	}
	if _, ok := m.currentTrack(); !ok {
		return barIdle
	}
	switch {
	case st != nil && st.State == player.Playing:
		if st.Buffering || !st.HasPos {
			return barLoading
		}
		return barPlaying
	case st != nil && st.State == player.Paused:
		return barPaused
	}
	return barReady
}

// sw styles a foreground token over a background token, from the active theme.
func sw(f, b theme.Tok) Style { return on(f, b) }

func shortTime(secs float64, ok bool) string {
	if !ok || math.IsNaN(secs) || math.IsInf(secs, 0) || secs < 0 {
		return "--:--"
	}
	s := int64(secs)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, (s/60)%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func remaining(pos float64, hasPos bool, dur float64, hasDur bool) string {
	if hasPos && hasDur && dur > 0 {
		minus := "−"
		if theme.ASCII() {
			minus = "-"
		}
		return minus + shortTime(max(dur-pos, 0), true)
	}
	return "--:--"
}

func loadingIcon() string {
	if theme.ASCII() {
		return "*"
	}
	return "◌"
}

func approx() string {
	if theme.ASCII() {
		return "~"
	}
	return "≈"
}

var animStart = time.Now()

func animFrame() int { return int(time.Since(animStart).Milliseconds() / 70) }

type pillKind int

const (
	pillNormal pillKind = iota
	pillActive
	pillDisabled
	pillDanger
)

func inside(p *[2]int, r Rect) bool { return p != nil && r.Contains(p[0], p[1]) }

func pillW(label string) int { return displayWidth(label) + 2 }

// pill draws " label " (or "[label]" without background colors).
func (m *Model) pill(buf *Buffer, x, y int, label string, kind pillKind, hit *Hit, hits *Hits) int {
	pw := pillW(label)
	r := Rect{x, y, pw, 1}
	rich := theme.Rich()
	pressed := kind != pillDisabled && inside(m.pressed, r)
	hover := kind != pillDisabled && !pressed && inside(m.hover, r)
	var st Style
	switch {
	case kind == pillNormal && pressed:
		st = sw(theme.Text, theme.PillPressed)
	case kind == pillNormal && hover:
		st = sw(theme.Text, theme.PillHover)
	case kind == pillNormal:
		st = sw(theme.PillFg, theme.PillBg)
	case kind == pillActive:
		st = sw(theme.OnAcc, theme.Acc).With(ModBold)
	case kind == pillDisabled:
		st = sw(theme.Dim, theme.BarBg)
	default:
		st = sw(theme.DangerOn, theme.Danger).With(ModBold)
	}
	if !rich && (kind == pillActive || kind == pillDanger) {
		tok := theme.Acc
		if kind == pillDanger {
			tok = theme.Danger
		}
		st = fgs(tok).With(ModReversed | ModBold)
	}
	if pressed && !rich {
		st = st.With(ModUnderline)
	}
	text := " " + label + " "
	if !rich && (kind == pillNormal || kind == pillDisabled) {
		text = "[" + label + "]"
	}
	put(buf, x, y, text, st, pw)
	if hit != nil {
		hits.push(r, *hit)
	}
	return pw
}

// trackBar is the sub-cell rail shared by progress and volume.
func trackBar(buf *Buffer, x, y, width int, ratio float64, hasRatio, loading bool) {
	if width <= 0 {
		return
	}
	rich, ascii := theme.Rich(), theme.ASCII()
	restSt := fgs(theme.Dim)
	rest := "─"
	if rich {
		restSt, rest = sw(theme.ProgressTrack, theme.ProgressTrack), " "
	} else if ascii {
		rest = "-"
	}
	done := "━"
	if ascii {
		done = "="
	}
	for i := 0; i < width; i++ {
		put(buf, x+i, y, rest, restSt, 1)
	}
	switch {
	case loading:
		blk := min(max(width/6, 2), 12)
		span := width + blk
		off := (animFrame()+width/3+blk)%span - blk
		for k := 0; k < blk; k++ {
			cx := off + k
			if cx >= 0 && cx < width {
				if rich {
					put(buf, x+cx, y, " ", sw(theme.Info, theme.Info), 1)
				} else {
					put(buf, x+cx, y, done, fgs(theme.Info), 1)
				}
			}
		}
	case hasRatio:
		r := min(max(ratio, 0), 1)
		if rich {
			steps := 8.0
			if ascii {
				steps = 1
			}
			eighths := int(math.Round(r*float64(width)*steps) * (8 / steps))
			full, part := eighths/8, eighths%8
			for i := 0; i < min(full, width); i++ {
				put(buf, x+i, y, " ", sw(theme.ProgressFill, theme.ProgressFill), 1)
			}
			if part > 0 && full < width {
				put(buf, x+full, y, subCells[part], sw(theme.ProgressFill, theme.ProgressTrack), 1)
			}
		} else {
			n := int(math.Round(r * float64(width)))
			for i := 0; i < min(n, width); i++ {
				put(buf, x+i, y, done, fgs(theme.ProgressFill), 1)
			}
		}
	}
}

func progressBar(buf *Buffer, x, y, width int, ratio float64, hasRatio, loading bool, hits *Hits) {
	if width <= 0 {
		return
	}
	trackBar(buf, x, y, width, ratio, hasRatio, loading)
	hits.push(Rect{x, y, width, 1}, Hit{Type: HitProgress})
}

func (m *Model) progressRow(buf *Buffer, r Rect, state barStateKind, hits *Hits) {
	if r.W <= 0 {
		return
	}
	var pos, dur float64
	hasPos, hasDur := false, false
	if st := m.status; st != nil {
		pos, hasPos, dur, hasDur = st.Position, st.HasPos, st.Duration, st.HasDur
	}
	ratio, hasRatio := 0.0, hasPos && hasDur && dur > 0
	if hasRatio {
		ratio = pos / dur
	}
	if state == barLoading {
		label := loadingIcon() + " " + tr("memuat aliran…", "loading stream…")
		lw := min(displayWidth(label), max(r.W-8, 0))
		put(buf, r.X, r.Y, label, sw(theme.Info, theme.BarBg), lw)
		if px := r.X + lw + 1; r.Right() > px {
			progressBar(buf, px, r.Y, r.Right()-px, 0, false, true, hits)
		}
		return
	}
	t0 := shortTime(pos, hasPos || state != barIdle)
	t1 := remaining(pos, hasPos, dur, hasDur)
	tw := max(displayWidth(t0), displayWidth(t1), 6)
	ts := sw(theme.Text2, theme.BarBg)
	if r.W < 2*tw+2+6 {
		progressBar(buf, r.X, r.Y, r.W, ratio, hasRatio, false, hits)
		return
	}
	put(buf, r.X+tw-displayWidth(t0), r.Y, t0, ts, displayWidth(t0))
	put(buf, r.Right()-displayWidth(t1), r.Y, t1, ts, displayWidth(t1))
	progressBar(buf, r.X+tw+1, r.Y, r.W-2*tw-2, ratio, hasRatio, false, hits)
}

func (m *Model) volumeLabel() string {
	if m.status != nil && m.status.Muted {
		return tr("bisu", "muted")
	}
	return fmt.Sprintf("%3d", m.volumeLevel())
}

func (m *Model) volumeLevel() int {
	if m.status != nil {
		return m.status.Volume
	}
	if m.settings.Volume > 0 {
		return m.settings.Volume
	}
	return 70
}

func (m *Model) volumeW(segs int) int {
	w := 2 + max(displayWidth(m.volumeLabel()), 3)
	if segs > 0 {
		w += segs + 1
	}
	return w
}

func (m *Model) drawVolume(buf *Buffer, x, y, segs int, hits *Hits) int {
	muted := m.status != nil && m.status.Muted
	cx := x
	if muted {
		g := "⨯"
		if theme.ASCII() {
			g = "x"
		}
		put(buf, cx, y, g, sw(theme.Danger, theme.BarBg).With(ModBold), 1)
		hits.push(Rect{cx, y, 1, 1}, Hit{Type: HitCtrl, Ctrl: CtrlMute})
	} else {
		g := "−"
		if theme.ASCII() {
			g = "-"
		}
		put(buf, cx, y, g, sw(theme.Text2, theme.BarBg), 1)
		hits.push(Rect{cx, y, 1, 1}, Hit{Type: HitCtrl, Ctrl: CtrlVolDown})
	}
	cx += 2
	if segs > 0 {
		trackBar(buf, cx, y, segs, float64(m.volumeLevel())/100, !muted, false)
		hits.push(Rect{cx, y, segs, 1}, Hit{Type: HitVolume, Max: segs})
		cx += segs + 1
	}
	label := m.volumeLabel()
	lw := displayWidth(label)
	ls := sw(theme.Text2, theme.BarBg)
	if muted {
		ls = sw(theme.Danger, theme.BarBg).With(ModBold)
	}
	put(buf, cx, y, label, ls, lw)
	hits.push(Rect{cx, y, lw, 1}, Hit{Type: HitCtrl, Ctrl: CtrlMute})
	return cx + lw - x
}

type barBtn struct {
	label string
	kind  pillKind
	ctrl  Ctrl
}

func (m *Model) transport(state barStateKind, full bool) []barBtn {
	has := m.queueLen() > 0
	dim := func(k pillKind) pillKind {
		if has {
			return k
		}
		return pillDisabled
	}
	live := func(k pillKind) pillKind {
		if state == barLoading {
			return pillDisabled
		}
		return dim(k)
	}
	play := icon(theme.IconPlay)
	if state == barPlaying || state == barLoading {
		play = icon(theme.IconPause)
	}
	var v []barBtn
	if full {
		v = append(v, barBtn{icon(theme.IconShuffle), dim(pillNormal), CtrlShuffle})
	}
	v = append(v, barBtn{icon(theme.IconPrev), live(pillNormal), CtrlPrev})
	playKind := dim(pillActive)
	if state == barLoading {
		playKind = pillDisabled
	}
	v = append(v, barBtn{play, playKind, CtrlPlay}, barBtn{icon(theme.IconNext), live(pillNormal), CtrlNext})
	if full {
		one := m.repeatMode() == player.RepeatOne
		label, kind := icon(theme.IconRepeat), dim(pillNormal)
		if one {
			label, kind = icon(theme.IconRepeat)+"1", pillActive
		}
		v = append(v, barBtn{label, kind, CtrlRepeat})
	}
	return v
}

func btnsW(v []barBtn, gap int) int {
	w := 0
	for _, b := range v {
		w += pillW(b.label)
	}
	return w + gap*max(len(v)-1, 0)
}

func (m *Model) drawBtns(buf *Buffer, x, y int, v []barBtn, gap int, hits *Hits) int {
	cx := x
	for i, b := range v {
		if i > 0 {
			cx += gap
		}
		h := Hit{Type: HitCtrl, Ctrl: b.ctrl}
		cx += m.pill(buf, cx, y, b.label, b.kind, &h, hits)
	}
	return cx - x
}

func speedLabel(s float64) string {
	t := strings.TrimRight(strconv.FormatFloat(s, 'f', 2, 64), "0")
	if strings.HasSuffix(t, ".") {
		t += "0"
	}
	return t + "×"
}

func (m *Model) ambientTitle() string { return tr("Suara latar", "Background sounds") }

func (m *Model) ambientSource() (player.AmbientSource, bool) {
	if m.ctl == nil {
		return player.AmbientSource{}, false
	}
	src, _ := m.ctl.Engine.Ambient()
	return src, !src.IsZero()
}

func (m *Model) ambientVolume() int {
	if m.ctl == nil {
		if m.settings.AmbientVolume > 0 {
			return m.settings.AmbientVolume
		}
		return player.DefaultAmbientVolume
	}
	_, v := m.ctl.Engine.Ambient()
	return v
}

func (m *Model) backendIs(name string) bool { return m.status != nil && m.status.Backend == name }

func (m *Model) ambientChip() (barBtn, bool) {
	src, on := m.ambientSource()
	if !on && !m.backendIs("mpv") {
		return barBtn{}, false
	}
	label := m.ambientTitle()
	if on && src.Preset != "" {
		label = src.Preset.Label()
	}
	if on {
		return barBtn{fmt.Sprintf("%s · %d%%", label, m.ambientVolume()), pillActive, CtrlAmbient}, true
	}
	return barBtn{label, pillNormal, CtrlAmbient}, true
}

// barChips are the mode, speed, sleep and ambient chips.
func (m *Model) barChips() []barBtn {
	var v []barBtn
	mode, active := tr("Beruntun", "Continuous"), true
	switch m.repeatMode() {
	case player.RepeatOne:
		mode = tr("Ulang 1", "Repeat 1")
	case player.PlayOnce:
		mode, active = tr("Ulang mati", "Repeat off"), false
	}
	kind := pillNormal
	if active {
		kind = pillActive
	}
	v = append(v, barBtn{mode, kind, CtrlRepeat})
	if m.backendIs("mpv") {
		k := pillNormal
		if math.Abs(m.status.Speed-1) > 1e-6 {
			k = pillActive
		}
		v = append(v, barBtn{speedLabel(m.status.Speed), k, CtrlSpeed})
	}
	sleep := tr("tidur", "sleep")
	k := pillNormal
	if mins, ok := m.sleepRemainingMins(); ok {
		sleep = fmt.Sprintf("%s %dm", sleep, mins)
		k = pillActive
	}
	v = append(v, barBtn{sleep, k, CtrlSleep})
	if c, ok := m.ambientChip(); ok {
		v = append(v, c)
	}
	return v
}

func frame(buf *Buffer, card Rect, border Style) {
	tl, trc, bl, br, h, v := "╭", "╮", "╰", "╯", "─", "│"
	if theme.ASCII() {
		tl, trc, bl, br, h, v = "+", "+", "+", "+", "-", "|"
	}
	top, bot := card.Y, card.Bottom()-1
	for x := card.X; x < card.Right(); x++ {
		put(buf, x, top, h, border, 1)
		put(buf, x, bot, h, border, 1)
	}
	put(buf, card.X, top, tl, border, 1)
	put(buf, card.Right()-1, top, trc, border, 1)
	put(buf, card.X, bot, bl, border, 1)
	put(buf, card.Right()-1, bot, br, border, 1)
	for y := top + 1; y < bot; y++ {
		put(buf, card.X, y, v, border, 1)
		put(buf, card.Right()-1, y, v, border, 1)
	}
}

func borderTitle(state barStateKind, short bool) (string, Style) {
	switch state {
	case barPlaying:
		l := tr("Sedang diputar", "Now playing")
		if short {
			l = tr("Diputar", "Playing")
		}
		return icon(theme.IconPlay) + " " + l, sw(theme.Acc, theme.BarBg).With(ModBold)
	case barPaused:
		l := tr("Dijeda", "Paused")
		if short {
			l = tr("Jeda", "Paused")
		}
		return icon(theme.IconPause) + " " + l, sw(theme.Acc, theme.BarBg).With(ModBold)
	case barLoading:
		return loadingIcon() + " " + tr("Memuat", "Loading"), sw(theme.Info, theme.BarBg).With(ModBold)
	case barError:
		x := "✕"
		if theme.ASCII() {
			x = "x"
		}
		return x + " " + tr("Galat", "Error"), sw(theme.Danger, theme.BarBg).With(ModBold)
	}
	return tr("Siap", "Ready"), sw(theme.Gold, theme.BarBg).With(ModBold)
}

func drawBorderTitle(buf *Buffer, card Rect, state barStateKind, hits *Hits) {
	if card.W < 12 {
		return
	}
	avail := max(card.W-5, 0)
	for _, short := range []bool{card.W < 52, true} {
		text, st := borderTitle(state, short)
		lw := displayWidth(text) + 2
		if lw <= avail {
			put(buf, card.X+2, card.Y, " "+text+" ", st, lw)
			hits.push(Rect{card.X + 2, card.Y, lw, 1}, Hit{Type: HitNowPlaying})
			return
		}
	}
}

func (m *Model) ayahIndicator() string {
	t, ok := m.currentTrack()
	if !ok || m.status == nil {
		return ""
	}
	vs, ok := m.verses[t.Surah]
	if !ok {
		return ""
	}
	i := estimateAyah(vs, t.Surah, m.status.Position, m.status.Duration, m.status.HasPos && m.status.HasDur)
	if i < 0 {
		return ""
	}
	return fmt.Sprintf("%d/%d", i+1, len(vs))
}

func (m *Model) errorText() (string, string) {
	msg := tr("Pemutar gagal", "Playback failed")
	if m.status != nil && m.status.Err != "" {
		msg = m.status.Err
	}
	var lines []string
	for _, l := range strings.Split(msg, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return "", ""
	}
	return lines[0], strings.Join(lines[1:], " ")
}

func (m *Model) queueLabel() string {
	n := m.queueLen()
	if n == 0 {
		return icon(theme.IconQueue) + " 0"
	}
	return fmt.Sprintf("%s %d/%d", icon(theme.IconQueue), min(m.ctl.Playlist.Index+1, n), n)
}

func (m *Model) drawQueueBadge(buf *Buffer, right, y int, hits *Hits) int {
	q := m.queueLabel()
	qw := pillW(q)
	x := max(right-qw, 0)
	text := "[" + q + "]"
	if theme.Rich() {
		text = " " + q + " "
	}
	put(buf, x, y, text, sw(theme.BadgeQueueFg, theme.BadgeQueueBg), qw)
	hits.push(Rect{x, y, qw, 1}, Hit{Type: HitCtrl, Ctrl: CtrlQueue})
	return qw
}

func (m *Model) badgeAlts() ([]string, bool) {
	t, ok := m.currentTrack()
	if !ok {
		return nil, false
	}
	switch {
	case t.Origin == track.Local:
		return []string{tr("⤓ lokal", "⤓ local")}, false
	case t.Origin == track.Quranify:
		cloud := "☁"
		if theme.ASCII() {
			cloud = "~"
		}
		return []string{
			cloud + " " + tr("aliran Quranify · tidak diunduh", "Quranify stream · not downloaded"),
			cloud + " " + tr("aliran · tidak diunduh", "stream · not saved"),
			cloud + " " + tr("aliran", "stream"),
		}, true
	}
	return []string{tr("aliran MP3Quran", "MP3Quran stream")}, false
}

func (m *Model) drawBadge(buf *Buffer, x, y, maxW int, rightAlign bool) int {
	alts, streamBg := m.badgeAlts()
	for _, lab := range alts {
		bw := pillW(lab)
		if bw > maxW {
			continue
		}
		bx := x
		if rightAlign {
			bx = max(x-bw, 0)
		}
		st := sw(theme.Dim, theme.BarBg)
		if streamBg {
			st = sw(theme.BadgeStreamFg, theme.BadgeStreamBg)
		}
		put(buf, bx, y, " "+lab+" ", st, bw)
		return bw
	}
	return 0
}

type metaPart struct {
	alts []string
	pick int
	prio int
}

const metaSep = "  ·  "

func fitMeta(parts []metaPart, budget int) string {
	joined := func() string {
		s := make([]string, len(parts))
		for i, p := range parts {
			s[i] = p.alts[p.pick]
		}
		return strings.Join(s, metaSep)
	}
	for {
		if displayWidth(joined()) <= budget || len(parts) == 0 {
			break
		}
		i := 0
		for k, p := range parts {
			if p.prio >= parts[i].prio {
				i = k
			}
		}
		if parts[i].pick+1 < len(parts[i].alts) {
			parts[i].pick++
		} else if len(parts) > 1 {
			parts = append(parts[:i], parts[i+1:]...)
		} else {
			break
		}
	}
	return truncateEllipsis(joined(), budget)
}

func (m *Model) metaParts(state barStateKind, innerW int) []metaPart {
	if state == barIdle {
		return []metaPart{{alts: []string{
			tr("Belum ada yang diputar · Pilih reciter, lalu Enter", "Nothing playing · Pick a reciter, then Enter"),
			tr("Pilih reciter, lalu Enter", "Pick a reciter, then Enter"),
		}, prio: 1}}
	}
	t, ok := m.currentTrack()
	if !ok {
		return nil
	}
	var parts []metaPart
	if innerW >= 90 {
		if s := m.cat.Surah(t.Surah); s != nil {
			var bits []string
			if meaning := surahMeaning(m.cat, t.Surah); meaning != "" {
				bits = append(bits, meaning)
			}
			if p := placeLabel(s.RevelationType); p != "" {
				bits = append(bits, p)
			}
			if s.TotalVerses > 0 {
				bits = append(bits, fmt.Sprintf("%d %s", s.TotalVerses, tr("ayat", "ayahs")))
			}
			if len(bits) > 0 {
				alts := []string{strings.Join(bits, " · ")}
				for n := len(bits) - 1; n >= 1; n-- {
					alts = append(alts, strings.Join(bits[:n], " · "))
				}
				parts = append(parts, metaPart{alts: alts, prio: 3})
			}
		}
	}
	if ind := m.ayahIndicator(); ind != "" {
		parts = append(parts, metaPart{alts: []string{approx() + " " + tr("ayat", "ayah") + " " + ind}, prio: 2})
	}
	riw := t.Riwayah
	if riw == "" {
		riw = t.MoshafName
	}
	full := t.ReciterName
	if riw != "" {
		full += " · " + riw
	}
	alts := []string{full}
	if riw != "" {
		alts = append(alts, t.ReciterName)
	}
	return append(parts, metaPart{alts: alts, prio: 1})
}

func cardGeom(r Rect) (Rect, Rect) {
	inset := 0
	if r.W >= 44 {
		inset = 1
	}
	card := Rect{r.X + inset, r.Y, max(r.W-2*inset, 0), r.H}
	inner := Rect{card.X + 3, card.Y + 1, max(card.W-6, 0), max(card.H-2, 0)}
	return card, inner
}

func heroGap(width int) int {
	if width >= 100 {
		return 2
	}
	return 1
}

func (m *Model) drawPlayerBar(buf *Buffer, r Rect, hits *Hits) {
	if r.H <= 0 || r.W <= 0 {
		return
	}
	fill(buf, r, sw(theme.Text, theme.Bg0))
	state := m.barState()
	if state == barIdle {
		qw := m.drawQueueBadge(buf, r.Right()-1, r.Y, hits)
		put(buf, r.X+1, r.Y, tr("Belum ada yang diputar", "Nothing playing"), fgs(theme.Dim), max(r.W-(qw+3), 0))
		return
	}
	if r.H < 3 {
		m.drawLine(buf, r, state, hits)
		return
	}
	card, inner := cardGeom(r)
	fill(buf, card, sw(theme.Text, theme.BarBg))
	if card.X > r.X && theme.Rich() && !theme.ASCII() {
		sx := card.Right()
		for y := r.Y + 1; y < r.Bottom(); y++ {
			put(buf, sx, y, "▄", sw(theme.BarShadow, theme.Bg0), 1)
		}
	}
	border := sw(theme.BarBorder, theme.BarBg)
	if state == barError {
		border = sw(theme.Danger, theme.BarBg)
	}
	frame(buf, card, border)
	drawBorderTitle(buf, card, state, hits)
	if inner.W < 8 || inner.H <= 0 {
		return
	}
	if state == barError {
		m.drawError(buf, inner, hits)
		return
	}
	compactRows := inner.H < 4
	narrow := inner.W < 50
	y0 := inner.Y
	gap := heroGap(inner.W)
	tb := m.transport(state, !narrow)
	tw := btnsW(tb, gap)
	tx := inner.X + max(inner.W-tw, 0)/2
	clusterEnd := tx + tw
	var rightStart int
	switch {
	case narrow && compactRows:
		qw := m.drawQueueBadge(buf, inner.Right(), y0, hits)
		rightStart = inner.Right() - qw - 1
	case narrow:
		rightStart = inner.Right()
	case compactRows:
		qw := m.drawQueueBadge(buf, inner.Right(), y0, hits)
		rs := inner.Right() - qw
		minID := min(18, inner.W/2)
		if room := rs - (inner.X + minID + 2); room > 0 {
			if bw := m.drawBadge(buf, max(rs-1, 0), y0, max(room-1, 0), true); bw > 0 {
				rs = max(rs-(bw+1), 0)
			}
		}
		rightStart = rs
	default:
		rightStart = m.drawRight(buf, inner, y0, state, inner.X+14, true, hits)
	}
	m.drawIdentity(buf, inner, y0, state, rightStart, narrow, hits)
	if inner.H < 2 {
		return
	}
	y1 := y0 + 1
	m.drawBtns(buf, tx, y1, tb, gap, hits)
	if compactRows && !narrow {
		m.drawRight(buf, inner, y1, state, clusterEnd+3, true, hits)
	}
	if inner.H < 3 {
		return
	}
	m.progressRow(buf, Rect{inner.X, y0 + 2, inner.W, 1}, state, hits)
	if compactRows {
		return
	}
	m.drawMetaRow(buf, inner, y0+3, state, narrow, hits)
}

func (m *Model) drawError(buf *Buffer, inner Rect, hits *Hits) {
	first, rest := m.errorText()
	ds := sw(theme.Danger, theme.BarBg).With(ModBold)
	put(buf, inner.X, inner.Y, "! "+first, ds, inner.W)
	label := tr("coba lagi", "retry")
	px := max(inner.Right()-pillW(label), 0)
	retry := Hit{Type: HitCtrl, Ctrl: CtrlRetry}
	if inner.H >= 2 {
		y2 := inner.Y + 1
		put(buf, inner.X, y2, rest, sw(theme.Text2, theme.BarBg), max(px-(inner.X+2), 0))
		m.pill(buf, px, y2, label, pillDanger, &retry, hits)
		return
	}
	put(buf, inner.X, inner.Y, "! "+first, ds, max(px-(inner.X+1), 0))
	m.pill(buf, px, inner.Y, label, pillDanger, &retry, hits)
}

func (m *Model) drawIdentity(buf *Buffer, inner Rect, y int, state barStateKind, rightStart int, narrow bool, hits *Hits) {
	titleSt := sw(theme.Text, theme.BarBg).With(ModBold)
	limit := rightStart
	if !narrow {
		limit = max(rightStart-2, 0)
	}
	limit = max(limit, inner.X)
	maxW := limit - inner.X
	title, ar, _, ok := m.trackTitle()
	if state == barIdle || !ok {
		tw := put(buf, inner.X, y, tr("Pemutar", "Player"), titleSt, maxW)
		hits.push(Rect{inner.X, y, max(tw, 1), 1}, Hit{Type: HitNowPlaying})
		return
	}
	arW := displayWidth(ar)
	titleMax := maxW
	if narrow && arW > 0 {
		if want := max(maxW-(arW+2), 0); displayWidth(title) <= want {
			titleMax = want
		}
	}
	tw := put(buf, inner.X, y, title, titleSt, titleMax)
	end := inner.X + tw
	if arW > 0 {
		ax := inner.X + tw + 2
		if narrow {
			ax = max(limit-arW, 0)
		}
		if ax > inner.X+tw && ax+arW <= limit {
			put(buf, ax, y, ar, sw(theme.Gold, theme.BarBg), arW)
			end = ax + arW
		}
	}
	hits.push(Rect{inner.X, y, end - inner.X, 1}, Hit{Type: HitNowPlaying})
}

// drawRight draws the chips and volume right-aligned; it returns where the
// zone starts (inner.Right() when empty).
func (m *Model) drawRight(buf *Buffer, inner Rect, y int, state barStateKind, leftLimit int, wantChips bool, hits *Hits) int {
	rw := inner.W
	segs := 0
	if rw >= 100 {
		segs = 8
	} else if rw >= 70 {
		segs = 6
	}
	showVol := state != barLoading && rw >= 50
	_, hasAmbient := m.ambientSource()
	var ch []barBtn
	switch {
	case wantChips && rw >= 90 && state != barIdle && state != barLoading:
		ch = m.barChips()
	case hasAmbient:
		if c, ok := m.ambientChip(); ok {
			ch = []barBtn{c}
		}
	}
	const gap = 3
	total := func() int {
		vw, cw := 0, 0
		if showVol {
			vw = m.volumeW(segs)
		}
		if len(ch) > 0 {
			cw = btnsW(ch, 1)
			if showVol {
				cw += gap
			}
		}
		return vw + cw
	}
	for {
		n := total()
		if n == 0 || inner.Right()-n >= leftLimit {
			break
		}
		switch {
		case len(ch) > 1 && hasAmbient:
			ch = append(ch[:len(ch)-2], ch[len(ch)-1])
		case len(ch) > 0:
			ch = ch[:len(ch)-1]
		case segs > 0:
			segs = 0
		case showVol:
			showVol = false
		}
		if n == total() {
			break
		}
	}
	n := total()
	if n == 0 {
		return inner.Right()
	}
	start := inner.Right() - n
	x := start
	if len(ch) > 0 {
		x += m.drawBtns(buf, x, y, ch, 1, hits)
		if showVol {
			x += gap
		}
	}
	if showVol {
		m.drawVolume(buf, x, y, segs, hits)
	}
	return start
}

func (m *Model) drawMetaRow(buf *Buffer, inner Rect, y int, state barStateKind, narrow bool, hits *Hits) {
	qw := m.drawQueueBadge(buf, inner.Right(), y, hits)
	right := max(inner.Right()-(qw+1), 0)
	ms := sw(theme.Text2, theme.BarBg)
	if state == barIdle {
		meta := fitMeta(m.metaParts(state, inner.W), max(right-(inner.X+1), 0))
		put(buf, inner.X, y, meta, sw(theme.Dim, theme.BarBg), max(right-inner.X, 0))
		return
	}
	if narrow {
		room := max(right-(inner.X+1), 0)
		if bw := m.drawBadge(buf, inner.X, y, room, false); bw == 0 {
			put(buf, inner.X, y, fitMeta(m.metaParts(state, inner.W), room), ms, room)
		}
		return
	}
	room := max(right-(inner.X+28+2), 0)
	bw := m.drawBadge(buf, right, y, room, true)
	lim := right
	if bw > 0 {
		lim = right - bw - 2
	}
	budget := max(lim-inner.X, 0)
	put(buf, inner.X, y, fitMeta(m.metaParts(state, inner.W), budget), ms, budget)
}

func (m *Model) drawLine(buf *Buffer, r Rect, state barStateKind, hits *Hits) {
	fill(buf, r, sw(theme.Text, theme.BarBg))
	y := r.Y
	q := m.queueLabel()
	qw := pillW(q)
	tb := m.transport(state, false)
	tw := btnsW(tb, 1)
	rightW := tw + 1 + qw + 1
	cx := max(r.Right()-rightW, 0)
	titleW := max(cx-(r.X+2), 0)
	title, extra := tr("Belum ada yang diputar", "Nothing playing"), ""
	if state == barError {
		first, _ := m.errorText()
		title = "! " + first
	} else if tt, _, _, ok := m.trackTitle(); ok {
		switch state {
		case barLoading:
			extra = loadingIcon() + " " + tr("memuat…", "loading…")
		case barPaused:
			extra = tr("jeda", "paused")
		default:
			if m.status != nil {
				extra = shortTime(m.status.Position, m.status.HasPos)
			} else {
				extra = shortTime(0, false)
			}
		}
		title = icon(theme.IconNote) + " " + tt
	}
	ts := sw(theme.Text, theme.BarBg).With(ModBold)
	switch state {
	case barError:
		ts = sw(theme.Danger, theme.BarBg).With(ModBold)
	case barIdle:
		ts = sw(theme.Dim, theme.BarBg)
	}
	tw0 := put(buf, r.X+1, y, title, ts, titleW)
	if rest := titleW - (tw0 + 1); rest > 5 && extra != "" {
		put(buf, r.X+2+tw0, y, extra, sw(theme.Text2, theme.BarBg), rest)
	}
	hits.push(Rect{r.X, y, titleW + 1, 1}, Hit{Type: HitNowPlaying})
	if r.W < rightW+4 {
		return
	}
	x := cx + m.drawBtns(buf, cx, y, tb, 1, hits) + 1
	x += put(buf, x, y, " "+q+" ", sw(theme.BadgeQueueFg, theme.BadgeQueueBg), qw)
	hits.push(Rect{x - qw, y, qw, 1}, Hit{Type: HitCtrl, Ctrl: CtrlQueue})
}
