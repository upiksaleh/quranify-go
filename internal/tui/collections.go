package tui

import (
	"fmt"
	"strconv"

	"github.com/ohp1x/saleh-cli/internal/quran"
	"github.com/ohp1x/saleh-cli/internal/rtl"
	"github.com/ohp1x/saleh-cli/internal/theme"
)

func colSubLabels() []string {
	return []string{t("tui.collections"), t("tui.groups"), t("tui.stories"), "MP3Quran", t("tui.catalog")}
}

func (m *Model) drawCollections(c *Canvas, r Rect) {
	r = m.subtabBar(c, r, colSubLabels(), m.colSub)
	switch m.colSub {
	case ColCollections:
		m.drawPanes(c, r, BColList, BColDetail)
	case ColGroups:
		m.drawPanes(c, r, BGrpList, BGrpDetail)
	case ColStories:
		if !m.catalogNotice(c, r) {
			m.drawBrowse(c, r, BStories, true)
		}
	case ColMP3:
		m.drawMP3(c, r)
	case ColCatalog:
		if !m.catalogNotice(c, r) {
			m.drawCatalog(c, r)
		}
	}
}

func checkbox(on bool) string {
	switch {
	case theme.ASCII() && on:
		return "[x]"
	case theme.ASCII():
		return "[ ]"
	case on:
		return "◉"
	}
	return "○"
}

func (m *Model) drawMP3(c *Canvas, r Rect) {
	if m.mp3 == nil {
		msg := m.mp3Status
		if m.mp3Loading {
			msg = spinner() + " " + t("tui.loadingMP3")
		} else if msg == "" {
			msg = t("tui.mp3Hint")
		}
		c.Put(r.X+2, r.Y+1, msg, fg(theme.Text2), r.W-4)
		if !m.mp3Loading {
			c.Put(r.X+2, r.Y+2, t("tui.retryMP3"), fg(theme.Dim), r.W-4)
		}
		return
	}
	focus := m.curFocus()
	lr, dr := m.splitPanes(r, focus)
	if lr.W > 0 {
		qs := m.qariList()
		rows := make([]Row, len(qs))
		for i, q := range qs {
			complete := ""
			if q.HasComplete() {
				complete = "114"
			}
			fav := ""
			if m.lib.IsFavorite("qari", q.ID) {
				fav = star()
			}
			rows[i] = Row{Cells: []string{fav + q.DisplayName(), strconv.Itoa(len(q.Moshafs)), complete}}
		}
		header := t("tui.mp3Header", len(qs))
		if m.qari.complete {
			header += " · " + t("tui.completeOnly")
		}
		if m.qari.query != "" {
			header += " · /" + m.qari.query
		}
		if n := len(m.qari.marked); n > 0 {
			header += " · " + t("tui.nMarked", n)
		}
		m.drawTable(c, lr, rows, &m.qari.list, tableOpts{
			header: header, titles: []string{t("tui.col.name"), t("tui.col.moshafs"), t("tui.col.complete")},
			cols: []Col{{16, true, 0, false}, {7, false, 2, true}, {8, false, 1, true}}, focused: focus == FocusList,
			listID: listQari, empty: t("tui.empty"),
			mark: func(i int) string { return checkbox(m.qari.marked[qs[i].ID]) },
			rowStyle: func(i int) (Sty, bool) {
				if qs[i].ID == m.sur.reciter {
					return fg(theme.Acc), true
				}
				return Sty{}, false
			},
		})
	}
	if lr.W > 0 && dr.W > 0 {
		m.vsep(c, lr.Right(), r.Y, r.H)
	}
	if dr.W == 0 {
		return
	}
	rec, mo := m.surahReciter(), m.surahMoshaf()
	if rec == nil || mo == nil {
		c.Put(dr.X+2, dr.Y+1, t("tui.pickQari"), fg(theme.Dim), dr.W-4)
		return
	}
	inner := dr
	if inner.H > 8 {
		used := m.buttons(c, inner, []btn{
			{glyphPlay() + " " + t("btn.play"), btnPlayAll},
			{"+ " + t("btn.queueAll"), btnAddAll},
			{theme.Glyph(theme.IconOffline) + " " + t("btn.download"), btnDownload},
			{"m " + t("btn.moshaf"), btnMoshaf},
		})
		inner = Rect{inner.X, inner.Y + used, inner.W, inner.H - used}
	}
	rows := make([]Row, len(mo.SurahList))
	for i, n := range mo.SurahList {
		s, _ := quran.Get(n)
		rows[i] = Row{Cells: []string{fmt.Sprintf("%3d", n), s.Name, rtl.ShapeText(s.Arabic, m.rtl), s.Meaning(currentLang()), strconv.Itoa(s.Verses)}}
	}
	header := fmt.Sprintf("%s · %s · %s", rec.DisplayName(), mo.Name, t("tui.nSurahs", len(mo.SurahList)))
	if n := len(m.sur.marked); n > 0 {
		header += " · " + t("tui.nMarked", n)
	}
	list := mo.SurahList
	m.drawTable(c, inner, rows, &m.sur.list, tableOpts{
		header: header, titles: []string{"#", t("tui.col.latin"), t("tui.col.arabic"), t("tui.col.meaning"), t("tui.col.ayahs")},
		cols:    []Col{{3, false, 0, true}, {12, true, 0, false}, {10, false, 2, true}, {12, true, 1, false}, {5, false, 3, true}},
		focused: focus == FocusDetail, listID: listMP3Surah,
		mark: func(i int) string { return checkbox(m.sur.marked[list[i]]) },
	})
}

