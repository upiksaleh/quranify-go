// Package cli wires the command line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/upiksaleh/quranify-go/internal/buildinfo"
	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/rtl"
	"github.com/upiksaleh/quranify-go/internal/theme"
)

// Exit codes.
const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
	ExitGated = 3
)

// exitError carries a specific exit code through cobra.
type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}
func (e *exitError) Unwrap() error { return e.err }

func withCode(code int, err error) error { return &exitError{code: code, err: err} }

// silent ends a command with a code after it has already reported the problem.
func silent(code int) error { return &exitError{code: code} }

func usageErr(key string, args ...any) error {
	return withCode(ExitUsage, errors.New(i18n.T(key, args...)))
}

// badChoice reports a value outside a flag's choices the way the original's
// argument parser does.
func badChoice(flag, value, choices string) error {
	name := strings.ToUpper(strings.ReplaceAll(strings.TrimPrefix(flag, "--"), "-", "_"))
	return withCode(ExitUsage, fmt.Errorf("error: invalid value '%s' for '%s <%s>'\n  [possible values: %s]\n\nFor more information, try '--help'.", value, flag, name, choices))
}

func failErr(key string, args ...any) error {
	return withCode(ExitError, errors.New(i18n.T(key, args...)))
}

func failWrap(key string, err error) error {
	return withCode(ExitError, fmt.Errorf("%s: %w", i18n.T(key), err))
}

// globals are the options shared by every command.
type globals struct {
	lang            string
	offline         bool
	noRTLShaping    bool
	arabicScript    string
	noHarakat       bool
	ayahMarker      string
	noMouse         bool
	noMediaControls bool
	theme           string
	overrides       rtl.Overrides

	settings config.Settings
	rtl      rtl.Options
	stdout   io.Writer
	stderr   io.Writer
}

// app is the state of one CLI invocation.
type app struct {
	globals
}

// Execute runs the CLI and returns the process exit code.
func Execute(args []string) int {
	a := &app{}
	a.stdout, a.stderr = os.Stdout, os.Stderr
	s, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, errLine(err.Error()))
	}
	a.settings = s
	i18n.Set(initialLang(args, s))
	root := a.newRootCmd()
	root.SetArgs(args)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = root.ExecuteContext(ctx)
	if err == nil {
		return ExitOK
	}
	var ee *exitError
	if errors.As(err, &ee) {
		if msg := ee.Error(); msg != "" {
			fmt.Fprintln(os.Stderr, errLine(msg))
		}
		return ee.code
	}
	fmt.Fprintln(os.Stderr, errLine(err.Error()))
	return ExitUsage
}

// initialLang picks the interface language before the command tree is
// built, so help text is translated too: --ui-lang, QURANIFY_LANG, then settings.
func initialLang(args []string, s config.Settings) i18n.Lang {
	for i, arg := range args {
		if arg == "--" {
			break
		}
		if v, ok := strings.CutPrefix(arg, "--ui-lang="); ok {
			if l, ok := i18n.Parse(v); ok {
				return l
			}
		}
		if arg == "--ui-lang" && i+1 < len(args) {
			if l, ok := i18n.Parse(args[i+1]); ok {
				return l
			}
		}
	}
	if v, ok := config.Env("LANG"); ok {
		if l, ok := i18n.Parse(v); ok {
			return l
		}
	}
	if l, ok := i18n.Parse(s.UILang); ok {
		return l
	}
	return i18n.EN
}

