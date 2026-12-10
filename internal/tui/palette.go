package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/upiksaleh/quranify-go/internal/names"
	"github.com/upiksaleh/quranify-go/internal/rtl"
)

// palKindType is what a palette entry does.
type palKindType int

const (
	palReciter palKindType = iota
	palSurah
	palCollection
	palGroup
	palStory
	palSection
	// palRead opens the surah (and ayah) in the reader.
	palRead
	palCmd
	// palTheme applies and saves a theme.
	palTheme
)

type palKind struct {
	kind  palKindType
	id    int64
	n     int
	ayah  int // 0 when none
	slug  string
	tab   Tab
	cmd   string
	theme string
}

type palItem struct {
	// group is a short category ("Reciter", "Surah", …).
	group string
	label string
	// hint is the right-hand text (shaped Arabic or a shortcut).
	hint string
	kind palKind
}

const palMax = 60

type palCmdDef struct{ key, label, hint string }

func palCmds() []palCmdDef {
	return []palCmdDef{
		{"play", tr("Putar / jeda", "Play / pause"), "Spasi"},
		{"next", tr("Trek berikutnya", "Next track"), ">"},
		{"prev", tr("Trek sebelumnya", "Previous track"), "<"},
		{"stop", "Stop", "S"},
		{"repeat", tr("Ganti mode ulang", "Cycle repeat mode"), "r"},
		{"shuffle", tr("Acak antrean", "Shuffle queue"), "s"},
		{"mute", tr("Bisu / suarakan", "Mute / unmute"), "M"},
		{"speed", tr("Kecepatan putar", "Playback speed"), "V"},
		{"sleep", tr("Timer tidur", "Sleep timer"), "T"},
		{"ambient", tr("Suara latar", "Background sounds"), "B"},
		{"drawer", tr("Buka antrean", "Open queue"), "q"},
		{"nowplaying", tr("Sedang diputar", "Now playing"), "n"},
		{"continue", tr("Lanjutkan terakhir", "Continue last"), "c"},
		{"lang", tr("Bahasa: English", "Language: Indonesia"), "L"},
		{"help", tr("Bantuan pintasan", "Keyboard help"), "?"},
		{"theme", tr("Tema… (pilih dengan pratinjau)", "Theme… (pick with preview)"), ""},
		{"theme_next", tr("Tema berikutnya", "Next theme"), "Ctrl+T"},
		{"theme_prev", tr("Tema sebelumnya", "Previous theme"), ""},
		{"theme_reload", tr("Tema: muat ulang berkas kustom", "Theme: reload custom files"), ""},
		{"quit", tr("Keluar", "Quit"), "Q"},
	}
}

