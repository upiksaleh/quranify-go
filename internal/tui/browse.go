package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ohp1x/saleh-cli/internal/i18n"
	"github.com/ohp1x/saleh-cli/internal/library"
	"github.com/ohp1x/saleh-cli/internal/names"
	"github.com/ohp1x/saleh-cli/internal/quranify"
	"github.com/ohp1x/saleh-cli/internal/rtl"
	"github.com/ohp1x/saleh-cli/internal/theme"
)

// ViewKind identifies what a browse list shows.
type ViewKind int

// Browse views.
const (
	ViewHome ViewKind = iota
	ViewReciters
	ViewReciter
	ViewSurahs
	ViewSurah
	ViewCollections
	ViewCollection
	ViewGroups
	ViewGroup
	ViewStories
	ViewFavorites
)

// View is a browse location.
type View struct {
	Kind ViewKind
	ID   int64
	Slug string
}

// ActKind is what activating a row does.
type ActKind int

// Row actions.
const (
	ActNone ActKind = iota
	ActGoto
	ActOpenReciter
	ActOpenSurah
	ActOpenCollection
	ActOpenGroup
	ActPlayReciterSurah
	ActPlayReciterTrack
	ActPlayCollection
	ActPlayStory
)

// Action is a row action with its arguments.
type Action struct {
	Kind ActKind
	View View
	ID   int64 // reciter or story id, or surah number for ActOpenSurah
	N    int   // surah number or track index
	Slug string
}

// Row is one line of a browse list.
type Row struct {
	Cells   []string
	Action  Action
	Section bool
	Kind    string // library kind, used for card hues on the home screen
}

// Filters narrow the reciter list.
type Filters struct{ Group, Country, Riwayah string }

type crumbEntry struct {
	view  View
	sel   int
	query string
}

// Browse is a navigable list of catalog rows.
type Browse struct {
	View     View
	Stack    []crumbEntry
	Rows     []Row
	Columns  []string
	Header   string
	Crumb    string
	Query    string
	Filters  Filters
	List     listState
	MoshafIx int
}

// browseCtx is what rebuilding needs.
type browseCtx struct {
	cat *quranify.Catalog
	lib *library.Library
	rtl rtl.Options
}

func t(key string, args ...any) string { return i18n.T(key, args...) }

func country(r *quranify.Reciter) string {
	if r.CountryName != "" {
		return r.CountryName
	}
	return r.CountryCode
}

func accessLabel(r *quranify.Reciter) string {
	switch r.AccessKind() {
	case quranify.AccessStream:
		return t("access.stream")
	case quranify.AccessCollection:
		return t("access.collection")
	}
	return t("access.none")
}

func place(rev string) string {
	switch strings.ToLower(rev) {
	case "meccan", "makkiyah", "mecca":
		return t("tui.meccan")
	case "medinan", "madaniyah", "medina":
		return t("tui.medinan")
	}
	return rev
}

// surahMeaning is the surah name meaning in the interface language.
func surahMeaning(cat *quranify.Catalog, n int) string {
	s := cat.Surah(n)
	if s == nil {
		return ""
	}
	if i18n.Current() == i18n.ID && s.TranslationID != "" {
		return s.TranslationID
	}
	return s.Translation
}

// usableMoshafs are the moshafs that list surahs.
func usableMoshafs(r *quranify.Reciter) []*quranify.Moshaf {
	var out []*quranify.Moshaf
	for i := range r.Moshafs {
		if len(r.Moshafs[i].SurahList) > 0 {
			out = append(out, &r.Moshafs[i])
		}
	}
	return out
}

