package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/mp3quran"
	"github.com/upiksaleh/quranify-go/internal/quranify"
	"github.com/upiksaleh/quranify-go/internal/rtl"
)

func (a *app) printJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return withCode(ExitError, err)
	}
	a.println(string(b))
	return nil
}

// staleNote tells the user that cached data is being used after a failed refresh.
func (a *app) staleNote(info cache.Info) {
	if info.Stale {
		a.warnf("%s", i18n.T("cache.staleUsed", info.FetchedAt.Local().Format("2006-01-02 15:04")))
	}
}

func (a *app) loadMP3(ctx context.Context, lang string, refresh bool) (*mp3quran.Catalog, error) {
	cat, info, err := mp3quran.Load(ctx, lang, mp3quran.LoadOptions{Refresh: refresh})
	if err != nil {
		return nil, withCode(ExitError, err)
	}
	a.staleNote(info)
	return cat, nil
}

func (a *app) loadQuranify(ctx context.Context, refresh bool) (*quranify.Catalog, error) {
	cat, info, err := quranify.Load(ctx, refresh)
	if err != nil {
		return nil, withCode(ExitError, err)
	}
	a.staleNote(info)
	return cat, nil
}

func checkLang(lang string) error {
	if lang != "eng" && lang != "ar" {
		return usageErr("err.badChoice", "--lang", lang, "eng, ar")
	}
	return nil
}

