package tui

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ohp1x/saleh-cli/internal/i18n"
	"github.com/ohp1x/saleh-cli/internal/quranify"
	"github.com/ohp1x/saleh-cli/internal/text"
)

func TestFitColumns(t *testing.T) {
	cols := []Col{{Min: 4}, {Min: 10, Flex: true}, {Min: 8, Prio: 2}, {Min: 6, Prio: 1}}
	got := fitColumns(cols, 40, 2)
	sum := 0
	for _, w := range got {
		sum += w
	}
	if sum+2*3 != 40 || got[1] != 40-6-4-8-6 {
		t.Fatalf("wide: %v", got)
	}
	got = fitColumns(cols, 26, 2)
	if got[2] != 0 || got[3] == 0 || got[0] != 4 {
		t.Fatalf("narrow must drop the highest priority first: %v", got)
	}
	got = fitColumns(cols, 10, 2)
	if got[2] != 0 || got[3] != 0 {
		t.Fatalf("tiny: %v", got)
	}
}

func TestHomeGrid(t *testing.T) {
	rows := []Row{{Section: true}, {}, {}, {}, {Section: true}, {}}
	pos, lines := homeGrid(rows, 2)
	if pos[1] != (gridPos{1, 0}) || pos[2] != (gridPos{1, 1}) || pos[3] != (gridPos{1 + cardH + 1, 0}) {
		t.Fatalf("cards: %v", pos)
	}
	if pos[4].line != 1+2*(cardH+1)+1 || pos[5].line != pos[4].line+1 {
		t.Fatalf("section: %v", pos)
	}
	if lines != pos[5].line+cardH+1 {
		t.Fatalf("lines = %d", lines)
	}
}

func TestAyahEstimate(t *testing.T) {
	vs := []text.Verse{{Ayah: 1, Arabic: "اا"}, {Ayah: 2, Arabic: strings.Repeat("ب", 40)}, {Ayah: 3, Arabic: "ج"}}
	if got := estimateAyah(vs, 2, 0, 100); got != 0 {
		t.Fatalf("start = %d", got)
	}
	if got := estimateAyah(vs, 2, 100, 100); got != 2 {
		t.Fatalf("end = %d", got)
	}
	if got := estimateAyah(nil, 2, 5, 100); got != -1 {
		t.Fatalf("no verses = %d", got)
	}
	prev := -1
	for p := 0.0; p <= 100; p += 0.5 {
		got := estimateAyah(vs, 2, p, 100)
		if got < prev {
			t.Fatalf("estimate went backwards at %v", p)
		}
		prev = got
	}
	for i := range vs {
		at := ayahStart(vs, 2, i, 100)
		if got := estimateAyah(vs, 2, at+0.01, 100); got != i {
			t.Fatalf("ayahStart(%d) = %v maps back to %d", i, at, got)
		}
	}
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

func testModel(t *testing.T) *Model {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("SALEH_CONFIG_DIR", dir)
	t.Setenv("SALEH_CACHE_DIR", filepath.Join(dir, "cache"))
	t.Setenv("SALEH_OFFLINE", "1")
	m := New(Options{SettingsPath: filepath.Join(dir, "settings.json"), LibraryPath: filepath.Join(dir, "library.json")})
	cat := &quranify.Catalog{
		Reciters: []quranify.Reciter{
			{ID: 92, Name: "Yasser Al-Dosari", CountryName: "Saudi Arabia", InMainIndex: true, Moshafs: []quranify.Moshaf{{ID: 92, Name: "Hafs", Server: "https://media.quranify.pro/a/92",
				SurahList: []quranify.SurahEntry{{SurahID: 5001, SurahNumber: 1}}}}},
			{ID: 1009, Name: "Reciter 1009", Access: "no_audio"},
		},
		Surahs: []quranify.Surah{{ID: 1, NameArabic: "الفاتحة", Transliteration: "Al-Fatihah", Translation: "The Opening", RevelationType: "Meccan", TotalVerses: 7},
			{ID: 2, NameArabic: "البقرة", Transliteration: "Al-Baqarah", Translation: "The Cow", RevelationType: "Medinan", TotalVerses: 286},
			{ID: 3, NameArabic: "آل عمران", Transliteration: "Ali 'Imran", Translation: "Family of Imran", RevelationType: "Medinan", TotalVerses: 200}},
		SurahCollections: []quranify.SurahCollection{{Slug: "sleep-mode", Title: "Sleep Mode", TrackCount: 1,
			Tracks: []quranify.CollectionTrack{{Title: "Al-Mulk", SurahNumber: 67, ReciterID: 92, ReciterName: "Yasser Al-Dosari"}}}},
	}
	m.Update(catalogMsg{cat: cat})
	return m
}

func render(t *testing.T, m *Model, w, h int) []string {
	t.Helper()
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	out := ansi.ReplaceAllString(m.View(), "")
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Fatalf("%dx%d: %d lines", w, h, len(lines))
	}
	for i, l := range lines {
		if got := width(l); got > w {
			t.Fatalf("%dx%d line %d is %d cells: %q", w, h, i, got, l)
		}
	}
	return lines
}

