package cli

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/httpx"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/mp3quran"
	"github.com/upiksaleh/quranify-go/internal/player"
	"github.com/upiksaleh/quranify-go/internal/quranify"
	"github.com/upiksaleh/quranify-go/internal/text"
)

func (a *app) cacheCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache",
		Short: i18n.T("cmd.cache.short"),
		Long:  i18n.T("cmd.cache.long"),
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return a.cacheInfo() },
	}
	info := &cobra.Command{
		Use:   "info",
		Short: i18n.T("cmd.cacheInfo.short"),
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return a.cacheInfo() },
	}
	clear := &cobra.Command{
		Use:   "clear",
		Short: i18n.T("cmd.cacheClear.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := cache.Clear(); err != nil {
				return withCode(ExitError, err)
			}
			a.println(i18n.T("cache.cleared", config.CacheDir()))
			return nil
		},
	}
	var withText, withAmbient bool
	refresh := &cobra.Command{
		Use:   "refresh",
		Short: i18n.T("cmd.cacheRefresh.short"),
		Long:  i18n.T("cmd.cacheRefresh.long"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			failed := false
			step := func(label string, err error) {
				if err != nil {
					failed = true
					a.warnf("✗ %s: %v", label, err)
					return
				}
				a.println("✓ " + label)
			}
			_, _, err := quranify.Load(ctx, true)
			step(i18n.T("cache.itemQuranify"), err)
			for _, lang := range []string{"eng", "ar"} {
				_, _, err := mp3quran.Load(ctx, lang, mp3quran.LoadOptions{Refresh: true})
				step(i18n.T("cache.itemMP3", lang), err)
			}
			if withText {
				for _, s := range text.Scripts {
					_, err := text.FetchScript(ctx, s)
					step(i18n.T("cache.itemScript", s), err)
				}
				for _, id := range defaultTranslations(a.settings) {
					_, err := text.FetchTranslation(ctx, id)
					step(i18n.T("cache.itemTranslation", id), err)
				}
			}
			if withAmbient {
				for _, p := range player.Presets {
					_, err := player.PresetFile(ctx, p)
					step(i18n.T("cache.itemAmbient", p.Label()), err)
				}
			}
			if failed {
				return silent(ExitError)
			}
			return nil
		},
	}
	refresh.Flags().BoolVar(&withText, "text", false, i18n.T("flag.cacheText"))
	refresh.Flags().BoolVar(&withAmbient, "ambient", false, i18n.T("flag.cacheAmbient"))
	cmd.AddCommand(info, clear, refresh)
	return cmd
}

func (a *app) cacheInfo() error {
	entries, err := cache.List()
	if err != nil {
		return withCode(ExitError, err)
	}
	a.println(i18n.T("cache.dir", config.CacheDir()))
	mode := i18n.T("cache.online")
	if cache.Offline() {
		mode = i18n.T("cache.offline")
	}
	a.println(i18n.T("cache.mode", mode))
	a.println(rule())
	var total int64
	for _, e := range entries {
		total += e.Size
		age := "-"
		if !e.FetchedAt.IsZero() {
			age = humanAge(time.Since(e.FetchedAt))
		}
		a.printf("  %-44s %10s  %s\n", e.Name, httpx.FormatBytes(e.Size), i18n.T("cache.age", age))
	}
	a.println(rule())
	a.println(i18n.T("cache.total", len(entries), httpx.FormatBytes(total)))
	return nil
}

func humanAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return i18n.T("age.seconds", int(d.Seconds()))
	case d < time.Hour:
		return i18n.T("age.minutes", int(d.Minutes()))
	case d < 48*time.Hour:
		return i18n.T("age.hours", int(d.Hours()))
	}
	return i18n.T("age.days", int(d.Hours()/24))
}
