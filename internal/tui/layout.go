package tui

import "strings"

// Minimum terminal size.
const (
	MinCols  = 40
	MinRows  = 12
	wideCols = 100
	xlCols   = 140
)

// tooSmall reports whether the terminal cannot fit the interface.
func tooSmall(w, h int) bool { return w < MinCols || h < MinRows }

// WidthClass buckets the terminal width.
type WidthClass int

// Width classes: S 40–59, M 60–99, L 100–139, XL ≥140.
const (
	ClassS WidthClass = iota
	ClassM
	ClassL
	ClassXL
)

func widthClass(w int) WidthClass {
	switch {
	case w >= xlCols:
		return ClassXL
	case w >= wideCols:
		return ClassL
	case w >= 60:
		return ClassM
	}
	return ClassS
}

// Chrome is the row budget of the fixed parts of the screen.
type Chrome struct{ Top, Player, Nav, Hint int }

// Body is the height left for content.
func (c Chrome) Body(h int) int { return max(h-c.Top-c.Player-c.Nav-c.Hint, 0) }

func chrome(w, h int) Chrome {
	player := 6
	switch {
	case h < 16:
		player = 1
	case h < 24:
		player = 5
	}
	c := Chrome{Top: 1, Player: player}
	if w < wideCols && h >= 14 {
		c.Nav = 1
	}
	if h >= 18 {
		c.Hint = 1
	}
	return c
}

// Col describes a table column: minimum width, whether it grows, and its
// priority (0 never drops; higher drops first).
type Col struct {
	Min   int
	Flex  bool
	Prio  int
	Right bool
}

// fitColumns returns column widths (0 = hidden) that fit width with gap
// cells between columns.
func fitColumns(cols []Col, width, gap int) []int {
	keep := make([]bool, len(cols))
	for i := range keep {
		keep[i] = true
	}
	need := func() int {
		n, sum := 0, 0
		for i, c := range cols {
			if keep[i] {
				n++
				sum += c.Min
			}
		}
		return sum + gap*max(n-1, 0)
	}
	for need() > width {
		drop := -1
		for i, c := range cols {
			if keep[i] && c.Prio > 0 && (drop < 0 || c.Prio >= cols[drop].Prio) {
				drop = i
			}
		}
		if drop < 0 {
			break
		}
		keep[drop] = false
	}
	out := make([]int, len(cols))
	var flex []int
	for i, c := range cols {
		if keep[i] {
			out[i] = c.Min
			if c.Flex {
				flex = append(flex, i)
			}
		}
	}
	used := need()
	if extra := width - used; extra > 0 && len(flex) > 0 {
		each := extra / len(flex)
		for _, i := range flex {
			out[i] += each
		}
		out[flex[0]] += extra - each*len(flex)
	}
	if used > width {
		over := used - width
		order := append(append([]int{}, flex...), func() []int {
			a := make([]int, len(cols))
			for i := range a {
				a[i] = i
			}
			return a
		}()...)
		for _, i := range order {
			if over == 0 {
				break
			}
			cut := min(max(out[i]-1, 0), over)
			out[i] -= cut
			over -= cut
		}
	}
	return out
}

// fitParts joins parts with sep while they fit.
func fitParts(parts []string, width int, sep string) string {
	if width <= 0 {
		return ""
	}
	var out []string
	used := 0
	for _, p := range parts {
		if p == "" {
			continue
		}
		need := width0(p)
		if len(out) > 0 {
			need += width0(sep)
		}
		if used+need > width {
			break
		}
		out = append(out, p)
		used += need
	}
	if len(out) == 0 {
		for _, p := range parts {
			if p != "" {
				return truncate(p, width)
			}
		}
		return ""
	}
	return strings.Join(out, sep)
}

func width0(s string) int { return width(s) }

// Hint is a key and what it does.
type Hint struct{ Key, Action string }

func h(key, action string) Hint { return Hint{key, t("hint." + action)} }

// fitHints keeps the hints that fit in width.
func fitHints(parts []Hint, w int) []Hint {
	used := 0
	var out []Hint
	for _, p := range parts {
		n := width(p.Key) + 1 + width(p.Action) + 3
		if used+n > w {
			break
		}
		used += n
		out = append(out, p)
	}
	return out
}

// HelpGroup is a titled list of key bindings.
type HelpGroup struct {
	Title string
	Keys  []Hint
}

func help(key, desc string) Hint { return Hint{key, t("help." + desc)} }

func fullHelp() []HelpGroup {
	return []HelpGroup{
		{t("help.navigation"), []Hint{
			help("1–6 / F1–F6", "sections"),
			help("n", "nowPlaying"),
			help("q", "drawer"),
			help("Ctrl+P", "palette"),
			help("/", "filter"),
			help("Tab / Shift+Tab", "pane"),
			help("Enter / Esc", "openBack"),
			help("[ ]", "subtab"),
			help("L", "language"),
			help("Ctrl+T", "nextTheme"),
			help("?", "help"),
			help("Q / Ctrl+Q / Ctrl+C", "quit"),
		}},
		{t("help.playback"), []Hint{
			{t("key.space"), t("help.playPause")},
			help("← →", "seekShift"),
			help(", .", "seek"),
			help("< >", "tracks"),
			help("+ −", "volume"),
			help("M", "mute"),
			help("B", "ambient"),
			help("V", "speed"),
			help("T", "sleep"),
			help("r", "repeat"),
			help("s", "shuffle"),
			help("S", "stop"),
		}},
		{t("help.lists"), []Hint{
			help("p / P", "playAll"),
			help("a / A", "enqueue"),
			help("x", "shufflePlay"),
			help("f", "favorite"),
			help("m", "riwayah"),
			help("g o w", "filters"),
			help("t", "read"),
			help("d", "listen"),
			help("d e", "download"),
			help("l", "complete"),
		}},
		{t("help.reading"), []Hint{
			help("j k PgUp PgDn", "scroll"),
			help("[ ]", "ayah"),
			help("{ }", "otherSurah"),
			help("t", "display"),
			help("f", "follow"),
		}},
		{t("help.mouse"), []Hint{
			{t("key.click"), t("help.click")},
			{t("key.wheel"), t("help.wheel")},
			{t("key.drag"), t("help.drag")},
			{t("key.shiftDrag"), t("help.select")},
		}},
		{t("help.media"), []Hint{
			help("Play/Pause", "playPause"),
			help("Next / Prev", "tracks"),
			help("MPRIS", "mpris"),
		}},
	}
}

// listState is the selection and scroll offset of a list.
type listState struct {
	Sel, Off int
	// free is set by the mouse wheel: the view scrolls without moving the
	// selection until the selection changes again.
	free bool
}

func (l *listState) select_(i int) { l.Sel = max(i, 0); l.free = false }

// clampTo keeps the selection inside n rows.
func (l *listState) clampTo(n int) {
	if n <= 0 {
		l.Sel, l.Off = 0, 0
		return
	}
	l.Sel = min(max(l.Sel, 0), n-1)
}

// window adjusts the offset so the selection is visible in rows lines.
func (l *listState) window(n, rows int) (start, end int) {
	if rows <= 0 {
		return 0, 0
	}
	if !l.free {
		if l.Sel < l.Off {
			l.Off = l.Sel
		}
		if l.Sel >= l.Off+rows {
			l.Off = l.Sel - rows + 1
		}
	}
	l.Off = min(max(l.Off, 0), max(n-rows, 0))
	return l.Off, min(l.Off+rows, n)
}

// scroll moves the view without changing the selection.
func (l *listState) scroll(delta int) { l.Off += delta; l.free = true }
