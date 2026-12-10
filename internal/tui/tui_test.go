package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/quranify"
)

func testCatalog() *quranify.Catalog {
	c := &quranify.Catalog{}
	for n := 1; n <= 114; n++ {
		c.Surahs = append(c.Surahs, quranify.Surah{ID: n, NameArabic: "الفاتحة", Transliteration: fmt.Sprintf("Surah %d", n),
			Translation: "Opening", RevelationType: "Meccan", TotalVerses: 7})
	}
	c.Surahs[0].Transliteration = "Al-Fatihah"
	c.Surahs[17].Transliteration = "Al-Kahf"
	c.Reciters = []quranify.Reciter{
		{ID: 92, Name: "Yasser Al-Dosari", CountryName: "Saudi Arabia", Access: "stream", InMainIndex: true, SurahNumbers: []int{1, 2}},
		{ID: 1040, Name: "Ismail Annuri", CountryName: "", Access: "none", InMainIndex: true},
	}
	c.SurahCollections = []quranify.SurahCollection{{Slug: "sleep", Title: "Sleep", Subtitle: "Calm", TrackCount: 3}}
	c.ReciterCollections = []quranify.ReciterCollection{{Slug: "top", Title: "Top Reciters", ReciterIDs: []int64{92}}}
	c.AudioStories = []quranify.Story{{ID: 7, Title: "Story of Yusuf", Slug: "yusuf"}}
	return c
}

func testModel(t *testing.T, lang string) *Model {
	t.Helper()
	dir := t.TempDir()
	s := config.Default()
	s.UILang = lang
	s.OutDir = filepath.Join(dir, "out")
	m := New(Options{Settings: s, Catalog: testCatalog(), SettingsPath: filepath.Join(dir, "settings.json"),
		LibraryPath: filepath.Join(dir, "library.json"), Mouse: true})
	t.Cleanup(func() { i18n.Set(i18n.EN) })
	return m
}

