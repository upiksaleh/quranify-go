package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/download"
	"github.com/upiksaleh/quranify-go/internal/httpx"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/mp3quran"
	"github.com/upiksaleh/quranify-go/internal/names"
	"github.com/upiksaleh/quranify-go/internal/quranify"
	"github.com/upiksaleh/quranify-go/internal/text"
)

// outDir resolves and creates the output folder.
func (a *app) outDir(flag string) (string, error) {
	p := flag
	if p == "" {
		p = a.settings.OutDir
	}
	p = config.ExpandTilde(p)
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", withCode(ExitError, err)
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return p, nil
}

func defaultTranslations(s config.Settings) []string {
	if len(s.Translations) > 0 {
		return s.Translations
	}
	return []string{"id.indonesian", "en.sahih"}
}

func (a *app) writeText(cmd *cobra.Command, out string, ids []string) error {
	for _, id := range ids {
		if _, ok := text.TranslationLabel(id); !ok {
			return usageErr("text.unknownTranslation", id)
		}
	}
	if _, err := text.WriteBundle(cmd.Context(), out, ids, func(m string) { a.println(m) }); err != nil {
		return failWrap("text.loadFailed", err)
	}
	return nil
}

func (a *app) textCmd() *cobra.Command {
	var out string
	var translations []string
	cmd := &cobra.Command{
		Use:     "text",
		Short:   i18n.T("cmd.text.short"),
		Long:    i18n.T("cmd.text.long"),
		Example: "  quranify text --out ./quran-data\n  quranify text --translation en.sahih --translation id.muntakhab",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := a.outDir(out)
			if err != nil {
				return err
			}
			if len(translations) == 0 {
				translations = defaultTranslations(a.settings)
			}
			return a.writeText(cmd, dir, translations)
		},
	}
	cmd.Flags().StringVar(&out, "out", "", i18n.T("flag.out"))
	cmd.Flags().StringArrayVar(&translations, "translation", nil, i18n.T("flag.translation"))
	return cmd
}

type downloadOpts struct {
	reciters   []string
	moshafs    []int64
	allMoshafs bool
	surah      string
	collection string
	out        string
	workers    int
	lang       string
	minFreeGB  float64
	withText   bool
}

func (a *app) downloadCmd() *cobra.Command {
	var o downloadOpts
	cmd := &cobra.Command{
		Use:   "download",
		Short: i18n.T("cmd.download.short"),
		Long:  i18n.T("cmd.download.long"),
		Example: "  quranify download --reciter alafasy --reciter sudais --out ./quran-data\n" +
			"  quranify download --reciter alafasy --surah 1,36,67-114\n" +
			"  quranify download --collection focus-work\n  quranify download --text",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return a.runDownload(cmd, o) },
	}
	f := cmd.Flags()
	f.StringArrayVar(&o.reciters, "reciter", nil, i18n.T("flag.reciter"))
	f.Int64SliceVar(&o.moshafs, "moshaf", nil, i18n.T("flag.moshaf"))
	f.BoolVar(&o.allMoshafs, "all-moshafs", false, i18n.T("flag.allMoshafs"))
	f.StringVar(&o.surah, "surah", "", i18n.T("flag.surahs"))
	f.StringVar(&o.collection, "collection", "", i18n.T("flag.collectionDownload"))
	f.StringVar(&o.out, "out", "", i18n.T("flag.out"))
	f.IntVar(&o.workers, "workers", 0, i18n.T("flag.workers"))
	f.StringVar(&o.lang, "lang", "eng", i18n.T("flag.catalogLang"))
	f.Float64Var(&o.minFreeGB, "min-free-gb", -1, i18n.T("flag.minFree"))
	f.BoolVar(&o.withText, "text", false, i18n.T("flag.withText"))
	return cmd
}

