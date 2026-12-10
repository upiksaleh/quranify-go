package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/theme"
	"github.com/upiksaleh/quranify-go/internal/tui"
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
	// Like the original, input may come from the controlling terminal when
	// stdin is redirected; only a missing terminal is an error.
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		in, out, err := tea.OpenTTY()
		if err != nil {
			return failErr("tui.unsupported", osErrorText(err))
		}
		in.Close()
		out.Close()
	}
	qcat, err := a.loadQuranify(context.Background(), false)
	if err != nil {
		return err
	}
	cat := theme.LoadCatalog(config.ThemesDir())
	var detected *theme.Kind
	wantsAuto := a.settings.ThemeAuto || strings.EqualFold(strings.TrimSpace(a.settings.Theme), "auto")
	if wantsAuto && a.theme == "" && strings.TrimSpace(themeEnv()) == "" {
		detected = theme.DetectTerminalKind()
	}
	res := theme.Resolve(a.theme, themeEnv(), a.settings, detected, cat)
	theme.SetCurrent(res.Theme)
	err = tui.Run(tui.Options{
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
	if err != nil {
		return failErr("tui.failed", err)
	}
	return nil
}

// osErrorText describes a system error the way the original prints one:
// "No such device or address (os error 6)".
func osErrorText(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		text := []rune(errno.Error())
		if len(text) > 0 {
			text[0] = unicode.ToUpper(text[0])
		}
		return fmt.Sprintf("%s (os error %d)", string(text), int(errno))
	}
	return err.Error()
}