// paletteItems lists the matches. Prefixes: ">" commands, "@" reciters,
// "#" surahs, ":" jump to surah[:ayah].
func (m *Model) paletteItems(query string) []palItem {
	cat := m.cat
	q := strings.TrimSpace(query)
	var prefix byte
	rest := q
	if q != "" && strings.ContainsRune(">@#:", rune(q[0])) {
		prefix, rest = q[0], strings.TrimSpace(q[1:])
	}
	var out []palItem
	if prefix == ':' {
		parts := strings.FieldsFunc(rest, func(r rune) bool { return r == ':' || r == ' ' || r == '.' })
		num := func(i int) (int, bool) {
			if i >= len(parts) {
				return 0, false
			}
			n, err := strconv.ParseUint(parts[i], 10, 32)
			return int(n), err == nil
		}
		if n, ok := num(0); ok && n >= 1 && n <= 114 {
			name := ""
			if s := cat.Surah(n); s != nil {
				name = s.Transliteration
			}
			label := fmt.Sprintf("%d %s", n, name)
			a, hasA := num(1)
			if hasA {
				label = fmt.Sprintf("%d:%d %s", n, a, name)
			} else {
				a = 0
			}
			out = append(out, palItem{group: "Ayat", label: label, hint: tr("baca", "read"),
				kind: palKind{kind: palRead, n: n, ayah: a}})
		}
		return out
	}
	want := func(p byte) bool { return prefix == 0 || prefix == p }
	match := func(cands ...string) bool { return rest == "" || names.Match(rest, cands...) }
	if want('>') {
		for _, t := range sections {
			label := t.label()
			if match(label) {
				out = append(out, palItem{group: tr("Buka", "Go"), label: label,
					hint: strconv.Itoa(t.index() + 1), kind: palKind{kind: palSection, tab: t}})
			}
		}
		for _, c := range palCmds() {
			if match(c.label, c.key) {
				out = append(out, palItem{group: tr("Perintah", "Command"), label: c.label, hint: c.hint,
					kind: palKind{kind: palCmd, cmd: c.key}})
			}
		}
	}
	if want('>') && rest != "" {
		group := tr("Tema", "Theme")
		for _, th := range m.themes.Themes {
			label := group + ": " + th.Name
			if match(label, "tema "+th.ID, "theme "+th.ID, th.Name) {
				hint := th.Kind.Icon() + " " + th.Kind.Label()
				if th.ID == m.themeID {
					hint = "✓ " + hint
				}
				out = append(out, palItem{group: group, label: label, hint: hint, kind: palKind{kind: palTheme, theme: th.ID}})
			}
		}
	}
	if prefix == '>' {
		return out
	}
	if rest == "" && prefix == 0 {
		var recent []palItem
		for _, f := range m.library.Recent[:min(5, len(m.library.Recent))] {
			var k palKind
			ok := false
			switch f.Kind {
			case "reciter":
				if id, has := itemInt(f); has {
					k, ok = palKind{kind: palReciter, id: id}, true
				}
			case "collection":
				if s, has := itemString(f); has {
					k, ok = palKind{kind: palCollection, slug: s}, true
				}
			case "story":
				if id, has := itemInt(f); has {
					k, ok = palKind{kind: palStory, id: id}, true
				}
			}
			if ok {
				hint := ""
				if f.Surah > 0 {
					hint = fmt.Sprintf("surah %d", f.Surah)
				}
				recent = append(recent, palItem{group: tr("Baru diputar", "Recent"), label: f.Title, hint: hint, kind: k})
			}
		}
		return append(recent, out...)
	}
	if want('@') {
		for _, r := range cat.Reciters {
			if match(append([]string{r.Name}, r.NameOtherLanguages...)...) {
				out = append(out, palItem{group: "Reciter", label: r.Name, hint: r.CountryName, kind: palKind{kind: palReciter, id: r.ID}})
			}
			if len(out) >= palMax {
				return out
			}
		}
	}
	if want('#') {
		for _, s := range cat.Surahs {
			meaning := surahMeaning(cat, s.ID)
			if rest == "" || rest == strconv.Itoa(s.ID) || match(s.Transliteration, meaning, s.NameArabic) {
				out = append(out, palItem{group: "Surah", label: fmt.Sprintf("%d %s — %s", s.ID, s.Transliteration, meaning),
					hint: rtl.ShapeText(s.NameArabic, m.rtl), kind: palKind{kind: palSurah, n: s.ID}})
			}
			if len(out) >= palMax {
				return out
			}
		}
	}
	if prefix == 0 {
		for _, c := range cat.SurahCollections {
			if match(c.Title, c.Slug, c.Subtitle) {
				out = append(out, palItem{group: tr("Koleksi", "Collection"), label: c.Title,
					hint: fmt.Sprintf("%d trek", c.TrackCount), kind: palKind{kind: palCollection, slug: c.Slug}})
			}
		}
		for _, g := range cat.ReciterCollections {
			if match(g.Title, g.Slug) {
				out = append(out, palItem{group: tr("Grup", "Group"), label: g.Title,
					hint: fmt.Sprintf("%d qari", len(g.ReciterIDs)), kind: palKind{kind: palGroup, slug: g.Slug}})
			}
		}
		for _, s := range cat.AudioStories {
			if match(s.Title, s.Slug) {
				out = append(out, palItem{group: tr("Cerita", "Story"), label: s.Title, kind: palKind{kind: palStory, id: s.ID}})
			}
		}
	}
	if len(out) > palMax {
		out = out[:palMax]
	}
	return out
}
