package tui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"strconv"
	"strings"

	"github.com/ohp1x/saleh-cli/internal/names"
	"github.com/ohp1x/saleh-cli/internal/rtl"
)

const paletteMax = 60

type palItem struct {
	label string
	hint  string
	group string
	run   func(m *Model)
}

type palCommand struct {
	id  string
	key string
	run func(m *Model)
}

var palCommands = []palCommand{
	{"play", "Space", (*Model).togglePause},
	{"next", ">", (*Model).next},
	{"prev", "<", (*Model).prevTrack},
	{"stop", "S", (*Model).stop},
	{"repeat", "r", (*Model).cycleRepeat},
	{"shuffle", "s", (*Model).shuffleQueue},
	{"mute", "M", (*Model).toggleMute},
	{"speed", "V", (*Model).cycleSpeed},
	{"sleep", "T", (*Model).cycleSleep},
	{"ambient", "B", func(m *Model) { m.overlay = OverlayAmbient }},
	{"drawer", "q", func(m *Model) { m.overlay = OverlayDrawer }},
	{"nowplaying", "n", func(m *Model) { m.setSection(SecNowPlaying) }},
	{"continue", "c", (*Model).continueLast},
	{"lang", "L", (*Model).toggleLang},
	{"help", "?", func(m *Model) { m.overlay, m.helpScroll = OverlayHelp, 0 }},
	{"theme", "", (*Model).openThemePicker},
	{"theme_next", "Ctrl+T", func(m *Model) { m.stepTheme(1) }},
	{"theme_prev", "", func(m *Model) { m.stepTheme(-1) }},
	{"theme_reload", "", (*Model).reloadThemes},
	{"refresh", "", func(m *Model) { m.refreshCatalog() }},
	{"quit", "Q", func(m *Model) { m.quitting = true }},
}

func (m *Model) openPalette() {
	m.overlay = OverlayPalette
	m.pal = paletteState{}
}

func (m *Model) refreshCatalog() {
	if !m.catLoading {
		m.catLoading = true
		m.pendingCmd = loadCatalog(true)
		m.flash(t("tui.loading"))
	}
}

func matches(q string, hay ...string) bool {
	return q == "" || names.Match(q, hay...)
}

// paletteItems lists the entries for the current query.
func (m *Model) paletteItems() []palItem {
	q := strings.TrimSpace(m.pal.query)
	mode := ""
	if q != "" && strings.ContainsRune(">@#:", rune(q[0])) {
		mode, q = q[:1], strings.TrimSpace(q[1:])
	}
	var out []palItem
	add := func(it palItem) bool {
		out = append(out, it)
		return len(out) < paletteMax
	}
	if mode == ":" {
		return m.readItems(q)
	}
	if mode == "" && q == "" {
		for _, f := range m.lib.Recent[:min(5, len(m.lib.Recent))] {
			a := libAction(f)
			add(palItem{label: recentIcon() + f.Title, hint: kindLabel(f.Kind), group: t("tui.recent"), run: func(m *Model) { m.runAction(BHome, a, true) }})
		}
	}
	if mode == "" || mode == ">" {
		for _, s := range sections {
			s := s
			if matches(q, s.Label(), s.key()) && !add(palItem{label: s.Label(), hint: strconv.Itoa(int(s) + 1), group: t("tui.pal.sections"), run: func(m *Model) { m.setSection(s) }}) {
				return out
			}
		}
		for _, c := range palCommands {
			c := c
			label := t("pal." + c.id)
			if matches(q, label, c.id) && !add(palItem{label: label, hint: c.key, group: t("tui.pal.commands"), run: c.run}) {
				return out
			}
		}
		if mode == ">" {
			return out
		}
	}
	if mode == "" || mode == "@" {
		for i := range m.cat.Reciters {
			r := &m.cat.Reciters[i]
			hay := append([]string{r.Name, strconv.FormatInt(r.ID, 10)}, r.NameOtherLanguages...)
			if (q != "" || mode == "@") && matches(q, hay...) {
				id := r.ID
				if !add(palItem{label: r.Name, hint: country(r), group: t("tui.reciters"), run: func(m *Model) { m.showReciter(id) }}) {
					return out
				}
			}
		}
		if mode == "@" {
			return out
		}
	}
	if mode == "" || mode == "#" {
		for _, s := range m.cat.Surahs {
			if (q != "" || mode == "#") && matches(q, s.Transliteration, strconv.Itoa(s.ID), s.Translation, surahMeaning(m.cat, s.ID), s.NameArabic) {
				n := s.ID
				label := fmt.Sprintf("%3d %s  %s", s.ID, s.Transliteration, rtl.ShapeText(s.NameArabic, m.rtl))
				if !add(palItem{label: label, hint: surahMeaning(m.cat, s.ID), group: t("tui.surahs"), run: func(m *Model) { m.showSurah(n) }}) {
					return out
				}
			}
		}
		if mode == "#" {
			return out
		}
	}
	if q == "" {
		return out
	}
	for _, c := range m.cat.SurahCollections {
		if matches(q, c.Title, c.Slug, c.Subtitle) {
			slug := c.Slug
			if !add(palItem{label: c.Title, hint: t("tui.nTracks", c.TrackCount), group: t("tui.collections"), run: func(m *Model) { m.showCollection(slug) }}) {
				return out
			}
		}
	}
	for _, g := range m.cat.ReciterCollections {
		if matches(q, g.Title, g.Slug) {
			slug := g.Slug
			if !add(palItem{label: g.Title, hint: t("tui.nListed", len(g.ReciterIDs)), group: t("tui.groups"), run: func(m *Model) { m.showGroup(slug) }}) {
				return out
			}
		}
	}
	for _, s := range m.cat.AudioStories {
		if matches(q, s.Title, s.Slug) {
			id := s.ID
			if !add(palItem{label: s.Title, hint: t("tui.stories"), group: t("tui.stories"), run: func(m *Model) { m.playStory(id) }}) {
				return out
			}
		}
	}
	for _, th := range m.themes.Themes {
		if matches(q, th.Name, th.ID) {
			th := th
			if !add(palItem{label: th.Name + " " + th.Kind.Icon(), hint: t("tui.pal.theme"), group: t("tui.pal.themes"), run: func(m *Model) { m.applyTheme(th, true); m.flash(t("tui.theme", th.Name)) }}) {
				return out
			}
		}
	}
	return out
}