func TestTimeAndSpeedLabels(t *testing.T) {
	cases := map[string]string{
		shortTime(21.4, true):         "0:21",
		shortTime(3725, true):         "1:02:05",
		shortTime(0, false):           "--:--",
		remaining(21, true, 55, true): "−0:34",
		speedLabel(1.0):               "1.0×",
		speedLabel(1.25):              "1.25×",
		speedLabel(0.75):              "0.75×",
		speedLabel(1.5) + "|":         "1.5×|",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestTruncateAndFit(t *testing.T) {
	if got := truncateEllipsis("hello world", 8); got != "hello w…" {
		t.Errorf("truncate: %q", got)
	}
	if got := truncateEllipsis("abc", 1); got != "…" {
		t.Errorf("truncate 1: %q", got)
	}
	if got := truncateEllipsis("abc", 0); got != "" {
		t.Errorf("truncate 0: %q", got)
	}
	if got := padLeft("ab", 4); got != "  ab" {
		t.Errorf("padLeft: %q", got)
	}
	if got := fitParts([]string{"a", "bb", "ccc"}, 6, " "); got != "a bb" {
		t.Errorf("fitParts: %q", got)
	}
	if got := fitParts([]string{"toolong"}, 4, " "); got != "too…" {
		t.Errorf("fitParts long: %q", got)
	}
	parts := []Hint{{"Enter", "buka"}, {"p", "putar"}, {"Q", "keluar"}}
	for w, n := range map[int]int{12: 0, 14: 1, 100: 3} {
		if got := len(fitHints(parts, w)); got != n {
			t.Errorf("fitHints(%d) = %d, want %d", w, got, n)
		}
	}
}

func TestChromeBreakpoints(t *testing.T) {
	check := func(w, h, player, nav, hint int) {
		c := chrome(w, h)
		if c.PlayerH != player || c.NavH != nav || c.HintH != hint {
			t.Errorf("chrome(%d,%d) = %+v", w, h, c)
		}
	}
	check(140, 42, 6, 0, 1)
	check(64, 30, 6, 1, 1)
	check(40, 12, 1, 0, 0)
	if chrome(100, 20).PlayerH != 5 || chrome(100, 15).PlayerH != 1 {
		t.Error("player heights")
	}
	if widthClass(140) != WidthXL || widthClass(120) != WidthL || widthClass(64) != WidthM || widthClass(40) != WidthS {
		t.Error("width classes")
	}
}

func TestColumnsDropByPriority(t *testing.T) {
	cols := []Col{col(4, false, 0), col(10, true, 0), rcol(8, false, 1), col(10, true, 2), col(5, false, 3)}
	sum := func(w []int) (s int) {
		for _, x := range w {
			s += x
		}
		return
	}
	w := fitColumns(cols, 60, 1)
	if sum(w)+4 != 60 {
		t.Errorf("fill: %v", w)
	}
	w = fitColumns(cols, 30, 1)
	if w[4] != 0 || w[3] != 0 || w[2] == 0 || sum(w) > 30 {
		t.Errorf("drop: %v", w)
	}
	w = fitColumns(cols, 10, 1)
	if w[2] != 0 || sum(w) > 10 {
		t.Errorf("narrow: %v", w)
	}
}

func TestHitsLayersAndTables(t *testing.T) {
	h := newHits()
	h.push(Rect{0, 0, 10, 1}, Hit{Type: HitSection, N: 0})
	h.push(Rect{10, 0, 10, 1}, Hit{Type: HitSection, N: 1})
	h.push(Rect{8, 0, 6, 1}, Hit{Type: HitPalette})
	if k, _ := h.at(3, 0); k.Type != HitSection || k.N != 0 {
		t.Errorf("at(3,0) = %+v", k)
	}
	if k, _ := h.at(12, 0); k.Type != HitPalette {
		t.Errorf("at(12,0) = %+v", k)
	}
	if _, ok := h.at(0, 2); ok {
		t.Error("miss expected")
	}
	h.push(Rect{0, 0, 40, 10}, Hit{Type: HitAbsorb})
	if k, _ := h.at(3, 0); k.Type != HitAbsorb {
		t.Error("absorb should cover")
	}
	area := Rect{0, 5, 40, 10}
	for y, want := range map[int]int{6: -1, 5: -1, 7: 3, 13: 9, 14: -1} {
		got, ok := tableRowIndex(area, 3, 1, true, 1, 20, y)
		if !ok {
			got = -1
		}
		if got != want {
			t.Errorf("row at y=%d: %d, want %d", y, got, want)
		}
	}
	h = newHits()
	h.push(Rect{10, 20, 11, 1}, Hit{Type: HitProgress})
	if k, _ := h.at(15, 20); k.Type != HitProgress || k.Ratio != 0.5 {
		t.Errorf("progress = %+v", k)
	}
	h.push(Rect{0, 0, 5, 1}, Hit{Type: HitVolume, Max: 5})
	if k, _ := h.at(4, 0); k.Level != 5 || k.Max != 5 {
		t.Errorf("volume = %+v", k)
	}
}

func TestViewOffsetIsStickyAndWheelMovesIt(t *testing.T) {
	h := newHits()
	l := ListSurList
	steps := []struct {
		sel, n, want int
		scroll       int
	}{{0, 114, 0, 0}, {113, 114, 84, 0}, {100, 114, 84, -3}, {100, 114, 81, 0}}
	for _, s := range steps {
		if got := h.viewOffset(l, s.sel, s.n, 30); got != s.want {
			t.Errorf("viewOffset(%d) = %d, want %d", s.sel, got, s.want)
		}
		if s.scroll != 0 {
			h.scrollView(l, s.scroll)
		}
	}
	if h.scrollView(ListQari, 3) {
		t.Error("an undrawn list cannot scroll")
	}
}

func TestPalettePrefixes(t *testing.T) {
	m := testModel(t, "id")
	all := m.paletteItems("")
	found := false
	for _, it := range all {
		if it.kind.kind == palSection && it.kind.tab == TabHome {
			found = true
		}
	}
	if !found {
		t.Error("sections missing from the empty palette")
	}
	for _, it := range m.paletteItems("@yasser") {
		if it.kind.kind != palReciter {
			t.Errorf("@ returned %+v", it)
		}
	}
	if s := m.paletteItems("#kahf"); len(s) == 0 || s[0].kind.n != 18 {
		t.Errorf("#kahf = %+v", s)
	}
	if c := m.paletteItems(">keluar"); len(c) == 0 || c[0].kind.cmd != "quit" {
		t.Errorf(">keluar = %+v", c)
	}
	if r := m.paletteItems(":2:255"); len(r) != 1 || r[0].kind.n != 2 || r[0].kind.ayah != 255 {
		t.Errorf(":2:255 = %+v", r)
	}
	if len(m.paletteItems(":999")) != 0 {
		t.Error(":999 should be empty")
	}
}

// TestRenderEverySizeAndScreen draws every section and overlay at the
// reference sizes in both languages.
func TestRenderEverySizeAndScreen(t *testing.T) {
	sizes := [][2]int{{140, 42}, {120, 36}, {100, 30}, {80, 24}, {60, 15}, {40, 12}, {30, 8}}
	for _, lang := range []string{"en", "id"} {
		m := testModel(t, lang)
		screens := []func(){
			func() { m.setTab(TabHome) },
			func() { m.setTab(TabReciter) },
			func() { m.onKey(key("enter")) },
			func() { m.setTab(TabSurah) },
			func() { m.showKol(kolKoleksi) },
			func() { m.showKol(kolGrup) },
			func() { m.showKol(kolCerita) },
			func() { m.showKol(kolMP3) },
			func() { m.showKol(kolKatalog) },
			func() { m.setTab(TabPustaka); m.pusSub = pusQueue },
			func() { m.pusSub = pusDownloads },
			func() { m.setTab(TabSettings) },
			func() { m.setTab(TabNowPlaying) },
			func() { m.openReading(1, 0) },
			func() { m.overlay = OverlayHelp },
			func() { m.openPalette("") },
			func() { m.overlay = OverlayDrawer },
			func() { m.openAmbient() },
			func() { m.openThemePicker() },
		}
		for i, open := range screens {
			m.overlay = OverlayNone
			open()
			for _, sz := range sizes {
				buf := m.draw(sz[0], sz[1])
				lines := strings.Split(buf.Text(), "\n")
				if len(lines) != sz[1] {
					t.Fatalf("%s screen %d at %v: %d lines", lang, i, sz, len(lines))
				}
				for _, l := range lines {
					if w := displayWidth(l); w > sz[0] {
						t.Fatalf("%s screen %d at %v: line too wide (%d): %q", lang, i, sz, w, l)
					}
				}
			}
		}
	}
}

func TestTabClickAndKeys(t *testing.T) {
	m := testModel(t, "en")
	m.draw(120, 36)
	r, ok := m.hits.rectOf(Hit{Type: HitSection, N: 2})
	if !ok {
		t.Fatal("no Surah tab region")
	}
	m.onMouse(mouseEv{x: r.X, y: r.Y, action: "down", left: true})
	if m.tab != TabSurah {
		t.Errorf("tab = %v after click", m.tab)
	}
	m.onKey(key("6"))
	if m.tab != TabSettings {
		t.Errorf("tab = %v after 6", m.tab)
	}
	m.onKey(key("?"))
	if m.overlay != OverlayHelp {
		t.Error("? should open help")
	}
	m.onKey(key("x"))
	if m.overlay != OverlayNone {
		t.Error("any key closes help")
	}
	m.onKey(keyEv{code: "p", ctrl: true})
	if m.overlay != OverlayPalette {
		t.Error("Ctrl+P opens the palette")
	}
	m.onKey(key("Q"))
	if m.quit || m.palette.query != "Q" {
		t.Error("typing in the palette must not quit")
	}
}

func TestHomeVerticalMovesBetweenSections(t *testing.T) {
	m := testModel(t, "en")
	b := m.b(BHome)
	groups := homeGroups(b.Rows)
	if len(groups) < 2 {
		t.Skip("home has a single section with the test catalog")
	}
	b.Selected = groups[0][0]
	m.homeVertical(1, 100)
	if b.Selected != groups[1][0] {
		t.Errorf("down from the first section went to %d, want %d", b.Selected, groups[1][0])
	}
	m.homeVertical(-1, 100)
	if b.Selected != groups[0][0] {
		t.Errorf("up went to %d", b.Selected)
	}
}

func TestListNav(t *testing.T) {
	sel := 0
	listNav("end", &sel, 20)
	if sel != 19 {
		t.Errorf("end = %d", sel)
	}
	listNav("pgup", &sel, 20)
	if sel != 9 {
		t.Errorf("pgup = %d", sel)
	}
	listNav("down", &sel, 0)
	if sel != 0 {
		t.Errorf("down on empty = %d", sel)
	}
}