func (a *app) newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "quranify",
		Short:         i18n.T("cmd.root.short"),
		Long:          i18n.T("cmd.root.long"),
		Example:       i18n.T("cmd.root.examples"),
		Version:       buildinfo.Full(),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return a.setup(cmd)
		},
	}
	rootTUI := &tuiOpts{}
	root.RunE = func(*cobra.Command, []string) error { return a.runTUI(rootTUI) }
	a.tuiFlags(root, rootTUI)
	root.SetVersionTemplate("quranify {{.Version}}\n")
	f := root.PersistentFlags()
	f.StringVar(&a.lang, "ui-lang", "", i18n.T("flag.lang"))
	f.BoolVar(&a.offline, "offline", false, i18n.T("flag.offline"))
	f.BoolVar(&a.noRTLShaping, "no-rtl-shaping", false, i18n.T("flag.noRTL"))
	f.StringVar(&a.arabicScript, "arabic-script", "", i18n.T("flag.arabicScript"))
	f.BoolVar(&a.noHarakat, "no-harakat", false, i18n.T("flag.noHarakat"))
	f.StringVar(&a.ayahMarker, "ayah-marker", "", i18n.T("flag.ayahMarker"))
	f.BoolVar(&a.noMouse, "no-mouse", false, i18n.T("flag.noMouse"))
	f.BoolVar(&a.noMediaControls, "no-media-controls", false, i18n.T("flag.noMedia"))
	f.StringVar(&a.theme, "theme", "", i18n.T("flag.theme"))
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return withCode(ExitUsage, err) })
	root.AddCommand(
		a.listQariCmd(),
		a.listQuranifyCmd(),
		a.downloadCmd(),
		a.textCmd(),
		a.readCmd(),
		a.playCmd(),
		a.playQuranifyCmd(),
		a.themesCmd(),
		a.cacheCmd(),
		a.tuiCmd(),
	)
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	for _, c := range root.Commands() {
		switch c.Name() {
		case "help":
			c.Short = i18n.T("cmd.help.short")
		case "completion":
			c.Short = i18n.T("cmd.completion.short")
		}
	}
	if i18n.Current() != i18n.EN {
		root.SetUsageTemplate(localizeTemplate(root.UsageTemplate()))
	}
	var addHelp func(c *cobra.Command)
	addHelp = func(c *cobra.Command) {
		if c.Flags().Lookup("help") == nil {
			c.Flags().BoolP("help", "h", false, i18n.T("flag.helpFor", c.Name()))
		}
		for _, sub := range c.Commands() {
			addHelp(sub)
		}
	}
	addHelp(root)
	root.Flags().BoolP("version", "v", false, i18n.T("flag.version"))
	return root
}

// setup validates global flags and applies them.
func (a *app) setup(cmd *cobra.Command) error {
	if a.lang != "" {
		l, ok := i18n.Parse(a.lang)
		if !ok {
			return usageErr("err.badLang", a.lang)
		}
		i18n.Set(l)
	}
	if a.offline {
		_ = os.Setenv("QURANIFY_OFFLINE", "1")
	}
	var o rtl.Overrides
	if a.noRTLShaping {
		off := false
		o.Shaping = &off
	}
	if a.arabicScript != "" {
		s, ok := rtl.ParseScript(a.arabicScript)
		if !ok {
			return badChoice("--arabic-script", a.arabicScript, "simple, simple-clean, uthmani")
		}
		o.Script = &s
	}
	if a.noHarakat {
		off := false
		o.Harakat = &off
	}
	if a.ayahMarker != "" {
		m, ok := rtl.ParseMarker(a.ayahMarker)
		if !ok {
			return badChoice("--ayah-marker", a.ayahMarker, "paren, ornament")
		}
		o.Marker = &m
	}
	a.overrides = o
	a.rtl = rtl.Resolve(o, os.Getenv, a.settings)
	theme.InitFromEnv(os.Getenv)
	cmd.SetOut(a.stdout)
	cmd.SetErr(a.stderr)
	return nil
}

func (a *app) printf(format string, args ...any) { fmt.Fprintf(a.stdout, format, args...) }
func (a *app) println(args ...any)               { fmt.Fprintln(a.stdout, args...) }
func (a *app) warnf(format string, args ...any)  { fmt.Fprintf(a.stderr, format+"\n", args...) }

func rule() string { return strings.Repeat("-", 72) }

// localizeTemplate translates the section titles of cobra's usage template.
func localizeTemplate(t string) string {
	pairs := []string{
		"Usage:", "usage.usage", "Aliases:", "usage.aliases", "Examples:", "usage.examples",
		"Available Commands:", "usage.commands", "Additional Commands:", "usage.additional",
		"Global Flags:", "usage.globalFlags", "Flags:", "usage.flags", "Additional help topics:", "usage.topics",
		"[command]", "usage.commandWord", "[flags]", "usage.flagsWord",
		"for more information about a command.", "usage.moreInfo", "Use \"", "usage.use",
	}
	for i := 0; i < len(pairs); i += 2 {
		t = strings.ReplaceAll(t, pairs[i], i18n.T(pairs[i+1]))
	}
	return t
}

// errLine prints an error starting with a capital letter, the way the
// original tool reports failures.
func errLine(msg string) string {
	msg = strings.TrimSpace(msg)
	if strings.HasPrefix(msg, "error: ") {
		return msg // argument errors keep the parser's own form
	}
	r, size := utf8.DecodeRuneInString(msg)
	if size == 0 {
		return msg
	}
	return string(unicode.ToUpper(r)) + msg[size:]
}