func (a *app) listQariCmd() *cobra.Command {
	var lang string
	var complete, asJSON, refresh bool
	cmd := &cobra.Command{
		Use:     "list-qari [query]",
		Short:   i18n.T("cmd.listQari.short"),
		Example: "  quranify list-qari alafasy\n  quranify list-qari --complete --json",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkLang(lang); err != nil {
				return err
			}
			cat, err := a.loadMP3(cmd.Context(), lang, refresh)
			if err != nil {
				return err
			}
			query := ""
			if len(args) > 0 {
				query = args[0]
			}
			var recs []*mp3quran.Reciter
			for _, r := range cat.Hits(query) {
				if !complete || r.HasComplete() {
					recs = append(recs, r)
				}
			}
			if asJSON {
				if recs == nil {
					recs = []*mp3quran.Reciter{}
				}
				if err := a.printJSON(recs); err != nil {
					return err
				}
				if len(recs) == 0 {
					return silent(ExitError)
				}
				return nil
			}
			if len(recs) == 0 {
				return failErr("mp3quran.noMatch", query)
			}
			full, moshafs := 0, 0
			for _, r := range recs {
				moshafs += len(r.Moshafs)
				if r.HasComplete() {
					full++
				}
			}
			header := i18n.T("listQari.header", len(recs), moshafs, full)
			if query != "" {
				header += "  " + i18n.T("listQari.search", query)
			}
			a.println(header)
			a.println(rule())
			for _, r := range recs {
				name := r.DisplayName()
				if lang == "ar" {
					name = rtl.ShapeText(name, a.rtl)
				}
				a.printf("%5d  %s\n", r.ID, name)
				for _, m := range r.Moshafs {
					state := i18n.T("mp3quran.partial")
					if m.Complete {
						state = i18n.T("mp3quran.complete")
					}
					a.printf("       moshaf %-6d  %s  ·  %-8s  %3d %s (%s)\n", m.ID, m.Riwayah, m.Style, m.SurahCount, i18n.T("word.surah"), state)
				}
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&lang, "lang", "eng", i18n.T("flag.catalogLang"))
	f.BoolVar(&complete, "complete", false, i18n.T("flag.complete"))
	f.BoolVar(&asJSON, "json", false, i18n.T("flag.json"))
	f.BoolVar(&refresh, "refresh", false, i18n.T("flag.refresh"))
	return cmd
}

func (a *app) listQuranifyCmd() *cobra.Command {
	var asJSON, withMap, refresh bool
	cmd := &cobra.Command{
		Use:       "list-quranify [type]",
		Short:     i18n.T("cmd.listQuranify.short"),
		Long:      i18n.T("cmd.listQuranify.long", strings.Join(quranify.Types, ", ")),
		Example:   "  quranify list-quranify reciters --map\n  quranify list-quranify collections\n  quranify list-quranify surahs --json",
		Args:      cobra.MaximumNArgs(1),
		ValidArgs: append([]string{"all"}, quranify.Types...),
		RunE: func(cmd *cobra.Command, args []string) error {
			raw := "all"
			if len(args) > 0 {
				raw = args[0]
			}
			typ, ok := quranify.CanonicalType(raw)
			if !ok {
				return usageErr("listQuranify.badType", raw, strings.Join(quranify.Types, ", "))
			}
			ctx := cmd.Context()
			cat, err := a.loadQuranify(ctx, refresh)
			if err != nil {
				return err
			}
			var maps map[int64]quranify.ReciterMap
			var mp3 *mp3quran.Catalog
			if withMap && (typ == "all" || typ == "reciters" || typ == "collections") {
				a.warnf("%s", i18n.T("listQuranify.loadingMap"))
				if m, info, err := mp3quran.Load(ctx, "eng", mp3quran.LoadOptions{}); err != nil {
					a.warnf("%s", i18n.T("listQuranify.mapFailed", err))
				} else {
					a.staleNote(info)
					mp3, maps = m, quranify.BuildReciterMaps(cat, m)
				}
			}
			if asJSON {
				return a.printJSON(quranifyJSON(cat, typ, maps, mp3))
			}
			a.printQuranify(cat, typ, maps, mp3)
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&asJSON, "json", false, i18n.T("flag.json"))
	f.BoolVar(&withMap, "map", false, i18n.T("flag.map"))
	f.BoolVar(&refresh, "refresh", false, i18n.T("flag.refresh"))
	return cmd
}

func quranifyJSON(cat *quranify.Catalog, typ string, maps map[int64]quranify.ReciterMap, mp3 *mp3quran.Catalog) any {
	switch {
	case typ == "all":
		stats := map[string]any{}
		for k, v := range cat.Stats {
			stats[k] = v
		}
		if maps != nil {
			stats["mapping"] = quranify.CoverageSummary(cat, maps, mp3)
		}
		return map[string]any{"stats": stats, "types": quranify.Types}
	case typ == "reciters" && maps != nil:
		out := make([]map[string]any, 0, len(cat.Reciters))
		for _, r := range cat.Reciters {
			b, _ := json.Marshal(r)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			if rm, ok := maps[r.ID]; ok {
				m["mapping"] = rm
			} else {
				m["mapping"] = nil
			}
			out = append(out, m)
		}
		return out
	}
	return cat.Items(typ)
}

func (a *app) printQuranify(cat *quranify.Catalog, typ string, maps map[int64]quranify.ReciterMap, mp3 *mp3quran.Catalog) {
	switch typ {
	case "all":
		a.println(i18n.T("listQuranify.title"))
		a.println(i18n.T("listQuranify.source"))
		a.println(rule())
		keys := make([]string, 0, len(cat.Stats))
		for k := range cat.Stats {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			a.printf("  %-28s  %v\n", k, cat.Stats[k])
		}
		if maps != nil {
			c := quranify.CoverageSummary(cat, maps, mp3)
			a.println()
			a.println(i18n.T("listQuranify.mapping"))
			b, _ := json.Marshal(c)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			mk := make([]string, 0, len(m))
			for k := range m {
				mk = append(mk, k)
			}
			sort.Strings(mk)
			for _, k := range mk {
				a.printf("  %-28s  %v\n", k, m[k])
			}
		}
		a.println()
		a.println(i18n.T("listQuranify.types", strings.Join(quranify.Types, ", ")))
	case "reciters":
		a.printf("reciters: %s\n", i18n.T("word.items", len(cat.Reciters)))
		a.println(rule())
		for _, r := range cat.Reciters {
			flag := ""
			if rm, ok := maps[r.ID]; ok {
				if rm.Mapped() {
					flag = fmt.Sprintf("  → MP3Quran %d %s", rm.MP3ReciterID, rm.MP3ReciterName)
				} else {
					flag = "  → " + quranify.OnlyNote
				}
			}
			country := r.CountryCode
			if country == "" {
				country = "?"
			}
			a.printf("%6d  %-5s  %-34s [%s]%s\n", r.ID, country, r.Name, accessLabel(r.AccessKind()), flag)
		}
	case "collections":
		a.printf("collections: %s\n", i18n.T("word.items", len(cat.SurahCollections)))
		a.println(rule())
		for i := range cat.SurahCollections {
			c := &cat.SurahCollections[i]
			a.printf("  %-32s  %s  (%s)\n", c.Slug, c.Title, i18n.T("listQuranify.collectionInfo", c.TrackCount, c.IsSpecial))
			a.printf("    %s\n", c.Page)
			if maps != nil {
				mapped, clips := 0, 0
				for _, t := range c.Tracks {
					if quranify.MapTrack(t, c.Page, mp3, maps).Mapped() {
						mapped++
					}
					if t.IsClipOrSpecial {
						clips++
					}
				}
				a.printf("    %s\n", i18n.T("listQuranify.collectionMapped", mapped, c.TrackCount, clips))
			}
		}
	case "reciter-collections":
		a.printf("reciter-collections: %s\n", i18n.T("word.items", len(cat.ReciterCollections)))
		a.println(rule())
		for _, g := range cat.ReciterCollections {
			a.printf("  %-20s  %s  (%s)  %s\n", g.Slug, g.Title, i18n.T("listQuranify.qariCount", len(g.ReciterIDs)), g.Page)
		}
	case "stories":
		a.printf("stories: %s\n", i18n.T("word.items", len(cat.AudioStories)))
		a.println(rule())
		for i := range cat.AudioStories {
			s := &cat.AudioStories[i]
			state := quranify.ErrGated.Error()
			if s.IsFreePreview() {
				state = i18n.T("listQuranify.freePreview")
			}
			a.printf("  %d. %s  [%s]\n", s.ID, s.Title, state)
			a.printf("     %s\n", truncateRunes(s.Description, 160))
			a.printf("     %s  →  %s\n", quranify.OnlyNote, quranify.HomeURL("en"))
		}
	case "surahs":
		a.printf("surahs: %s\n", i18n.T("word.items", len(cat.Surahs)))
		a.println(rule())
		for _, s := range cat.Surahs {
			a.printf("  %3d  %-16s  %s  (%s, %s)\n", s.ID, s.Transliteration, rtl.ShapeText(s.NameArabic, a.rtl), s.RevelationType, i18n.T("word.verses", s.TotalVerses))
		}
	case "languages":
		for _, l := range cat.SiteLanguages {
			a.printf("  %-4s  %-12s  %-20s  %s\n", l.Code, l.Name, rtl.ShapeText(l.Native, a.rtl), l.URL)
		}
	default:
		items, _ := json.Marshal(cat.Items(typ))
		var arr []any
		_ = json.Unmarshal(items, &arr)
		a.printf("%s: %s\n", typ, i18n.T("word.items", len(arr)))
		for _, it := range arr {
			if m, ok := it.(map[string]any); ok {
				if u, ok := m["url"].(string); ok {
					a.printf("  %s\n", u)
					continue
				}
			}
			if s, ok := it.(string); ok {
				a.printf("  %s\n", s)
				continue
			}
			b, _ := json.Marshal(it)
			a.printf("  %s\n", b)
		}
	}
}

func accessLabel(k quranify.AccessKind) string {
	switch k {
	case quranify.AccessStream:
		return i18n.T("access.stream")
	case quranify.AccessCollection:
		return i18n.T("access.collection")
	}
	return i18n.T("access.none")
}

func truncateRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}
