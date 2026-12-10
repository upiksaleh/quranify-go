package cli

import (
	"os"
	"strconv"
	"strings"

	"github.com/mattn/go-runewidth"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/quran"
	"github.com/upiksaleh/quranify-go/internal/rtl"
	"github.com/upiksaleh/quranify-go/internal/text"
)

func termWidth() int {
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 20 {
		return w
	}
	if v, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && v > 20 {
		return v
	}
	return 80
}

// parseAyahRange accepts "7" or "3-9".
func parseAyahRange(spec string, max int) (int, int, bool) {
	if spec == "" {
		return 1, max, true
	}
	lo, hi, isRange := strings.Cut(spec, "-")
	a, err := strconv.Atoi(strings.TrimSpace(lo))
	if err != nil {
		return 0, 0, false
	}
	b := a
	if isRange {
		if b, err = strconv.Atoi(strings.TrimSpace(hi)); err != nil {
			return 0, 0, false
		}
	}
	if a < 1 || b < a || b > max {
		return 0, 0, false
	}
	return a, b, true
}

func wrapPlain(s string, width int) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(s) {
		switch {
		case cur == "":
			cur = w
		case runewidth.StringWidth(cur)+1+runewidth.StringWidth(w) <= width:
			cur += " " + w
		default:
			lines = append(lines, cur)
			cur = w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func (a *app) readCmd() *cobra.Command {
	var ayahs, local string
	var translations []string
	var noTranslation, plain bool
	var width int
	cmd := &cobra.Command{
		Use:     "read <surah>",
		Short:   i18n.T("cmd.read.short"),
		Long:    i18n.T("cmd.read.long"),
		Example: "  quranify read 1\n  quranify read 2 --ayah 255\n  quranify read 36 --ayah 1-12 --translation en.sahih\n  quranify read 112 --arabic-script uthmani --ayah-marker ornament",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := strconv.Atoi(strings.TrimSpace(args[0]))
			meta, ok := quran.Get(n)
			if err != nil || !ok {
				return usageErr("surah.outOfRange", args[0])
			}
			from, to, ok := parseAyahRange(ayahs, meta.Verses)
			if !ok {
				return usageErr("read.badAyah", ayahs, meta.Verses)
			}
			if len(translations) == 0 && !noTranslation {
				translations = defaultTranslations(a.settings)
			}
			if noTranslation {
				translations = nil
			}
			for _, id := range translations {
				if _, ok := text.TranslationLabel(id); !ok {
					return usageErr("text.unknownTranslation", id)
				}
			}
			store := text.Default
			if local != "" {
				store.AddRoot(local)
			} else if a.settings.OutDir != "" {
				store.AddRoot(a.settings.OutDir)
			}
			ctx := cmd.Context()
			corpus, err := store.Script(ctx, string(a.rtl.Script))
			if err != nil {
				return failWrap("text.loadFailed", err)
			}
			trans := make([]text.Corpus, 0, len(translations))
			for _, id := range translations {
				c, err := store.Translation(ctx, id)
				if err != nil {
					return failWrap("text.loadFailed", err)
				}
				trans = append(trans, c)
			}
			if width <= 0 {
				width = min(termWidth(), 100)
			}
			opts := a.rtl
			if plain {
				opts.Shaping = false
			}
			a.println(i18n.T("read.header", meta.Number, meta.Name, meta.Meaning(i18n.Current()), meta.RevelationLabel(), meta.Verses))
			pad := func(s string) string {
				if plain {
					return s
				}
				return rtl.PadLeft(s, width)
			}
			a.println(pad(rtl.ShapeText(meta.Arabic, opts)))
			a.println(strings.Repeat("─", width))
			for ay := from; ay <= to; ay++ {
				k := text.Key{Surah: n, Ayah: ay}
				basmala, verse := corpus.SplitBasmala(k)
				if basmala != "" {
					b := rtl.ShapeText(basmala, opts)
					if !plain {
						b = strings.Repeat(" ", max((width-rtl.Width(b))/2, 0)) + b
					}
					a.println(b)
					a.println()
				}
				for _, l := range rtl.FormatAyah(verse, ay, width, !plain, opts) {
					a.println(l)
				}
				for i, c := range trans {
					t := c[k]
					if t == "" {
						continue
					}
					label := translations[i]
					for j, l := range wrapPlain(t, width-2) {
						if j == 0 && len(trans) > 1 {
							a.printf("  %s\n", "["+label+"]")
						}
						a.printf("  %s\n", l)
					}
				}
				if ay < to {
					a.println()
				}
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&ayahs, "ayah", "", i18n.T("flag.ayah"))
	f.StringArrayVar(&translations, "translation", nil, i18n.T("flag.translation"))
	f.BoolVar(&noTranslation, "no-translation", false, i18n.T("flag.noTranslation"))
	f.StringVar(&local, "local", "", i18n.T("flag.localText"))
	f.IntVar(&width, "width", 0, i18n.T("flag.width"))
	f.BoolVar(&plain, "plain", false, i18n.T("flag.plain"))
	return cmd
}
