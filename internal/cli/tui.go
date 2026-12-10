package cli

import (
	"context"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/ohp1x/saleh-cli/internal/config"
	"github.com/ohp1x/saleh-cli/internal/i18n"
	"github.com/ohp1x/saleh-cli/internal/theme"
	"github.com/ohp1x/saleh-cli/internal/tui"
)

type tuiOpts struct {
	backend string
	ao      string
}

func (a *app) tuiCmd() *cobra.Command {
	o := &tuiOpts{}
	cmd := &cobra.Command{
		Use:   "tui",
		Short: i18n.T("cmd.tui.short"),
		Long:  i18n.T("cmd.tui.long"),
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return a.runTUI(o) },
	}
	a.tuiFlags(cmd, o)
	return cmd
}

func (a *app) tuiFlags(cmd *cobra.Command, o *tuiOpts) {
	cmd.Flags().StringVar(&o.backend, "backend", "", i18n.T("flag.backend"))
	cmd.Flags().StringVar(&o.ao, "ao", "", i18n.T("flag.ao"))
}

func (a *app) runTUI(o *tuiOpts) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return failErr("tui.needsTerminal")
	}
	qcat, err := a.loadQuranify(context.Background(), false)
	if err != nil {
		return err
	}
	cat := theme.LoadCatalog(config.ThemesDir())
	var detected *theme.Kind
	if a.settings.ThemeAuto || strings.EqualFold(strings.TrimSpace(a.settings.Theme), "auto") {
		detected = theme.DetectTerminalKind()
	}
	res := theme.Resolve(a.theme, themeEnv(), a.settings, detected, cat)
	theme.SetCurrent(res.Theme)
	return tui.Run(tui.Options{
		Settings:      a.settings,
		Overrides:     a.overrides,
		RTL:           a.rtl,
		Catalog:       qcat,
		Themes:        cat,
		ThemeSource:   res.Source,
		Backend:       o.backend,
		AO:            o.ao,
		Mouse:         config.Resolve(a.noMouse, "MOUSE", a.settings.Mouse),
		MediaControls: config.Resolve(a.noMediaControls, "MEDIA_CONTROLS", a.settings.MediaControls),
		Notices:       res.Warnings,
	})
}