func (a *app) runDownload(cmd *cobra.Command, o downloadOpts) error {
	ctx := cmd.Context()
	if err := checkLang(o.lang); err != nil {
		return err
	}
	if len(o.reciters) == 0 && o.collection == "" && !o.withText {
		return usageErr("download.needTarget")
	}
	var wanted []int
	if o.surah != "" {
		w, err := names.ParseSurahSpec(o.surah)
		if err != nil {
			return usageErr("err.badSurah", err)
		}
		wanted = w
	}
	out, err := a.outDir(o.out)
	if err != nil {
		return err
	}
	workers := o.workers
	if workers <= 0 {
		workers = a.settings.Workers
	}
	minFree := o.minFreeGB
	if minFree < 0 {
		minFree = a.settings.MinFreeGB
	}
	if o.withText {
		if err := a.writeText(cmd, out, defaultTranslations(a.settings)); err != nil {
			return err
		}
		if len(o.reciters) == 0 && o.collection == "" {
			return nil
		}
	}
	cat, err := a.loadMP3(ctx, o.lang, false)
	if err != nil {
		return err
	}
	var jobs []download.Job
	if o.collection != "" {
		qf, err := a.loadQuranify(ctx, false)
		if err != nil {
			return err
		}
		col := qf.Collection(o.collection)
		if col == nil {
			slugs := make([]string, 0, len(qf.SurahCollections))
			for _, c := range qf.SurahCollections {
				slugs = append(slugs, c.Slug)
			}
			a.warnf("%s", i18n.T("quranify.collectionNotFound", o.collection))
			a.warnf("%s", i18n.T("download.slugs", strings.Join(slugs, ", ")))
			return silent(ExitError)
		}
		maps := quranify.BuildReciterMaps(qf, cat)
		a.println(i18n.T("download.collection", col.Title, col.TrackCount))
		skipped := 0
		for _, t := range col.Tracks {
			tm := quranify.MapTrack(t, col.Page, cat, maps)
			if !tm.Mapped() {
				skipped++
				a.println(i18n.T("download.skipTrack", t.Title, tm.Reason))
				continue
			}
			rec, ok := cat.Reciter(tm.MP3ReciterID)
			if !ok {
				continue
			}
			for i := range rec.Moshafs {
				m := &rec.Moshafs[i]
				if m.ID != tm.MoshafID {
					continue
				}
				j, err := download.Plan(rec, m, []int{tm.SurahNumber}, out)
				if err != nil {
					a.warnf("%v", err)
				}
				jobs = append(jobs, j...)
			}
		}
		a.println(i18n.T("download.skippedOnly", skipped))
	}
	if len(o.reciters) > 0 {
		recs, errs := cat.MatchReciters(o.reciters)
		for _, e := range errs {
			a.warnf("%s", e)
		}
		if len(recs) == 0 && len(jobs) == 0 {
			return silent(ExitError)
		}
		for _, rec := range recs {
			picked, note := mp3quran.SelectMoshafs(rec, o.moshafs, o.allMoshafs)
			if note != "" {
				a.warnf("%s", note)
			}
			for _, m := range picked {
				surahs := m.SurahList
				if wanted != nil {
					surahs = nil
					var missing []int
					for _, s := range wanted {
						if m.Has(s) {
							surahs = append(surahs, s)
						} else {
							missing = append(missing, s)
						}
					}
					if len(missing) > 0 {
						a.warnf("%s", i18n.T("download.missing", rec.DisplayName(), m.ID, intList(missing)))
					}
				}
				if len(surahs) == 0 {
					continue
				}
				j, err := download.Plan(rec, m, surahs, out)
				if err != nil {
					a.warnf("%v", err)
				}
				jobs = append(jobs, j...)
			}
		}
	}
	jobs = download.Dedup(jobs)
	if len(jobs) == 0 {
		return failErr("download.nothing")
	}
	if cache.Offline() {
		return failErr("download.offline")
	}
	a.println(i18n.T("download.start", len(jobs), filepath.Join(out, "audio"), workers))
	p := newProgress(a, jobs)
	counts := download.Run(ctx, jobs, download.Options{Workers: workers, MinFreeGB: minFree, Progress: p.event})
	p.finish()
	if (ctx.Err() != nil || counts.Halted) && counts.Stopped > 0 {
		a.println(i18n.T("download.interrupted"))
	}
	a.println(rule())
	a.println(i18n.T("download.summary", counts.OK, counts.Skipped, counts.Failed, counts.Stopped, httpx.FormatBytes(counts.Bytes)))
	if counts.Failed > 0 || counts.Stopped > 0 {
		return silent(ExitError)
	}
	return nil
}

func intList(v []int) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = fmt.Sprint(n)
	}
	return strings.Join(parts, ", ")
}

// progress prints one line per finished file and keeps a live total line
// at the bottom when stdout is a terminal.
type progress struct {
	a     *app
	jobs  []download.Job
	mu    sync.Mutex
	tty   bool
	done  int
	bytes int64
}

func newProgress(a *app, jobs []download.Job) *progress {
	return &progress{a: a, jobs: jobs, tty: a.stdout == os.Stdout && term.IsTerminal(int(os.Stdout.Fd()))}
}

func (p *progress) clear() {
	if p.tty {
		fmt.Fprint(p.a.stdout, "\r\x1b[2K")
	}
}

func (p *progress) bar() {
	if !p.tty {
		return
	}
	total := len(p.jobs)
	width := 30
	fill := 0
	if total > 0 {
		fill = p.done * width / total
	}
	fmt.Fprintf(p.a.stdout, "%s%s %s  %s", strings.Repeat("█", fill), strings.Repeat("░", width-fill),
		i18n.T("download.files", p.done, total), httpx.FormatBytes(p.bytes))
}

func (p *progress) event(e download.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch e.Kind {
	case download.EventBytes:
		p.bytes += e.Delta
	case download.EventDone:
		p.done = e.Done
		p.clear()
		size := ""
		if e.Index >= 0 && e.Index < len(p.jobs) {
			if st, err := os.Stat(p.jobs[e.Index].Path); err == nil {
				size = "  " + httpx.FormatBytes(st.Size())
			}
		}
		errText := ""
		if e.Err != nil {
			errText = fmt.Sprintf("  (%v)", e.Err)
		}
		name := ""
		if e.Index >= 0 && e.Index < len(p.jobs) {
			name = p.jobs[e.Index].Display()
		}
		fmt.Fprintf(p.a.stdout, "[%d/%d] %s  %s%s%s\n", e.Done, e.Total, name, download.StatusLabel(e.Status), size, errText)
	case download.EventLog:
		p.clear()
		fmt.Fprintln(p.a.stdout, e.Message)
	default:
		return
	}
	p.clear()
	p.bar()
}

func (p *progress) finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clear()
}