// reciterSurahs lists the surahs of moshaf idx.
func reciterSurahs(r *quranify.Reciter, idx int) []int {
	ms := usableMoshafs(r)
	if len(ms) == 0 {
		return nil
	}
	m := ms[min(idx, len(ms)-1)]
	seen := map[int]bool{}
	var out []int
	for _, s := range m.SurahList {
		n := int(s.SurahNumber)
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

func newRow(action Action, cells ...string) Row { return Row{Cells: cells, Action: action} }

func sectionRow(title string) Row {
	h := hRule() + hRule()
	return Row{Cells: []string{h + " " + title + " " + h}, Section: true}
}

// noteRow is an unselectable explanatory line.
func noteRow(text string) Row { return Row{Cells: []string{"  " + text}, Section: true} }

func star() string { return theme.Glyph(theme.IconStar) + " " }

func recentIcon() string {
	if theme.ASCII() {
		return "@ "
	}
	return "↺ "
}

// libAction maps a library item to a row action.
func libAction(it library.Item) Action {
	switch it.Kind {
	case "reciter", "qari":
		if id, ok := it.IntID(); ok {
			if it.Kind == "reciter" && it.Surah > 0 {
				return Action{Kind: ActPlayReciterSurah, ID: int64(id), N: it.Surah}
			}
			if it.Kind == "reciter" {
				return Action{Kind: ActOpenReciter, ID: int64(id)}
			}
		}
	case "collection":
		return Action{Kind: ActOpenCollection, Slug: it.StringID()}
	case "group":
		return Action{Kind: ActOpenGroup, Slug: it.StringID()}
	case "surah":
		if n, ok := it.IntID(); ok {
			return Action{Kind: ActOpenSurah, ID: int64(n)}
		}
	case "story":
		if id, ok := it.IntID(); ok {
			return Action{Kind: ActPlayStory, ID: int64(id)}
		}
	}
	return Action{}
}

// favAction opens a favorite rather than playing it.
func favAction(it library.Item) Action {
	a := libAction(it)
	if a.Kind == ActPlayReciterSurah {
		return Action{Kind: ActOpenReciter, ID: a.ID}
	}
	return a
}

func kindLabel(kind string) string {
	if i18n.Has("kind." + kind) {
		return t("kind." + kind)
	}
	return kind
}

// Open navigates to view, optionally remembering the current one.
func (b *Browse) Open(v View, ctx browseCtx, push bool) {
	if push && b.View != v {
		b.Stack = append(b.Stack, crumbEntry{b.View, b.List.Sel, b.Query})
		b.Query = ""
	}
	if v.Kind != ViewReciter || b.View != v {
		b.MoshafIx = 0
	}
	b.View = v
	b.List = listState{}
	b.Rebuild(ctx)
	b.SelectFirst()
}

// Back pops the navigation stack; false when there is nowhere to go.
func (b *Browse) Back(ctx browseCtx) bool {
	if b.Query != "" {
		b.Query = ""
		b.Rebuild(ctx)
		return true
	}
	if n := len(b.Stack); n > 0 {
		e := b.Stack[n-1]
		b.Stack = b.Stack[:n-1]
		b.View, b.Query = e.view, e.query
		b.Rebuild(ctx)
		b.List.Sel = min(e.sel, max(len(b.Rows)-1, 0))
		return true
	}
	return false
}

// SelectFirst selects the first actionable row.
func (b *Browse) SelectFirst() {
	b.List.Sel = 0
	for i, r := range b.Rows {
		if !r.Section {
			b.List.Sel = i
			return
		}
	}
}

// Move changes the selection, skipping section rows.
func (b *Browse) Move(delta int) {
	if len(b.Rows) == 0 {
		b.List.Sel = 0
		return
	}
	n := len(b.Rows)
	i := min(max(b.List.Sel+delta, 0), n-1)
	step := 1
	if delta < 0 {
		step = -1
	}
	for b.Rows[i].Section {
		j := i + step
		if j < 0 || j >= n {
			break
		}
		i = j
	}
	b.List.select_(i)
}

// Current is the selected row's action.
func (b *Browse) Current() Action {
	if b.List.Sel >= 0 && b.List.Sel < len(b.Rows) {
		return b.Rows[b.List.Sel].Action
	}
	return Action{}
}

// Count is the number of non-section rows.
func (b *Browse) Count() int {
	n := 0
	for _, r := range b.Rows {
		if !r.Section {
			n++
		}
	}
	return n
}

func (b *Browse) reciterVisible(r *quranify.Reciter) bool {
	if g := b.Filters.Group; g != "" && !contains(r.Groups, g) {
		return false
	}
	if c := b.Filters.Country; c != "" && country(r) != c {
		return false
	}
	if w := b.Filters.Riwayah; w != "" {
		ok := false
		for _, m := range r.Moshafs {
			if m.Name == w {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	if strings.TrimSpace(b.Query) == "" {
		return true
	}
	hay := []string{r.Name, country(r), strconv.FormatInt(r.ID, 10), r.Riwayah()}
	hay = append(hay, r.NameOtherLanguages...)
	hay = append(hay, r.Groups...)
	return names.Match(b.Query, hay...)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// FilterValues lists the values a reciter filter can take.
func FilterValues(kind string, cat *quranify.Catalog) []string {
	set := map[string]bool{}
	for i := range cat.Reciters {
		r := &cat.Reciters[i]
		switch kind {
		case "group":
			for _, g := range r.Groups {
				set[g] = true
			}
		case "country":
			if c := country(r); c != "" {
				set[c] = true
			}
		default:
			for _, m := range r.Moshafs {
				if m.Name != "" {
					set[m.Name] = true
				}
			}
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// CycleFilter steps a reciter filter to its next value (then off).
func (b *Browse) CycleFilter(kind string, ctx browseCtx) {
	values := FilterValues(kind, ctx.cat)
	slot := &b.Filters.Riwayah
	switch kind {
	case "group":
		slot = &b.Filters.Group
	case "country":
		slot = &b.Filters.Country
	}
	next := ""
	if *slot == "" {
		if len(values) > 0 {
			next = values[0]
		}
	} else {
		for i, v := range values {
			if v == *slot && i+1 < len(values) {
				next = values[i+1]
			}
		}
	}
	*slot = next
	if b.View.Kind != ViewReciters {
		b.Open(View{Kind: ViewReciters}, ctx, true)
		return
	}
	b.Rebuild(ctx)
	b.SelectFirst()
}

func surahRow(cat *quranify.Catalog, n int, o rtl.Options, a Action) Row {
	s := cat.Surah(n)
	if s == nil {
		return newRow(a, fmt.Sprintf("%3d", n), "", "", "", "", "")
	}
	return newRow(a, fmt.Sprintf("%3d", n), s.Transliteration, rtl.ShapeText(s.NameArabic, o),
		surahMeaning(cat, n), strconv.Itoa(s.TotalVerses), place(s.RevelationType))
}

func surahColumns() []string {
	return []string{"#", t("tui.col.latin"), t("tui.col.arabic"), t("tui.col.meaning"), t("tui.col.ayahs"), t("tui.col.place")}
}

// Rebuild recomputes rows for the current view.
func (b *Browse) Rebuild(ctx browseCtx) {
	cat, lib := ctx.cat, ctx.lib
	var rows []Row
	var cols []string
	home := t("tab.home")
	sep := " › "
	header, crumb := "", home
	switch b.View.Kind {
	case ViewHome:
		cols = []string{t("tui.col.name"), t("tui.col.status"), ""}
		if len(lib.Favorites) > 0 {
			rows = append(rows, sectionRow(t("tui.favorites")))
			for _, f := range lib.Favorites[:min(5, len(lib.Favorites))] {
				r := newRow(favAction(f), star()+f.Title, kindLabel(f.Kind), "")
				r.Kind = f.Kind
				rows = append(rows, r)
			}
		}
		if len(lib.Recent) > 0 {
			rows = append(rows, sectionRow(t("tui.recent")))
			for _, f := range lib.Recent[:min(5, len(lib.Recent))] {
				sub := kindLabel(f.Kind)
				if f.Surah > 0 {
					if s := cat.Surah(f.Surah); s != nil {
						sub = fmt.Sprintf("%d %s", s.ID, s.Transliteration)
					}
				}
				r := newRow(libAction(f), recentIcon()+f.Title, sub, "")
				r.Kind = f.Kind
				rows = append(rows, r)
			}
		}
		rows = append(rows, sectionRow(t("tui.top")))
		if g := cat.Group("top-reciters"); g != nil {
			for _, id := range g.ReciterIDs {
				if r := cat.Reciter(id); r != nil {
					st := accessLabel(r)
					if r.Playable() {
						st = r.Riwayah()
					}
					row := newRow(Action{Kind: ActOpenReciter, ID: r.ID}, r.Name, country(r), st)
					row.Kind = "reciter"
					rows = append(rows, row)
				}
			}
		}
		rows = append(rows,
			Row{Cells: []string{fmt.Sprintf("» %s (%d)", t("tui.reciters"), len(cat.Reciters)), t("tui.browseAll"), ""}, Action: Action{Kind: ActGoto, View: View{Kind: ViewReciters}}, Kind: "reciter"},
			Row{Cells: []string{fmt.Sprintf("» %s (114)", t("tui.surahs")), t("tui.browseAll"), ""}, Action: Action{Kind: ActGoto, View: View{Kind: ViewSurahs}}, Kind: "surah"})
		if len(cat.ReciterCollections) > 0 {
			rows = append(rows, sectionRow(t("tui.groups")))
			for _, g := range cat.ReciterCollections {
				r := newRow(Action{Kind: ActOpenGroup, Slug: g.Slug}, g.Title, t("tui.nListed", len(g.ReciterIDs)), "")
				r.Kind = "group"
				rows = append(rows, r)
			}
		}
		if len(cat.SurahCollections) > 0 {
			rows = append(rows, sectionRow(t("tui.collections")))
			for _, c := range cat.SurahCollections {
				r := newRow(Action{Kind: ActOpenCollection, Slug: c.Slug}, c.Title, t("tui.nTracks", c.TrackCount), c.Subtitle)
				r.Kind = "collection"
				rows = append(rows, r)
			}
		}
		if len(cat.AudioStories) > 0 {
			rows = append(rows, sectionRow(t("tui.stories")))
			for _, s := range cat.AudioStories {
				st := t("tui.gated")
				if s.IsFreePreview() {
					st = t("tui.freePreview")
				}
				r := newRow(Action{Kind: ActPlayStory, ID: s.ID}, s.Title, st, "")
				r.Kind = "story"
				rows = append(rows, r)
			}
		}
		header = "Quranify · " + t("tui.homeBlurb")
	case ViewReciters:
		cols = []string{"ID", t("tui.col.name"), t("tui.col.country"), t("tui.col.status"), t("tui.col.riwayah")}
		for i := range cat.Reciters {
			r := &cat.Reciters[i]
			if !b.reciterVisible(r) {
				continue
			}
			fav := ""
			if lib.IsFavorite("reciter", r.ID) {
				fav = star()
			}
			rows = append(rows, newRow(Action{Kind: ActOpenReciter, ID: r.ID}, strconv.FormatInt(r.ID, 10), fav+r.Name, country(r), accessLabel(r), r.Riwayah()))
		}
		var f []string
		if b.Filters.Group != "" {
			f = append(f, t("tui.col.group")+": "+b.Filters.Group)
		}
		if b.Filters.Country != "" {
			f = append(f, t("tui.col.country")+": "+b.Filters.Country)
		}
		if b.Filters.Riwayah != "" {
			f = append(f, t("tui.col.riwayah")+": "+b.Filters.Riwayah)
		}
		filt := fmt.Sprintf("%s: %d", t("tui.all"), len(cat.Reciters))
		if len(f) > 0 {
			filt = strings.Join(f, " · ")
		}
		header = fmt.Sprintf("%s · %d (%s)", t("tui.reciters"), len(rows), filt)
		crumb = home + sep + t("tui.reciters")
	case ViewReciter:
		r := cat.Reciter(b.View.ID)
		if r == nil {
			break
		}
		fav := ""
		if lib.IsFavorite("reciter", r.ID) {
			fav = " " + theme.Glyph(theme.IconStar)
		}
		crumb = home + sep + t("tui.reciters") + sep + r.Name
		ms := usableMoshafs(r)
		switch {
		case len(ms) > 0:
			cols = surahColumns()
			idx := min(b.MoshafIx, len(ms)-1)
			for _, n := range reciterSurahs(r, idx) {
				rows = append(rows, surahRow(cat, n, ctx.rtl, Action{Kind: ActPlayReciterSurah, ID: r.ID, N: n}))
			}
			m := ms[idx]
			more := ""
			if len(ms) > 1 {
				more = fmt.Sprintf("  [%d/%d m]", idx+1, len(ms))
			}
			name := m.Name
			if name == "" {
				name = "-"
			}
			header = fmt.Sprintf("%s%s · %s · %s: %s%s · %s", r.Name, fav, country(r), t("tui.col.riwayah"), name, more, t("tui.nSurahs", len(rows)))
		case len(r.CollectionTracks) > 0:
			cols = []string{"#", t("tui.col.name"), t("tui.col.arabic"), t("tui.collections")}
			for i, tr := range r.CollectionTracks {
				n := int(tr.SurahNumber)
				num, ar := "  -", ""
				if n > 0 {
					num = fmt.Sprintf("%3d", n)
				}
				if s := cat.Surah(n); s != nil {
					ar = rtl.ShapeText(s.NameArabic, ctx.rtl)
				}
				rows = append(rows, newRow(Action{Kind: ActPlayReciterTrack, ID: r.ID, N: i}, num, tr.Title, ar, tr.CollectionTitle))
			}
			header = fmt.Sprintf("%s%s · %s · %s · %s", r.Name, fav, country(r), t("access.collection"), t("tui.nTracks", len(rows)))
		default:
			cols = []string{t("tui.col.status")}
			reason := r.Reason
			if reason == "" {
				reason = t("access.none")
			}
			header = fmt.Sprintf("%s%s · %s · %s", r.Name, fav, reason, t("tui.viewOnSite"))
		}
	case ViewSurahs:
		cols = surahColumns()
		for _, s := range cat.Surahs {
			meaning := surahMeaning(cat, s.ID)
			if strings.TrimSpace(b.Query) != "" && !names.Match(b.Query, s.Transliteration, meaning, s.Translation, strconv.Itoa(s.ID), s.NameArabic) {
				continue
			}
			rows = append(rows, surahRow(cat, s.ID, ctx.rtl, Action{Kind: ActOpenSurah, ID: int64(s.ID)}))
		}
		header = fmt.Sprintf("%s · %d", t("tui.surahs"), len(rows))
		crumb = home + sep + t("tui.surahs")
	case ViewSurah:
		n := int(b.View.ID)
		cols = []string{"ID", t("tui.col.name"), t("tui.col.country"), t("tui.col.riwayah")}
		for i := range cat.Reciters {
			r := &cat.Reciters[i]
			if !r.HasSurah(n) || !r.Playable() {
				continue
			}
			if strings.TrimSpace(b.Query) != "" && !b.reciterVisible(r) {
				continue
			}
			rows = append(rows, newRow(Action{Kind: ActPlayReciterSurah, ID: r.ID, N: n}, strconv.FormatInt(r.ID, 10), r.Name, country(r), r.Riwayah()))
		}
		title := strconv.Itoa(n)
		latin := ""
		if s := cat.Surah(n); s != nil {
			title = fmt.Sprintf("%d %s %s · %s · %s", s.ID, s.Transliteration, rtl.ShapeText(s.NameArabic, ctx.rtl), surahMeaning(cat, n), t("tui.nAyahs", s.TotalVerses))
			latin = s.Transliteration
		}
		header = fmt.Sprintf("%s · %s", title, t("tui.nListed", len(rows)))
		crumb = home + sep + t("tui.surahs") + sep + latin
	case ViewCollections:
		cols = []string{t("tui.col.name"), t("tui.col.tracks"), ""}
		for _, c := range cat.SurahCollections {
			if strings.TrimSpace(b.Query) != "" && !names.Match(b.Query, c.Title, c.Slug, c.Subtitle) {
				continue
			}
			fav := ""
			if lib.IsFavorite("collection", c.Slug) {
				fav = star()
			}
			rows = append(rows, newRow(Action{Kind: ActOpenCollection, Slug: c.Slug}, fav+c.Title, strconv.Itoa(c.TrackCount), c.Subtitle))
		}
		header = fmt.Sprintf("%s · %d", t("tui.collections"), len(rows))
		crumb = home + sep + t("tui.collections")
	case ViewCollection:
		c := cat.Collection(b.View.Slug)
		if c == nil {
			break
		}
		cols = []string{"#", t("tui.col.name"), t("tui.col.reciter"), t("tui.col.status")}
		for i, tr := range c.Tracks {
			st := t("tui.gated")
			if tr.AudioURL != "" {
				st = t("access.stream")
			}
			rows = append(rows, newRow(Action{Kind: ActPlayCollection, Slug: c.Slug, N: i}, fmt.Sprintf("%2d", i+1), tr.Title, tr.ReciterName, st))
		}
		header = fmt.Sprintf("%s · %s", c.Title, t("tui.nTracks", c.TrackCount))
		if c.Description != "" {
			header += " · " + c.Description
		}
		crumb = home + sep + t("tui.collections") + sep + c.Title
	case ViewGroups:
		cols = []string{t("tui.col.name"), t("tui.col.listed")}
		for _, g := range cat.ReciterCollections {
			if strings.TrimSpace(b.Query) != "" && !names.Match(b.Query, g.Title, g.Slug) {
				continue
			}
			rows = append(rows, newRow(Action{Kind: ActOpenGroup, Slug: g.Slug}, g.Title, strconv.Itoa(len(g.ReciterIDs))))
		}
		header = fmt.Sprintf("%s · %d", t("tui.groups"), len(rows))
		crumb = home + sep + t("tui.groups")
	case ViewGroup:
		cols = []string{"ID", t("tui.col.name"), t("tui.col.country"), t("tui.col.status")}
		g := cat.Group(b.View.Slug)
		title := b.View.Slug
		if g != nil {
			title = g.Title
			for _, id := range g.ReciterIDs {
				if r := cat.Reciter(id); r != nil {
					rows = append(rows, newRow(Action{Kind: ActOpenReciter, ID: r.ID}, strconv.FormatInt(r.ID, 10), r.Name, country(r), accessLabel(r)))
				}
			}
		}
		header = fmt.Sprintf("%s · %s", title, t("tui.nListed", len(rows)))
		crumb = home + sep + t("tui.groups") + sep + title
	case ViewStories:
		cols = []string{t("tui.col.name"), t("tui.col.status"), ""}
		for _, s := range cat.AudioStories {
			if strings.TrimSpace(b.Query) != "" && !names.Match(b.Query, s.Title, s.Slug, s.Description) {
				continue
			}
			st := t("tui.gated")
			if s.IsFreePreview() {
				st = t("tui.freePreview")
			}
			rows = append(rows, newRow(Action{Kind: ActPlayStory, ID: s.ID}, s.Title, st, truncate(s.Description, 80)))
		}
		header = fmt.Sprintf("%s · %d", t("tui.stories"), len(rows))
		crumb = home + sep + t("tui.stories")
	case ViewFavorites:
		cols = []string{t("tui.col.name"), ""}
		rows = append(rows, sectionRow(t("tui.favorites")))
		if len(lib.Favorites) == 0 {
			rows = append(rows, noteRow(t("tui.favEmpty")))
		}
		for _, f := range lib.Favorites {
			rows = append(rows, newRow(favAction(f), star()+f.Title, kindLabel(f.Kind)))
		}
		rows = append(rows, sectionRow(t("tui.recent")))
		if len(lib.Recent) == 0 {
			rows = append(rows, noteRow(t("tui.recentEmpty")))
		}
		for _, f := range lib.Recent {
			rows = append(rows, newRow(libAction(f), recentIcon()+f.Title, kindLabel(f.Kind)))
		}
		header = fmt.Sprintf("%s · %s", t("tui.nFavorites", len(lib.Favorites)), t("tui.nRecent", len(lib.Recent)))
		crumb = home + sep + t("tui.favorites")
	}
	b.Rows, b.Columns, b.Header, b.Crumb = rows, cols, header, crumb
	if b.List.Sel >= len(b.Rows) {
		b.List.Sel = max(len(b.Rows)-1, 0)
	}
}

// FavTarget is what "f" toggles in this view.
func (b *Browse) FavTarget(cat *quranify.Catalog) (kind string, id any, title string, ok bool) {
	from := func(a Action) (string, any, string, bool) {
		switch a.Kind {
		case ActOpenReciter, ActPlayReciterSurah, ActPlayReciterTrack:
			if r := cat.Reciter(a.ID); r != nil {
				return "reciter", r.ID, r.Name, true
			}
		case ActOpenCollection, ActPlayCollection:
			if c := cat.Collection(a.Slug); c != nil {
				return "collection", c.Slug, c.Title, true
			}
		case ActOpenGroup:
			if g := cat.Group(a.Slug); g != nil {
				return "group", g.Slug, g.Title, true
			}
		case ActOpenSurah:
			if s := cat.Surah(int(a.ID)); s != nil {
				return "surah", s.ID, fmt.Sprintf("%d %s", s.ID, s.Transliteration), true
			}
		case ActPlayStory:
			for _, s := range cat.AudioStories {
				if s.ID == a.ID {
					return "story", s.ID, s.Title, true
				}
			}
		}
		return "", nil, "", false
	}
	switch b.View.Kind {
	case ViewReciter:
		return from(Action{Kind: ActOpenReciter, ID: b.View.ID})
	case ViewCollection:
		return from(Action{Kind: ActOpenCollection, Slug: b.View.Slug})
	case ViewSurah:
		return from(Action{Kind: ActOpenSurah, ID: b.View.ID})
	case ViewGroup:
		return from(Action{Kind: ActOpenGroup, Slug: b.View.Slug})
	}
	return from(b.Current())
}
