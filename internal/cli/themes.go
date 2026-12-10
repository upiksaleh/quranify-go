package cli

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/theme"
)

func themeEnv() string {
	v, _ := config.Env("THEME")
	return v
}

func (a *app) themesCmd() *cobra.Command {
	var preview bool
	cmd := &cobra.Command{
		Use:     "themes [name|path]",
		Short:   i18n.T("cmd.themes.short"),
		Long:    i18n.T("cmd.themes.long", config.ThemesDir()),
		Example: "  quranify themes\n  quranify themes fajar\n  quranify themes ~/my-theme.toml --preview",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			dir := config.ThemesDir()
			cat := theme.LoadCatalog(dir)
			active := theme.Resolve(a.theme, themeEnv(), a.settings, nil, cat)
			if len(args) == 1 {
				return a.showTheme(args[0], cat, preview)
			}
			a.println(i18n.T("themes.header"))
			for _, t := range cat.Themes {
				on := " "
				if t.ID == active.Theme.ID {
					on = "*"
				}
				src := i18n.T("themes.builtin")
				if t.IsCustom() {
					src = i18n.T("themes.custom")
				}
				a.printf("  %s %-16s %-18s %s %-6s %s\n", on, t.ID, t.Name, t.Kind.Icon(), t.Kind.Label(), src)
			}
			a.println()
			a.println(i18n.T("themes.folder", dir))
			a.println(i18n.T("themes.precedence", theme.DefaultID))
			a.println(i18n.T("themes.profile", theme.CurrentProfile().Label()))
			for _, w := range active.Warnings {
				a.println("⚠ " + w)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&preview, "preview", false, i18n.T("flag.preview"))
	return cmd
}

func (a *app) showTheme(spec string, cat *theme.Catalog, preview bool) error {
	r := theme.Resolve(spec, "", a.settings, nil, cat)
	if r.Source != theme.FromFlag {
		return failErr("themes.notFound", spec)
	}
	t := r.Theme
	a.printf("%s (%s) · %s\n", t.Name, t.ID, t.Kind.Label())
	a.println(t.Describe())
	if t.Path != "" {
		a.println(i18n.T("themes.file", t.Path))
	}
	var base *theme.Theme
	if t.Extends != "" && t.Extends != t.ID {
		a.println(i18n.T("themes.extends", t.Extends))
		if b, ok := cat.Find(t.Extends); ok {
			base = b
			a.println(i18n.T("themes.changedMark"))
		}
	}
	for _, tok := range theme.Tokens {
		s := t.Get(tok)
		mark := " "
		if base != nil && base.Get(tok) != s {
			mark = "*"
		}
		sample := ""
		if preview {
			if c := s.Color(theme.CurrentProfile()); c != nil {
				sample = "  " + lipglossBlock(c)
			}
		}
		a.printf("  %s %-22s %s  256:%-3d 16:%s%s\n", mark, tok.Key(), s.Hex(), s.Idx, s.ANSILabel(), sample)
	}
	seen := map[string]bool{}
	for _, w := range cat.WarningsFor(t) {
		seen[w] = true
		a.println("⚠ " + w)
	}
	for _, w := range r.Warnings {
		if !seen[w] && !contains(cat.Warnings, w) {
			a.println("⚠ " + w)
		}
	}
	_ = os.Stdout.Sync()
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