type catItem struct {
	cells  []string
	action Action
}

func (m *Model) catalogItems() []catItem {
	cat := m.cat
	var out []catItem
	switch CatalogTypes[m.catType] {
	case "reciters":
		for i := range cat.Reciters {
			r := &cat.Reciters[i]
			out = append(out, catItem{[]string{strconv.FormatInt(r.ID, 10), r.Name, country(r), accessLabel(r)}, Action{Kind: ActOpenReciter, ID: r.ID}})
		}
	case "collections":
		for _, c := range cat.SurahCollections {
			out = append(out, catItem{[]string{c.Slug, c.Title, strconv.Itoa(c.TrackCount), c.Subtitle}, Action{Kind: ActOpenCollection, Slug: c.Slug}})
		}
	case "reciter-collections":
		for _, g := range cat.ReciterCollections {
			out = append(out, catItem{[]string{g.Slug, g.Title, strconv.Itoa(len(g.ReciterIDs)), ""}, Action{Kind: ActOpenGroup, Slug: g.Slug}})
		}
	case "stories":
		for _, s := range cat.AudioStories {
			st := t("tui.gated")
			if s.IsFreePreview() {
				st = t("tui.freePreview")
			}
			out = append(out, catItem{[]string{strconv.FormatInt(s.ID, 10), s.Title, st, s.Slug}, Action{Kind: ActPlayStory, ID: s.ID}})
		}
	case "surahs":
		for _, s := range cat.Surahs {
			out = append(out, catItem{[]string{strconv.Itoa(s.ID), s.Transliteration, surahMeaning(cat, s.ID), strconv.Itoa(s.TotalVerses)}, Action{Kind: ActOpenSurah, ID: int64(s.ID)}})
		}
	case "languages":
		for _, l := range cat.SiteLanguages {
			out = append(out, catItem{[]string{l.Code, l.Name, l.Native, l.Dir}, Action{}})
		}
	}
	return out
}

func (m *Model) drawCatalog(c *Canvas, r Rect) {
	x := r.X + 1
	for i, typ := range CatalogTypes {
		label := " " + t("tui.cat."+typ) + " "
		sty := on(theme.Text2, theme.Bg3)
		if i == m.catType {
			sty = activeChip()
		}
		if x+width(label) > r.Right() {
			break
		}
		w := c.Put(x, r.Y, label, sty, r.Right()-x)
		m.addHit(Rect{x, r.Y, w, 1}, hRow, listCatTypes, i)
		x += w + 1
	}
	items := m.catalogItems()
	rows := make([]Row, len(items))
	for i, it := range items {
		rows[i] = Row{Cells: it.cells, Action: it.action}
	}
	m.drawTable(c, Rect{r.X, r.Y + 2, r.W, r.H - 2}, rows, &m.catList, tableOpts{
		header:  fmt.Sprintf("%s · %d", t("tui.cat."+CatalogTypes[m.catType]), len(items)),
		titles:  catalogTitles(CatalogTypes[m.catType]),
		cols:    []Col{{6, false, 1, false}, {18, true, 0, false}, {10, false, 2, false}, {12, true, 3, false}},
		focused: true, listID: listCatalog,
	})
}

func catalogTitles(typ string) []string {
	col := func(k string) string { return t("tui.col." + k) }
	switch typ {
	case "reciters":
		return []string{col("id"), col("name"), col("country"), col("status")}
	case "collections":
		return []string{col("slug"), col("name"), col("tracks"), col("about")}
	case "reciter-collections":
		return []string{col("slug"), col("name"), col("listed"), ""}
	case "stories":
		return []string{col("id"), col("name"), col("status"), col("slug")}
	case "surahs":
		return []string{"#", col("latin"), col("meaning"), col("ayahs")}
	}
	return []string{col("id"), col("name"), col("native"), col("dir")}
}
