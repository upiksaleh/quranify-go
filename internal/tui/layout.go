package tui

import (
	"strings"

	"github.com/mattn/go-runewidth"
	"github.com/rivo/uniseg"
)

// Size limits.
const (
	minCols  = 40
	minRows  = 12
	wideCols = 100
	xlCols   = 140
)

func tooSmall(w, h int) bool { return w < minCols || h < minRows }

func resizeMessage() string {
	return tr("Perbesar terminal (min. 40×12)", "Make the terminal larger (min. 40×12)")
}

func displayWidth(s string) int { return runewidth.StringWidth(s) }

// truncateEllipsis cuts s to max cells, ending with "…", never inside a
// grapheme.
func truncateEllipsis(s string, maxw int) string {
	if maxw <= 0 {
		return ""
	}
	if displayWidth(s) <= maxw {
		return s
	}
	if maxw == 1 {
		return "…"
	}
	budget := maxw - 1
	var out strings.Builder
	w := 0
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		gw := displayWidth(g.Str())
		if w+gw > budget {
			break
		}
		out.WriteString(g.Str())
		w += gw
	}
	return out.String() + "…"
}

// padTo cuts and pads s to exactly width cells.
func padTo(s string, width int) string {
	t := truncateEllipsis(s, width)
	return t + strings.Repeat(" ", max(width-displayWidth(t), 0))
}

// padLeft right-aligns s in width cells.
func padLeft(s string, width int) string {
	t := truncateEllipsis(s, width)
	return strings.Repeat(" ", max(width-displayWidth(t), 0)) + t
}

// fitParts joins parts in priority order while they fit in width; whole parts
// are dropped rather than cut.
func fitParts(parts []string, width int, sep string) string {
	if width <= 0 {
		return ""
	}
	sw := displayWidth(sep)
	used := 0
	var out []string
	for _, p := range parts {
		if p == "" {
			continue
		}
		pw := displayWidth(p)
		need := pw
		if len(out) > 0 {
			need += sw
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
				return truncateEllipsis(p, width)
			}
		}
		return ""
	}
	return strings.Join(out, sep)
}

// WidthClass is the screen width class.
type WidthClass int

// Width classes.
const (
	WidthS WidthClass = iota
	WidthM
	WidthL
	WidthXL
)

func widthClass(w int) WidthClass {
	switch {
	case w >= xlCols:
		return WidthXL
	case w >= wideCols:
		return WidthL
	case w >= 60:
		return WidthM
	}
	return WidthS
}

// Chrome is the row budget of the fixed bars; the body gets the rest.
type Chrome struct {
	TopH, PlayerH, NavH, HintH int
}

// BodyH is the height left for the body.
func (c Chrome) BodyH(h int) int { return max(h-c.TopH-c.PlayerH-c.NavH-c.HintH, 0) }

func chrome(width, height int) Chrome {
	wide := width >= wideCols
	player := 6
	if height < 16 {
		player = 1
	} else if height < 24 {
		player = 5
	}
	c := Chrome{TopH: 1, PlayerH: player}
	if !wide && height >= 14 {
		c.NavH = 1
	}
	if height >= 18 {
		c.HintH = 1
	}
	return c
}

// Col is a table column: minimum width, flexible, priority (0 is kept
// longest), right aligned.
type Col struct {
	Min   int
	Flex  bool
	Prio  int
	Right bool
}

func col(minw int, flex bool, prio int) Col  { return Col{minw, flex, prio, false} }
func rcol(minw int, flex bool, prio int) Col { return Col{minw, flex, prio, true} }