// readItems parses ":surah[:ayah]".
func (m *Model) readItems(q string) []palItem {
	parts := strings.FieldsFunc(q, func(r rune) bool { return r == ':' || r == ' ' || r == '.' })
	if len(parts) == 0 {
		return []palItem{{label: t("tui.pal.readHint"), group: t("tui.pal.read")}}
	}
	n, err := strconv.Atoi(parts[0])
	s := m.cat.Surah(n)
	if err != nil || s == nil {
		return []palItem{{label: t("tui.pal.readHint"), group: t("tui.pal.read")}}
	}
	ayah := 0
	if len(parts) > 1 {
		if a, err := strconv.Atoi(parts[1]); err == nil && a >= 1 && a <= s.TotalVerses {
			ayah = a
		}
	}
	label := fmt.Sprintf("%d %s", s.ID, s.Transliteration)
	if ayah > 0 {
		label += fmt.Sprintf(" : %d", ayah)
	}
	return []palItem{{label: label, hint: t("tui.nAyahs", s.TotalVerses), group: t("tui.pal.read"), run: func(m *Model) {
		m.openReading(n)
		if ayah > 0 {
			m.text.cursor = ayah - 1
			m.text.follow = false
		}
	}}}
}

func (m *Model) paletteKey(k tea.KeyMsg) {
	items := m.paletteItems()
	switch k.String() {
	case "esc", "ctrl+p":
		m.overlay = OverlayNone
		return
	case "up", "ctrl+k":
		m.pal.list.select_(max(m.pal.list.Sel-1, 0))
		return
	case "down", "ctrl+j", "tab":
		m.pal.list.select_(min(m.pal.list.Sel+1, max(len(items)-1, 0)))
		return
	case "enter":
		if m.pal.list.Sel < len(items) && items[m.pal.list.Sel].run != nil {
			m.overlay = OverlayNone
			items[m.pal.list.Sel].run(m)
		}
		return
	case "backspace":
		if r := []rune(m.pal.query); len(r) > 0 {
			m.pal.query = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.pal.query = ""
	case " ":
		m.pal.query += " "
	default:
		if k.Type == tea.KeyRunes {
			m.pal.query += string(k.Runes)
		} else {
			return
		}
	}
	m.pal.list = listState{}
}