func TestViewFitsEverySize(t *testing.T) {
	m := testModel(t)
	sizes := [][2]int{{40, 12}, {60, 15}, {80, 24}, {100, 30}, {160, 50}}
	overlays := []Overlay{OverlayNone, OverlayDrawer, OverlayPalette, OverlayHelp, OverlayTheme, OverlayAmbient}
	for _, sec := range sections {
		for _, ov := range overlays {
			m.setSection(sec)
			m.overlay = ov
			if ov == OverlayPalette {
				m.openPalette()
			}
			for _, s := range sizes {
				render(t, m, s[0], s[1])
			}
		}
	}
	m.overlay = OverlayNone
	if got := strings.Join(render(t, m, 30, 10), "\n"); !strings.Contains(got, "40×12") {
		t.Fatalf("too-small notice missing:\n%s", got)
	}
}

func TestKeysAndLanguage(t *testing.T) {
	m := testModel(t)
	defer i18n.Set(i18n.EN)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	if m.sec != SecReciter {
		t.Fatalf("section = %v", m.sec)
	}
	// Several keys in one read are handled one by one.
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("46")})
	if m.sec != SecSettings {
		t.Fatalf("section after burst = %v", m.sec)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("L")})
	if i18n.Current() != i18n.ID {
		t.Fatal("L must switch to Indonesian")
	}
	if top := render(t, m, 100, 30)[0]; !strings.Contains(top, "Setelan") {
		t.Fatalf("top bar not translated: %q", top)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("L")})
	if i18n.Current() != i18n.EN {
		t.Fatal("L must switch back to English")
	}
}

func TestMouseClicksTabs(t *testing.T) {
	m := testModel(t)
	m.mouse = true
	top := render(t, m, 100, 30)[0]
	x := width(top[:strings.Index(top, "3 Surah")]) + 2
	for _, a := range []tea.MouseAction{tea.MouseActionPress, tea.MouseActionRelease} {
		m.Update(tea.MouseMsg{X: x, Y: 0, Button: tea.MouseButtonLeft, Action: a})
	}
	if m.sec != SecSurah {
		t.Fatalf("click on the Surah tab: section = %v", m.sec)
	}
	lines := render(t, m, 100, 30)
	for y, l := range lines {
		if x := strings.Index(l, "Al-Baqarah"); x >= 0 {
			m.Update(tea.MouseMsg{X: width(l[:x]), Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
			break
		}
	}
	if b := m.b(BSurList); b.List.Sel != 1 || m.surSelected() != 2 {
		t.Fatalf("click on Al-Baqarah: selected row %d, surah %d", b.List.Sel, m.surSelected())
	}
}
