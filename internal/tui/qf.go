package tui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/upiksaleh/quranify-go/internal/library"
	"github.com/upiksaleh/quranify-go/internal/names"
	"github.com/upiksaleh/quranify-go/internal/quranify"
	"github.com/upiksaleh/quranify-go/internal/rtl"
)

// ViewKind is a browsing view, like a page of the Quranify site.
type ViewKind int

// Views.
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

// View is a view with its subject (reciter id, surah number or slug).
type View struct {
	Kind ViewKind
	ID   int64
	Slug string
}

// ActKind is what a row does when opened or played.
type ActKind int

// Row actions.
const (
	ActNone ActKind = iota
	ActGoto
	ActOpenReciter
	ActOpenSurah
	ActOpenCollection
	ActOpenGroup
	// ActPlayReciterSurah plays a reciter from a surah onwards.
	ActPlayReciterSurah
	// ActPlayReciterTrack plays a reciter's collection track by index.
	ActPlayReciterTrack
	ActPlayCollection
	ActPlayStory
)

// RowAction is the action of a row. ID is a reciter, surah or story id;
// N is a surah number or track index.
type RowAction struct {
	Kind ActKind
	ID   int64
	N    int
	Slug string
	View View
}

// Row is one row of a browse list.
type Row struct {
	Cells   []string
	Action  RowAction
	Section bool
}

func newRow(action RowAction, cells ...string) Row { return Row{Cells: cells, Action: action} }

func sectionRow(title string) Row {
	return Row{Cells: []string{"── " + title + " ──"}, Section: true}
}

// Filters narrow the reciter list.
type Filters struct {
	Group, Country, Riwayah string
}

type stackItem struct {
	view     View
	selected int
	query    string
}

// Browse is the model of one browsing pane.
type Browse struct {
	View     View
	Stack    []stackItem
	Rows     []Row
	Columns  []string
	Header   string
	Crumb    string
	Query    string
	Filters  Filters
	Selected int
	// MoshafIdx is the chosen moshaf in a reciter view.
	MoshafIdx int
}

// Ctx is what a browse model reads.
type Ctx struct {
	Cat *quranify.Catalog
	Lib *library.Library
	RTL rtl.Options
}

func country(r *quranify.Reciter) string {
	if r.CountryName != "" {
		return r.CountryName
	}
	return r.CountryCode
}

func accessLabel(r *quranify.Reciter) string {
	switch r.AccessKind() {
	case quranify.AccessStream:
		return t("playable")
	case quranify.AccessCollection:
		return t("collection_only")
	}
	return t("no_audio")
}

func place(rev string) string {
	switch strings.ToLower(rev) {
	case "meccan", "makkiyah", "mecca":
		return t("meccan")
	case "medinan", "madaniyah", "medina":
		return t("medinan")
	}
	return strings.ToLower(rev)
}

func surahMeaning(cat *quranify.Catalog, n int) string {
	s := cat.Surah(n)
	if s == nil {
		return ""
	}
	if isID() && s.TranslationID != "" {
		return s.TranslationID
	}
	return s.Translation
}