// fitColumns returns each column's width (0 hides it) to fit width with gap
// between columns; low priority columns are dropped first and the rest is
// shared by flexible columns.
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
	for i, c := range cols {
		if keep[i] {
			out[i] = c.Min
		}
	}
	used := need()
	extra := max(width-used, 0)
	var flex []int
	for i, c := range cols {
		if keep[i] && c.Flex {
			flex = append(flex, i)
		}
	}
	if len(flex) > 0 {
		each := extra / len(flex)
		for _, i := range flex {
			out[i] += each
		}
		extra -= each * len(flex)
		out[flex[0]] += extra
	}
	if used > width {
		over := used - width
		order := append([]int{}, flex...)
		for i := range cols {
			order = append(order, i)
		}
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

// Hint is a key and what it does.
type Hint struct{ Key, Action string }

// hints are the contextual key hints in priority order.
func (m *Model) hints() []Hint {
	l := tr
	if m.input != nil {
		return []Hint{{"Enter", l("selesai", "done")}, {"Esc", l("batal", "cancel")}, {"↑↓", l("pilih", "select")}}
	}
	switch m.overlay {
	case OverlayPalette:
		return []Hint{{"↑↓", l("pilih", "select")}, {"Enter", l("buka", "open")}, {"Esc", l("tutup", "close")},
			{"> @ # :", l("perintah·reciter·surah·ayat", "cmd·reciter·surah·ayah")}}
	case OverlayAmbient:
		return []Hint{{"← →", l("volume latar", "background volume")}}
	case OverlayHelp:
		return []Hint{{"Esc", l("tutup", "close")}, {"↑↓", l("gulir", "scroll")}}
	case OverlayThemePicker:
		return []Hint{{"↑↓", l("pratinjau", "preview")}, {"Enter", l("simpan", "save")}, {"Esc", l("batal", "cancel")},
			{"Ctrl+T", l("tema berikutnya", "next theme")}}
	case OverlayDrawer:
		return []Hint{{"Enter", l("putar", "play")}, {"x", l("hapus", "remove")}, {"K/J", l("geser", "move")},
			{"r", l("mode", "mode")}, {"s", l("acak", "shuffle")}, {"q", l("tutup", "close")}}
	}
	var v []Hint
	switch m.tab {
	case TabHome:
		v = []Hint{{"←↑↓→", l("pilih", "move")}, {"Enter", l("buka", "open")}, {"p", l("putar", "play")},
			{"c", l("lanjutkan", "continue")}, {"a", l("+antrean", "+queue")}, {"f", l("favorit", "favorite")}}
	case TabReciter, TabSurah:
		if m.curFocus() == FocusList {
			v = []Hint{{"↑↓", l("pilih", "move")}, {"Enter", l("buka", "open")}, {"/", l("filter", "filter")}, {"p", l("putar", "play")}}
			if m.tab == TabReciter {
				v = append(v, Hint{"g o w", l("grup·negara·riwayat", "group·country·riwayah")})
			} else {
				v = append(v, Hint{"t", l("baca", "read")})
			}
			v = append(v, Hint{"Tab", l("panel", "pane")})
		} else {
			v = []Hint{{"Enter", l("putar", "play")}, {"a", l("+antrean", "+queue")}, {"P", l("putar semua", "play all")},
				{"x", l("acak", "shuffle")}, {"f", l("favorit", "favorite")}}
			if m.tab == TabReciter {
				v = append(v, Hint{"m", l("riwayat", "riwayah")})
			} else {
				v = append(v, Hint{"t", l("baca", "read")})
			}
			v = append(v, Hint{"Esc", l("kembali", "back")})
		}
	case TabKoleksi:
		v = []Hint{{"[ ]", l("sub-tab", "sub-tab")}}
		switch m.kolSub {
		case kolMP3:
			if m.curFocus() == FocusList {
				v = append(v, Hint{"Enter", l("pilih qari", "pick reciter")}, Hint{"/", l("cari", "search")},
					Hint{"spasi", l("tandai", "mark")}, Hint{"d", l("unduh", "download")}, Hint{"l", l("lengkap", "complete")})
			} else {
				v = append(v, Hint{"Enter", l("putar", "play")}, Hint{"spasi", l("tandai", "mark")}, Hint{"e", l("rentang", "range")},
					Hint{"m", l("moshaf", "moshaf")}, Hint{"d", l("unduh", "download")}, Hint{"t", l("baca", "read")})
			}
		case kolKatalog:
			v = append(v, Hint{"{ }", l("tipe", "type")}, Hint{"Enter", l("buka", "open")})
		case kolCerita:
			v = append(v, Hint{"Enter", l("putar", "play")}, Hint{"f", l("favorit", "favorite")})
		default:
			v = append(v, Hint{"Enter", l("buka", "open")}, Hint{"p", l("putar", "play")}, Hint{"a", l("+antrean", "+queue")},
				Hint{"f", l("favorit", "favorite")})
		}
	case TabPustaka:
		v = []Hint{{"[ ]", l("sub-tab", "sub-tab")}}
		switch m.pusSub {
		case pusLibrary:
			v = append(v, Hint{"Enter", l("buka", "open")}, Hint{"p", l("putar", "play")}, Hint{"f", l("hapus favorit", "unfavorite")})
		case pusQueue:
			v = append(v, Hint{"Enter", l("putar", "play")}, Hint{"x", l("hapus", "remove")}, Hint{"K/J", l("geser", "move")},
				Hint{"C", l("kosongkan", "clear")})
		case pusDownloads:
			v = append(v, Hint{"x", l("hentikan", "stop")})
		}
	case TabSettings:
		v = []Hint{{"↑↓", l("pilih", "move")}, {"Enter", l("ubah", "change")}}
	case TabReading:
		v = []Hint{{"j/k", l("gulir", "scroll")}, {"[ ]", l("ayat", "ayah")}, {"t", l("tampilan", "display")},
			{"{ }", "surah"}, {"Esc", l("kembali", "back")}}
	case TabNowPlaying:
		v = []Hint{{"j/k", l("gulir", "scroll")}, {"[ ]", l("ayat", "ayah")}, {"t", l("tampilan", "display")},
			{"f", l("ikuti", "follow")}, {"{ }", "surah"}, {"Esc", l("kembali", "back")}}
	}
	return append(v, Hint{"spasi", l("putar/jeda", "play/pause")}, Hint{"q", l("antrean", "queue")},
		Hint{"n", l("sedang diputar", "now playing")}, Hint{"Ctrl+P", l("cari", "search")}, Hint{"Q", l("keluar", "quit")})
}

// fitHints keeps the hints that fit in width.
func fitHints(parts []Hint, width int) []Hint {
	used := 0
	var out []Hint
	for _, h := range parts {
		w := displayWidth(h.Key) + 1 + displayWidth(h.Action) + 3
		if used+w > width {
			break
		}
		used += w
		out = append(out, h)
	}
	return out
}

// HelpGroup is a titled group of the help overlay.
type HelpGroup struct {
	Title string
	Keys  []Hint
}

func fullHelp() []HelpGroup {
	l := tr
	return []HelpGroup{
		{l("Navigasi", "Navigation"), []Hint{
			{"1–6 / F1–F6", l("Beranda · Reciter · Surah · Koleksi · Pustaka · Setelan", "Home · Reciter · Surah · Collections · Library · Settings")},
			{"n", l("Sedang diputar", "Now playing")},
			{"q", l("Laci antrean", "Queue drawer")},
			{"Ctrl+P", l("Palet: cari apa saja (> perintah, @ reciter, # surah, : ayat)", "Palette: search anything (> cmd, @ reciter, # surah, : ayah)")},
			{"/", l("Filter daftar ini", "Filter this list")},
			{"Tab / Shift+Tab", l("Pindah panel", "Switch pane")},
			{"Enter / Esc", l("Buka / kembali", "Open / back")},
			{"[ ]", l("Sub-tab (Koleksi, Pustaka)", "Sub-tab (Collections, Library)")},
			{"L", l("Bahasa Indonesia ↔ English", "Indonesian ↔ English")},
			{"Ctrl+T", l("Tema berikutnya (langsung disimpan; Setelan › Tema)", "Next theme (saved; Settings › Theme)")},
			{"?", l("Bantuan ini", "This help")},
			{"Q / Ctrl+Q / Ctrl+C", l("Keluar", "Quit")},
		}},
		{l("Pemutaran", "Playback"), []Hint{
			{l("Spasi", "Space"), l("Putar / jeda", "Play / pause")},
			{"← →", l("Mundur / maju 10 dtk (Shift: 30)", "Seek −/+10 s (Shift: 30)")},
			{", .", l("Mundur / maju 10 dtk", "Seek −/+10 s")},
			{"< >", l("Trek sebelumnya / berikutnya", "Previous / next track")},
			{"+ −", "Volume"},
			{"M", l("Bisu / suarakan", "Mute / unmute")},
			{"B", l("Suara latar (mpv)", "Background sounds (mpv)")},
			{"V", l("Kecepatan 1.0 → 1.25 → 1.5 → 0.75× (mpv)", "Speed 1.0 → 1.25 → 1.5 → 0.75× (mpv)")},
			{"T", l("Timer tidur: mati → 15 → 30 → 60 mnt", "Sleep timer: off → 15 → 30 → 60 min")},
			{"r", l("Mode: Beruntun → Ulang 1 → Mati", "Mode: Continuous → Repeat 1 → Off")},
			{"s", l("Acak antrean berikutnya", "Shuffle upcoming")},
			{"S", "Stop"},
		}},
		{l("Daftar", "Lists"), []Hint{
			{"p / P", l("Putar / putar semua", "Play / play all")},
			{"a / A", l("Tambah ke antrean / semua", "Add to queue / all")},
			{"x", l("Putar acak", "Shuffle play")},
			{"f", l("Favorit", "Favorite")},
			{"m", l("Ganti riwayat (reciter)", "Switch riwayah (reciter)")},
			{"g o w", l("Filter grup / negara / riwayat", "Filter group / country / riwayah")},
			{"t", l("Baca surah (teks saja; Beranda: kartu Baca)", "Read surah (text only; Home: Read card)")},
			{"d", l("Beranda: Dengarkan (pilih qari)", "Home: Listen (choose reciter)")},
			{"d e", l("MP3Quran: unduh / rentang surah", "MP3Quran: download / surah range")},
		}},
		{l("Sedang diputar", "Now playing"), []Hint{
			{"j k PgUp PgDn", l("Gulir bacaan", "Scroll reading")},
			{"[ ]", l("Ayat sebelumnya / berikutnya (loncat perkiraan)", "Previous / next ayah (estimated seek)")},
			{"{ }", l("Surah lain (teks)", "Other surah (text)")},
			{"t", l("Tampilan: Arab · ID · EN", "Display: Arabic · ID · EN")},
			{"f", l("Ikuti ayat aktif (≈ perkiraan)", "Follow active ayah (≈ estimate)")},
		}},
		{l("Tetikus", "Mouse"), []Hint{
			{l("Klik", "Click"), l("Pilih; klik lagi / ganda untuk buka/putar", "Select; click again / double to open/play")},
			{l("Roda", "Wheel"), l("Gulir daftar di bawah penunjuk (seleksi tetap)", "Scroll list under pointer (selection stays)")},
			{l("Seret progres", "Drag progress"), l("Loncat (seek)", "Seek")},
			{"Shift+seret", l("Pilih teks (terminal)", "Select text (terminal)")},
		}},
		{l("Tombol media", "Media keys"), []Hint{
			{"Play/Pause", l("Putar / jeda", "Play / pause")},
			{"Next / Prev", l("Trek berikutnya / sebelumnya", "Next / previous track")},
			{"FF / Rew", l("Maju / mundur 10 dtk", "Seek +/−10 s")},
			{"Vol+ Vol− Mute", l("Volume ±5 · bisu", "Volume ±5 · mute")},
			{"OS", l("Pusat Kontrol, AirPods, MPRIS, SMTC (Setelan)", "Control Center, AirPods, MPRIS, SMTC (Settings)")},
		}},
	}
}