func collectionBySlug(cat *quranify.Catalog, slug string) *quranify.SurahCollection {
	for i := range cat.SurahCollections {
		if cat.SurahCollections[i].Slug == slug {
			return &cat.SurahCollections[i]
		}
	}
	return nil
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

// reciterSurahs are the surah numbers of the chosen moshaf.
func reciterSurahs(r *quranify.Reciter, idx int) []int {
	usable := usableMoshafs(r)
	if len(usable) == 0 {
		return nil
	}
	m := usable[min(idx, len(usable)-1)]
	seen := map[int]bool{}
	var v []int
	for _, s := range m.SurahList {
		n := int(s.SurahNumber)
		if !seen[n] {
			seen[n] = true
			v = append(v, n)
		}
	}
	sort.Ints(v)
	return v
}

func pad3(n int) string { return fmt.Sprintf("%3d", n) }

// Open shows view, pushing the current one on the history when push is set.
func (b *Browse) Open(v View, ctx Ctx, push bool) {
	if push && b.View != v {
		b.Stack = append(b.Stack, stackItem{b.View, b.Selected, b.Query})
		b.Query = ""
	}
	if v.Kind != ViewReciter || b.View != v {
		b.MoshafIdx = 0
	}
	b.View = v
	b.Selected = 0
	b.Rebuild(ctx)
	b.SelectFirstActionable()
}

// Back returns to the previous view; false when already home.
func (b *Browse) Back(ctx Ctx) bool {
	if b.Query != "" {
		b.Query = ""
		b.Rebuild(ctx)
		return true
	}
	if n := len(b.Stack); n > 0 {
		it := b.Stack[n-1]
		b.Stack = b.Stack[:n-1]
		b.View, b.Query = it.view, it.query
		b.Rebuild(ctx)
		b.Selected = min(it.selected, max(len(b.Rows)-1, 0))
		return true
	}
	if b.View.Kind != ViewHome {
		b.View = View{Kind: ViewHome}
		b.Rebuild(ctx)
		b.SelectFirstActionable()
		return true
	}
	return false
}

// SelectFirstActionable selects the first row that is not a section title.
func (b *Browse) SelectFirstActionable() {
	b.Selected = 0
	for i, r := range b.Rows {
		if !r.Section {
			b.Selected = i
			return
		}
	}
}

// MoveSel moves the selection, skipping section titles.
func (b *Browse) MoveSel(delta int) {
	if len(b.Rows) == 0 {
		b.Selected = 0
		return
	}
	n := len(b.Rows)
	i := min(max(b.Selected+delta, 0), n-1)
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
	b.Selected = i
}

// CurrentAction is the action of the selected row.
func (b *Browse) CurrentAction() RowAction {
	if b.Selected >= 0 && b.Selected < len(b.Rows) {
		return b.Rows[b.Selected].Action
	}
	return RowAction{}
}

// TrackRows counts rows that are not section titles.
func (b *Browse) TrackRows() int {
	n := 0
	for _, r := range b.Rows {
		if !r.Section {
			n++
		}
	}
	return n
}

func (b *Browse) reciterVisible(r *quranify.Reciter) bool {
	if g := b.Filters.Group; g != "" {
		found := false
		for _, x := range r.Groups {
			if x == g {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	if c := b.Filters.Country; c != "" && country(r) != c {
		return false
	}
	if w := b.Filters.Riwayah; w != "" {
		found := false
		for _, m := range r.Moshafs {
			if m.Name == w {
				found = true
			}
		}
		if !found {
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

// FilterValues lists the values a reciter filter cycles through.
func (b *Browse) FilterValues(kind string, ctx Ctx) []string {
	set := map[string]bool{}
	for i := range ctx.Cat.Reciters {
		r := &ctx.Cat.Reciters[i]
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

// CycleFilter moves a filter to its next value (none, first, …, none).
func (b *Browse) CycleFilter(kind string, ctx Ctx) {
	values := b.FilterValues(kind, ctx)
	slot := &b.Filters.Riwayah
	switch kind {
	case "group":
		slot = &b.Filters.Group
	case "country":
		slot = &b.Filters.Country
	}
	pos := -1
	for i, v := range values {
		if v == *slot && *slot != "" {
			pos = i
		}
	}
	switch {
	case pos < 0:
		*slot = ""
		if len(values) > 0 {
			*slot = values[0]
		}
	case pos+1 < len(values):
		*slot = values[pos+1]
	default:
		*slot = ""
	}
	if b.View.Kind != ViewReciters {
		b.Open(View{Kind: ViewReciters}, ctx, true)
	} else {
		b.Rebuild(ctx)
		b.SelectFirstActionable()
	}
}

func itemInt(it library.Item) (int64, bool) {
	var n int64
	if err := json.Unmarshal(it.ID, &n); err != nil {
		return 0, false
	}
	return n, true
}

func itemString(it library.Item) (string, bool) {
	var s string
	if err := json.Unmarshal(it.ID, &s); err != nil {
		return "", false
	}
	return s, true
}

func libAction(it library.Item) RowAction {
	switch it.Kind {
	case "reciter":
		if id, ok := itemInt(it); ok {
			return RowAction{Kind: ActOpenReciter, ID: id}
		}
	case "collection":
		if s, ok := itemString(it); ok {
			return RowAction{Kind: ActOpenCollection, Slug: s}
		}
	case "group":
		if s, ok := itemString(it); ok {
			return RowAction{Kind: ActOpenGroup, Slug: s}
		}
	case "surah":
		if id, ok := itemInt(it); ok && id >= 0 {
			return RowAction{Kind: ActOpenSurah, ID: id}
		}
	case "story":
		if id, ok := itemInt(it); ok {
			return RowAction{Kind: ActPlayStory, ID: id}
		}
	}
	return RowAction{}
}

func recentAction(it library.Item) RowAction {
	if it.Kind == "reciter" && it.Surah > 0 {
		if id, ok := itemInt(it); ok {
			return RowAction{Kind: ActPlayReciterSurah, ID: id, N: it.Surah}
		}
		return RowAction{}
	}
	return libAction(it)
}

// Rebuild recomputes rows, columns, header and breadcrumb.
func (b *Browse) Rebuild(ctx Ctx) {
	cat := ctx.Cat
	var rows []Row
	var columns []string
	var header, crumb string
	home := t("home")
	switch b.View.Kind {
	case ViewHome:
		columns = []string{t("name"), t("status"), ""}
		if len(ctx.Lib.Favorites) > 0 {
			rows = append(rows, sectionRow(t("favorites")))
			for _, f := range ctx.Lib.Favorites[:min(5, len(ctx.Lib.Favorites))] {
				rows = append(rows, newRow(libAction(f), "★ "+f.Title, f.Kind, ""))
			}
		}
		if len(ctx.Lib.Recent) > 0 {
			rows = append(rows, sectionRow(t("recent")))
			for _, f := range ctx.Lib.Recent[:min(5, len(ctx.Lib.Recent))] {
				rows = append(rows, newRow(recentAction(f), "↺ "+f.Title, f.Kind, ""))
			}
		}
		rows = append(rows, sectionRow(t("top")))
		if g := cat.Group("top-reciters"); g != nil {
			for _, id := range g.ReciterIDs {
				if r := cat.Reciter(id); r != nil {
					third := accessLabel(r)
					if r.Playable() {
						third = r.Riwayah()
					}
					rows = append(rows, newRow(RowAction{Kind: ActOpenReciter, ID: r.ID}, r.Name, country(r), third))
				}
			}
		}
		rows = append(rows, newRow(RowAction{Kind: ActGoto, View: View{Kind: ViewReciters}},
			fmt.Sprintf("» %s (%d)", t("reciters"), len(cat.Reciters)), "", ""))
		rows = append(rows, newRow(RowAction{Kind: ActGoto, View: View{Kind: ViewSurahs}},
			fmt.Sprintf("» %s (114)", t("surahs")), "", ""))
		rows = append(rows, sectionRow(t("groups")))
		for _, g := range cat.ReciterCollections {
			rows = append(rows, newRow(RowAction{Kind: ActOpenGroup, Slug: g.Slug},
				g.Title, fmt.Sprintf("%d %s", len(g.ReciterIDs), t("listed")), ""))
		}
		rows = append(rows, sectionRow(t("collections")))
		for _, c := range cat.SurahCollections {
			rows = append(rows, newRow(RowAction{Kind: ActOpenCollection, Slug: c.Slug},
				c.Title, fmt.Sprintf("%d %s", c.TrackCount, t("tracks")), c.Subtitle))
		}
		rows = append(rows, sectionRow(t("stories")))
		for i := range cat.AudioStories {
			s := &cat.AudioStories[i]
			st := t("gated")
			if s.IsFreePreview() {
				st = t("free_preview")
			}
			rows = append(rows, newRow(RowAction{Kind: ActPlayStory, ID: s.ID}, s.Title, st, ""))
		}
		header, crumb = "Quranify — "+t("home_blurb"), home
	case ViewReciters:
		columns = []string{"ID", t("name"), t("country"), t("status"), t("riwayah")}
		for i := range cat.Reciters {
			r := &cat.Reciters[i]
			if !b.reciterVisible(r) {
				continue
			}
			fav := ""
			if ctx.Lib.IsFavorite("reciter", r.ID) {
				fav = "★ "
			}
			rows = append(rows, newRow(RowAction{Kind: ActOpenReciter, ID: r.ID},
				strconv.FormatInt(r.ID, 10), fav+r.Name, country(r), accessLabel(r), r.Riwayah()))
		}
		var f []string
		if g := b.Filters.Group; g != "" {
			f = append(f, t("group")+": "+g)
		}
		if c := b.Filters.Country; c != "" {
			f = append(f, t("country")+": "+c)
		}
		if w := b.Filters.Riwayah; w != "" {
			f = append(f, t("riwayah")+": "+w)
		}
		filt := fmt.Sprintf("%s: %d", t("all"), len(cat.Reciters))
		if len(f) > 0 {
			filt = strings.Join(f, " · ")
		}
		header = fmt.Sprintf("%s — %d (%s)", t("reciters"), len(rows), filt)
		crumb = home + " › " + t("reciters")
	case ViewReciter:
		r := cat.Reciter(b.View.ID)
		if r == nil {
			b.Rows = nil
			return
		}
		fav := ""
		if ctx.Lib.IsFavorite("reciter", r.ID) {
			fav = " ★"
		}
		moshafs := usableMoshafs(r)
		crumb = fmt.Sprintf("%s › %s › %s", home, t("reciters"), r.Name)
		switch {
		case len(moshafs) > 0:
			columns = []string{"#", t("latin"), t("arabic"), t("meaning"), t("ayahs"), t("place")}
			idx := min(b.MoshafIdx, len(moshafs)-1)
			for _, n := range reciterSurahs(r, idx) {
				s := cat.Surah(n)
				cells := []string{pad3(n), "", "", surahMeaning(cat, n), "", ""}
				if s != nil {
					cells[1] = s.Transliteration
					cells[2] = rtl.ShapeText(s.NameArabic, ctx.RTL)
					cells[4] = strconv.Itoa(s.TotalVerses)
					cells[5] = place(s.RevelationType)
				}
				rows = append(rows, Row{Cells: cells, Action: RowAction{Kind: ActPlayReciterSurah, ID: r.ID, N: n}})
			}
			m := moshafs[idx]
			more := ""
			if len(moshafs) > 1 {
				more = fmt.Sprintf("  [%d/%d m]", idx+1, len(moshafs))
			}
			name := m.Name
			if name == "" {
				name = "-"
			}
			header = fmt.Sprintf("%s%s · %s · %s: %s%s · %d %s", r.Name, fav, country(r), t("riwayah"), name, more, len(rows), t("surahs"))
		case len(r.CollectionTracks) > 0:
			columns = []string{"#", t("name"), t("arabic"), t("collections")}
			for i, tr := range r.CollectionTracks {
				n := int(tr.SurahNumber)
				ar := ""
				if s := cat.Surah(n); s != nil && n > 0 {
					ar = rtl.ShapeText(s.NameArabic, ctx.RTL)
				}
				num := "-"
				if n > 0 {
					num = strconv.Itoa(n)
				}
				rows = append(rows, newRow(RowAction{Kind: ActPlayReciterTrack, ID: r.ID, N: i},
					fmt.Sprintf("%3s", num), tr.Title, ar, tr.CollectionTitle))
			}
			header = fmt.Sprintf("%s%s · %s · %s · %d %s", r.Name, fav, country(r), t("collection_only"), len(rows), t("tracks"))
		default:
			columns = []string{t("status")}
			reason := r.Reason
			if reason == "" {
				reason = t("no_audio")
			}
			header = fmt.Sprintf("%s%s · %s — %s. quranify only, view on quranify.pro", r.Name, fav, t("no_audio"), reason)
		}
	case ViewSurahs:
		columns = []string{"#", t("latin"), t("arabic"), t("meaning"), t("ayahs"), t("place")}
		for _, s := range cat.Surahs {
			meaning := surahMeaning(cat, s.ID)
			if strings.TrimSpace(b.Query) != "" && !names.Match(b.Query, s.Transliteration, meaning, s.Translation, strconv.Itoa(s.ID), s.NameArabic) {
				continue
			}
			rows = append(rows, newRow(RowAction{Kind: ActOpenSurah, ID: int64(s.ID)},
				pad3(s.ID), s.Transliteration, rtl.ShapeText(s.NameArabic, ctx.RTL), meaning,
				strconv.Itoa(s.TotalVerses), place(s.RevelationType)))
		}
		header = fmt.Sprintf("%s — %d", t("surahs"), len(rows))
		crumb = home + " › " + t("surahs")
	case ViewSurah:
		n := int(b.View.ID)
		columns = []string{"ID", t("name"), t("country"), t("riwayah")}
		for i := range cat.Reciters {
			r := &cat.Reciters[i]
			if !r.HasSurah(n) || !r.Playable() {
				continue
			}
			if strings.TrimSpace(b.Query) != "" && !b.reciterVisible(r) {
				continue
			}
			rows = append(rows, newRow(RowAction{Kind: ActPlayReciterSurah, ID: r.ID, N: n},
				strconv.FormatInt(r.ID, 10), r.Name, country(r), r.Riwayah()))
		}
		s := cat.Surah(n)
		title := strconv.Itoa(n)
		latin := ""
		if s != nil {
			title = fmt.Sprintf("%d %s %s · %s · %d %s", s.ID, s.Transliteration, rtl.ShapeText(s.NameArabic, ctx.RTL),
				surahMeaning(cat, n), s.TotalVerses, t("ayahs"))
			latin = s.Transliteration
		}
		header = fmt.Sprintf("%s — %d %s", title, len(rows), t("listed"))
		crumb = fmt.Sprintf("%s › %s › %s", home, t("surahs"), latin)
	case ViewCollections:
		columns = []string{t("name"), t("tracks"), ""}
		for _, c := range cat.SurahCollections {
			if strings.TrimSpace(b.Query) != "" && !names.Match(b.Query, c.Title, c.Slug, c.Subtitle) {
				continue
			}
			fav := ""
			if ctx.Lib.IsFavorite("collection", c.Slug) {
				fav = "★ "
			}
			rows = append(rows, newRow(RowAction{Kind: ActOpenCollection, Slug: c.Slug},
				fav+c.Title, strconv.Itoa(c.TrackCount), c.Subtitle))
		}
		header = fmt.Sprintf("%s — %d", t("collections"), len(rows))
		crumb = home + " › " + t("collections")
	case ViewCollection:
		columns = []string{"#", t("name"), t("reciter"), t("status")}
		c := collectionBySlug(cat, b.View.Slug)
		if c == nil {
			b.Rows = nil
			return
		}
		for i, tr := range c.Tracks {
			st := t("gated")
			if tr.AudioURL != "" {
				st = t("playable")
			}
			rows = append(rows, newRow(RowAction{Kind: ActPlayCollection, Slug: b.View.Slug, N: i},
				fmt.Sprintf("%2d", i+1), tr.Title, tr.ReciterName, st))
		}
		header = fmt.Sprintf("%s — %d %s · %s", c.Title, c.TrackCount, t("tracks"), c.Description)
		crumb = fmt.Sprintf("%s › %s › %s", home, t("collections"), c.Title)
	case ViewGroups:
		columns = []string{t("name"), t("listed")}
		for _, g := range cat.ReciterCollections {
			rows = append(rows, newRow(RowAction{Kind: ActOpenGroup, Slug: g.Slug}, g.Title, strconv.Itoa(len(g.ReciterIDs))))
		}
		header = fmt.Sprintf("%s — %d", t("groups"), len(rows))
		crumb = home + " › " + t("groups")
	case ViewGroup:
		columns = []string{"ID", t("name"), t("country"), t("status")}
		g := cat.Group(b.View.Slug)
		title := b.View.Slug
		if g != nil {
			title = g.Title
			for _, id := range g.ReciterIDs {
				if r := cat.Reciter(id); r != nil {
					rows = append(rows, newRow(RowAction{Kind: ActOpenReciter, ID: r.ID},
						strconv.FormatInt(r.ID, 10), r.Name, country(r), accessLabel(r)))
				}
			}
		}
		header = fmt.Sprintf("%s — %d %s", title, len(rows), t("listed"))
		crumb = fmt.Sprintf("%s › %s › %s", home, t("groups"), title)
	case ViewStories:
		columns = []string{t("name"), t("status"), ""}
		for i := range cat.AudioStories {
			s := &cat.AudioStories[i]
			st := t("gated")
			if s.IsFreePreview() {
				st = t("free_preview")
			}
			desc := []rune(s.Description)
			rows = append(rows, newRow(RowAction{Kind: ActPlayStory, ID: s.ID}, s.Title, st, string(desc[:min(80, len(desc))])))
		}
		header = fmt.Sprintf("%s — %d", t("stories"), len(rows))
		crumb = home + " › " + t("stories")
	case ViewFavorites:
		columns = []string{t("name"), ""}
		rows = append(rows, sectionRow(t("favorites")))
		for _, f := range ctx.Lib.Favorites {
			rows = append(rows, newRow(libAction(f), "★ "+f.Title, f.Kind))
		}
		rows = append(rows, sectionRow(t("recent")))
		for _, f := range ctx.Lib.Recent {
			rows = append(rows, newRow(recentAction(f), "↺ "+f.Title, f.Kind))
		}
		header = fmt.Sprintf("%d %s · %d %s", len(ctx.Lib.Favorites), t("favorites"), len(ctx.Lib.Recent), t("recent"))
		crumb = home + " › " + t("favorites")
	}
	b.Rows, b.Columns, b.Header, b.Crumb = rows, columns, header, crumb
	if b.Selected >= len(b.Rows) {
		b.Selected = max(len(b.Rows)-1, 0)
	}
}

type favTarget struct {
	kind  string
	id    any
	title string
}

// FavoriteTarget is the item a favorite toggle applies to: the open object in a
// detail view, otherwise the selected row.
func (b *Browse) FavoriteTarget(ctx Ctx) (favTarget, bool) {
	cat := ctx.Cat
	from := func(a RowAction) (favTarget, bool) {
		switch a.Kind {
		case ActOpenReciter, ActPlayReciterSurah, ActPlayReciterTrack:
			if r := cat.Reciter(a.ID); r != nil {
				return favTarget{"reciter", r.ID, r.Name}, true
			}
		case ActOpenCollection, ActPlayCollection:
			if c := collectionBySlug(cat, a.Slug); c != nil {
				return favTarget{"collection", c.Slug, c.Title}, true
			}
		case ActOpenGroup:
			if g := cat.Group(a.Slug); g != nil {
				return favTarget{"group", g.Slug, g.Title}, true
			}
		case ActOpenSurah:
			if s := cat.Surah(int(a.ID)); s != nil {
				return favTarget{"surah", s.ID, fmt.Sprintf("%d %s", s.ID, s.Transliteration)}, true
			}
		case ActPlayStory:
			for i := range cat.AudioStories {
				if s := &cat.AudioStories[i]; s.ID == a.ID {
					return favTarget{"story", s.ID, s.Title}, true
				}
			}
		}
		return favTarget{}, false
	}
	switch b.View.Kind {
	case ViewReciter:
		return from(RowAction{Kind: ActOpenReciter, ID: b.View.ID})
	case ViewCollection:
		return from(RowAction{Kind: ActOpenCollection, Slug: b.View.Slug})
	case ViewSurah:
		return from(RowAction{Kind: ActOpenSurah, ID: b.View.ID})
	case ViewGroup:
		return from(RowAction{Kind: ActOpenGroup, Slug: b.View.Slug})
	}
	return from(b.CurrentAction())
}
