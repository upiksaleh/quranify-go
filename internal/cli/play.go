package cli

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/mp3quran"
	"github.com/upiksaleh/quranify-go/internal/names"
	"github.com/upiksaleh/quranify-go/internal/player"
	"github.com/upiksaleh/quranify-go/internal/quranify"
	"github.com/upiksaleh/quranify-go/internal/track"
)

// ambientOpts are the background sound flags shared by both play commands.
type ambientOpts struct {
	preset string
	file   string
	volume int
}

func (o *ambientOpts) register(cmd *cobra.Command, def int) {
	f := cmd.Flags()
	f.StringVar(&o.preset, "ambient", "", i18n.T("flag.ambient"))
	f.StringVar(&o.file, "ambient-file", "", i18n.T("flag.ambientFile"))
	f.IntVar(&o.volume, "ambient-volume", def, i18n.T("flag.ambientVolume"))
	cmd.MarkFlagsMutuallyExclusive("ambient", "ambient-file")
}

func (o *ambientOpts) source() (player.AmbientSource, error) {
	if o.volume < 0 || o.volume > 100 {
		return player.AmbientSource{}, usageErr("err.range", "--ambient-volume", 0, 100)
	}
	switch {
	case o.preset != "":
		p, ok := player.ParsePreset(o.preset)
		if !ok {
			return player.AmbientSource{}, usageErr("err.badChoice", "--ambient", o.preset, "rain, river, campfire")
		}
		return player.AmbientSource{Preset: p}, nil
	case o.file != "":
		s, err := player.LocalAmbient(config.ExpandTilde(o.file))
		if err != nil {
			return s, withCode(ExitUsage, err)
		}
		return s, nil
	}
	return player.AmbientSource{}, nil
}

type playOpts struct {
	reciters   []string
	surah      string
	moshafs    []int64
	local      string
	repeat     bool
	ao         string
	backend    string
	ambient    ambientOpts
	maxSeconds float64
	noInput    bool
}

func (a *app) playCmd() *cobra.Command {
	var o playOpts
	cmd := &cobra.Command{
		Use:     "play",
		Short:   i18n.T("cmd.play.short"),
		Long:    i18n.T("cmd.play.long"),
		Example: "  quranify play --reciter alafasy --surah 1\n  quranify play --reciter sudais --surah 1,2-5 --local ./quran-data --repeat\n  quranify play --reciter husary --surah 67 --ambient rain",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return a.runPlay(cmd, o) },
	}
	f := cmd.Flags()
	f.StringArrayVar(&o.reciters, "reciter", nil, i18n.T("flag.reciter"))
	f.StringVar(&o.surah, "surah", "", i18n.T("flag.surahs"))
	f.Int64SliceVar(&o.moshafs, "moshaf", nil, i18n.T("flag.moshaf"))
	f.StringVar(&o.local, "local", "", i18n.T("flag.local"))
	f.BoolVar(&o.repeat, "repeat", false, i18n.T("flag.repeat"))
	f.StringVar(&o.ao, "ao", "", i18n.T("flag.ao"))
	f.StringVar(&o.backend, "backend", "", i18n.T("flag.backend"))
	o.ambient.register(cmd, a.settings.AmbientVolume)
	f.Float64Var(&o.maxSeconds, "max-seconds", 0, "")
	f.BoolVar(&o.noInput, "no-input", false, "")
	_ = f.MarkHidden("max-seconds")
	_ = f.MarkHidden("no-input")
	_ = cmd.MarkFlagRequired("surah")
	return cmd
}

func (a *app) runPlay(cmd *cobra.Command, o playOpts) error {
	if len(o.reciters) == 0 {
		return usageErr("play.needReciter")
	}
	wanted, err := names.ParseSurahSpec(o.surah)
	if err != nil {
		return usageErr("err.badSurah", err)
	}
	if o.backend != "" && !validBackend(o.backend) {
		return usageErr("err.badChoice", "--backend", o.backend, strings.Join(player.PreferredOrder, ", "))
	}
	amb, err := o.ambient.source()
	if err != nil {
		return err
	}
	local := o.local
	if local == "" {
		local = a.settings.OutDir
	}
	local = config.ExpandTilde(local)
	a.warnf("%s", i18n.T("play.loadingCatalog"))
	cat, err := a.loadMP3(cmd.Context(), "eng", false)
	if err != nil {
		return err
	}
	recs, errs := cat.MatchReciters(o.reciters)
	for _, e := range errs {
		a.warnf("%s", e)
	}
	if len(recs) == 0 {
		return silent(ExitError)
	}
	rec := recs[0]
	if len(recs) > 1 {
		a.warnf("%s", i18n.T("play.firstReciter", rec.ID, rec.DisplayName()))
	}
	picked, note := mp3quran.SelectMoshafs(rec, o.moshafs, false)
	var m *mp3quran.Moshaf
	switch {
	case len(picked) > 0:
		m = picked[0]
	case note != "" && len(o.moshafs) > 0:
		return withCode(ExitError, fmt.Errorf("%s", note))
	default:
		m = rec.Preferred()
	}
	if m == nil {
		return failErr("play.noMoshaf")
	}
	var surahs, missing []int
	for _, s := range wanted {
		if m.Has(s) {
			surahs = append(surahs, s)
		} else {
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		a.warnf("%s", i18n.T("play.missing", m.ID, intList(missing)))
	}
	if len(surahs) == 0 {
		return failErr("play.nothing")
	}
	tracks := make([]track.Track, 0, len(surahs))
	for _, s := range surahs {
		t, err := player.ResolveTrack(rec, m, s, local)
		if err != nil {
			return withCode(ExitError, err)
		}
		tracks = append(tracks, t)
	}
	engine := player.NewEngine(o.backend, o.ao, a.settings.Volume)
	if !engine.Available() {
		a.warnf("%s", player.InstallHints())
		return silent(ExitError)
	}
	a.println(i18n.T("play.backend", engine.BackendKind()))
	if o.ao != "" {
		a.println(i18n.T("play.ao", o.ao))
	}
	a.println(i18n.T("play.sources"))
	mode := player.PlayOnce
	switch {
	case o.repeat:
		mode = player.RepeatOne
	case len(tracks) > 1:
		mode = player.Continuous
	}
	ctrl := &player.Controller{Engine: engine}
	ctrl.Load(tracks, 0, mode)
	return a.interactive(cmd, ctrl, amb, o.ambient.volume, o.maxSeconds, o.noInput)
}

func validBackend(b string) bool {
	for _, k := range player.PreferredOrder {
		if k == b {
			return true
		}
	}
	return false
}

type playQuranifyOpts struct {
	reciter    string
	surah      string
	moshaf     int64
	collection string
	story      string
	storyLang  string
	repeat     bool
	ao         string
	ambient    ambientOpts
	maxSeconds float64
	noInput    bool
}

func (a *app) playQuranifyCmd() *cobra.Command {
	var o playQuranifyOpts
	cmd := &cobra.Command{
		Use:     "play-quranify",
		Short:   i18n.T("cmd.playQuranify.short"),
		Long:    i18n.T("cmd.playQuranify.long"),
		Example: "  quranify play-quranify --reciter yasser --surah 108\n  quranify play-quranify --collection sleep-mode\n  quranify play-quranify --story yunus",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return a.runPlayQuranify(cmd, o) },
	}
	f := cmd.Flags()
	f.StringVar(&o.reciter, "reciter", "", i18n.T("flag.reciter"))
	f.StringVar(&o.surah, "surah", "", i18n.T("flag.surahWithReciter"))
	f.Int64Var(&o.moshaf, "moshaf", 0, i18n.T("flag.moshaf"))
	f.StringVar(&o.collection, "collection", "", i18n.T("flag.collection"))
	f.StringVar(&o.story, "story", "", i18n.T("flag.story"))
	f.StringVar(&o.storyLang, "lang", "en", i18n.T("flag.storyLang"))
	f.BoolVar(&o.repeat, "repeat", false, i18n.T("flag.repeat"))
	f.StringVar(&o.ao, "ao", "", i18n.T("flag.ao"))
	o.ambient.register(cmd, a.settings.AmbientVolume)
	f.Float64Var(&o.maxSeconds, "max-seconds", 0, "")
	f.BoolVar(&o.noInput, "no-input", false, "")
	_ = f.MarkHidden("max-seconds")
	_ = f.MarkHidden("no-input")
	return cmd
}

func (a *app) runPlayQuranify(cmd *cobra.Command, o playQuranifyOpts) error {
	n := 0
	for _, set := range []bool{o.reciter != "", o.collection != "", o.story != ""} {
		if set {
			n++
		}
	}
	if n != 1 {
		return usageErr("playQuranify.chooseOne")
	}
	amb, err := o.ambient.source()
	if err != nil {
		return err
	}
	var wanted []int
	if o.reciter != "" {
		if o.surah == "" {
			return usageErr("playQuranify.needSurah")
		}
		if wanted, err = names.ParseSurahSpec(o.surah); err != nil {
			return usageErr("err.badSurah", err)
		}
	}
	ctx := cmd.Context()
	cat, err := a.loadQuranify(ctx, false)
	if err != nil {
		return err
	}
	var res quranify.Resolution
	switch {
	case o.reciter != "":
		res = cat.ResolveReciter(ctx, o.reciter, wanted, o.moshaf)
	case o.collection != "":
		res = cat.ResolveCollection(ctx, o.collection)
	default:
		res = cat.ResolveStory(ctx, o.story, o.storyLang)
	}
	if res.Status == quranify.Gated {
		msg := res.Message
		if msg == "" {
			msg = i18n.T("quranify.gated")
		}
		return withCode(ExitGated, fmt.Errorf("%s", msg))
	}
	if !res.OK() {
		msg := res.Message
		if msg == "" {
			msg = i18n.T("playQuranify.nothing")
		}
		return withCode(ExitError, fmt.Errorf("%s", msg))
	}
	if res.Message != "" {
		a.warnf("%s", res.Message)
	}
	if _, ok := player.Detect("mpv"); !ok {
		a.warnf("%s", i18n.T("player.needsMPV"))
		a.warnf("%s", player.InstallHints())
		return silent(ExitError)
	}
	a.println(i18n.T("playQuranify.mode"))
	a.println(i18n.T("playQuranify.notice"))
	engine := player.NewEngine("mpv", o.ao, a.settings.Volume)
	mode := player.Continuous
	if o.repeat {
		mode = player.RepeatOne
	}
	ctrl := &player.Controller{Engine: engine}
	ctrl.Load(res.Tracks, 0, mode)
	return a.interactive(cmd, ctrl, amb, o.ambient.volume, o.maxSeconds, o.noInput)
}

func (a *app) statusLine(ctrl *player.Controller, fit bool) string {
	st := ctrl.Engine.Status()
	label := ""
	if t, ok := ctrl.Playlist.Current(); ok {
		label = t.Label()
	}
	amb := ""
	if src, vol := ctrl.Engine.Ambient(); !src.IsZero() {
		amb = "  " + i18n.T("play.ambientStatus", src.Label(), vol)
	}
	speed := ""
	if st.Speed != 0 && st.Speed != 1 {
		speed = fmt.Sprintf("  %.2gx", st.Speed)
	}
	vol := fmt.Sprintf("vol %3d", st.Volume)
	if st.Muted {
		vol = i18n.T("play.muted")
	}
	line := fmt.Sprintf("%8s %s %s / %s  %s%s%s  [%d/%d] [%s]  %s",
		stateLabel(st), player.ProgressBar(st.Position, st.Duration, st.HasPos && st.HasDur, 20),
		player.FormatTime(st.Position, st.HasPos), player.FormatTime(st.Duration, st.HasDur),
		vol, speed, amb, ctrl.Playlist.Index+1, len(ctrl.Playlist.Tracks), i18n.T("play.mode", ctrl.Playlist.Mode.Label()), label)
	if !fit {
		return line
	}
	r := []rune(line)
	if w := termWidth(); len(r) > w-1 {
		r = r[:max(w-1, 10)]
	}
	return string(r)
}

func stateLabel(st player.Status) string {
	if st.Buffering && st.State == player.Playing {
		return i18n.T("state.buffering")
	}
	return st.State.Label()
}

// interactive plays the queue and handles keys until it ends or the user
// quits.
func (a *app) interactive(cmd *cobra.Command, ctrl *player.Controller, amb player.AmbientSource, ambVol int, maxSeconds float64, noInput bool) error {
	ctx := cmd.Context()
	defer ctrl.Engine.Close()
	ctrl.Engine.SetAmbientVolume(ambVol)
	if !amb.IsZero() {
		if err := ctrl.Engine.SetAmbient(amb); err != nil {
			a.warnf("%s", i18n.T("play.ambientError", err))
		}
	}
	if _, err := ctrl.PlayIndex(ctrl.Playlist.Index); err != nil {
		return failWrap("play.startFailed", err)
	}
	a.println(i18n.T("play.keys"))
	a.println(rule())
	keys := make(chan string, 16)
	raw := false
	fd := int(os.Stdin.Fd())
	if !noInput && term.IsTerminal(fd) {
		if old, err := term.MakeRaw(fd); err == nil {
			raw = true
			defer func() { _ = term.Restore(fd, old) }()
			go readKeys(keys)
		}
	}
	nl := "\n"
	if raw {
		nl = "\r\n"
	}
	draw := func() {
		if raw {
			fmt.Fprint(a.stdout, "\r\x1b[2K"+a.statusLine(ctrl, true))
		} else {
			fmt.Fprintln(a.stdout, a.statusLine(ctrl, false))
		}
	}
	report := func(format string, args ...any) {
		if raw {
			fmt.Fprint(a.stdout, "\r\x1b[2K")
		}
		fmt.Fprintf(a.stderr, format+nl, args...)
	}
	started := time.Now()
	every := time.Second
	if raw {
		every = 250 * time.Millisecond
	}
	tick := time.NewTicker(80 * time.Millisecond)
	defer tick.Stop()
	lastDraw := time.Time{}
	code := ExitOK
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case k := <-keys:
			var err error
			switch k {
			case "q", "esc", "ctrl+c":
				break loop
			case " ":
				ctrl.Engine.TogglePause()
			case "n":
				_, _, err = ctrl.Next()
			case "b", "p":
				_, err = ctrl.Prev()
			case "left":
				ctrl.Engine.Seek(-10)
			case "right":
				ctrl.Engine.Seek(10)
			case "+", "=", "up":
				ctrl.Engine.AdjustVolume(5)
			case "-", "down":
				ctrl.Engine.AdjustVolume(-5)
			case "m":
				ctrl.Engine.ToggleMute()
			case "s":
				ctrl.Engine.Stop()
			case "r":
				if ctrl.Playlist.Mode == player.RepeatOne {
					ctrl.Playlist.Mode = player.Continuous
				} else {
					ctrl.Playlist.Mode = player.RepeatOne
				}
			case "c":
				if ctrl.Playlist.Mode == player.PlayOnce {
					ctrl.Playlist.Mode = player.Continuous
				} else {
					ctrl.Playlist.Mode = player.PlayOnce
				}
			case "x":
				if ctrl.Engine.SupportsSpeed() {
					ctrl.Engine.SetSpeed(nextSpeed(ctrl.Engine.Speed()))
				}
			case "a":
				src, _ := ctrl.Engine.Ambient()
				if err := ctrl.Engine.SetAmbient(nextAmbient(src)); err != nil {
					report("%s", i18n.T("play.ambientError", err))
				}
			case "[":
				_, v := ctrl.Engine.Ambient()
				ctrl.Engine.SetAmbientVolume(v - 5)
			case "]":
				_, v := ctrl.Engine.Ambient()
				ctrl.Engine.SetAmbientVolume(v + 5)
			}
			if err != nil {
				report("%s", i18n.T("play.error", err))
			}
			lastDraw = time.Time{}
		case <-tick.C:
		}
		if maxSeconds > 0 && time.Since(started).Seconds() >= maxSeconds {
			draw()
			ctrl.Engine.Stop()
			fmt.Fprint(a.stdout, nl)
			fmt.Fprint(a.stdout, i18n.T("play.maxSeconds")+nl)
			break
		}
		if time.Since(lastDraw) >= every {
			draw()
			lastDraw = time.Now()
		}
		if err := ctrl.Engine.TakeAmbientError(); err != nil {
			report("%s", i18n.T("play.ambientError", err))
		}
		st := ctrl.Engine.Status()
		if st.State == player.Errored {
			report("%s", i18n.T("play.error", st.Err))
			code = ExitError
			break
		}
		if ctrl.Engine.EOF() {
			_, ok, err := ctrl.OnEOF()
			if err != nil {
				report("%s", i18n.T("play.error", err))
				code = ExitError
				break
			}
			if !ok {
				if raw {
					fmt.Fprint(a.stdout, "\r\x1b[2K")
				} else {
					fmt.Fprint(a.stdout, nl)
				}
				fmt.Fprint(a.stdout, i18n.T("play.finished")+nl)
				break
			}
		}
	}
	if raw {
		fmt.Fprint(a.stdout, "\r\n")
	}
	if code != ExitOK {
		return silent(code)
	}
	return nil
}

var speeds = []float64{1.0, 1.25, 1.5, 0.75}

func nextSpeed(cur float64) float64 {
	for i, s := range speeds {
		if s == cur {
			return speeds[(i+1)%len(speeds)]
		}
	}
	return 1.0
}

func nextAmbient(cur player.AmbientSource) player.AmbientSource {
	if cur.File != "" || cur.IsZero() {
		return player.AmbientSource{Preset: player.Presets[0]}
	}
	for i, p := range player.Presets {
		if p == cur.Preset {
			if i+1 < len(player.Presets) {
				return player.AmbientSource{Preset: player.Presets[i+1]}
			}
			return player.AmbientSource{}
		}
	}
	return player.AmbientSource{}
}

// readKeys decodes raw terminal input into key names.
func readKeys(out chan<- string) {
	buf := make([]byte, 64)
	for {
		n, err := os.Stdin.Read(buf)
		if err != nil {
			return
		}
		b := buf[:n]
		for len(b) > 0 {
			switch {
			case len(b) >= 3 && b[0] == 0x1b && (b[1] == '[' || b[1] == 'O'):
				switch b[2] {
				case 'A':
					out <- "up"
				case 'B':
					out <- "down"
				case 'C':
					out <- "right"
				case 'D':
					out <- "left"
				}
				b = b[3:]
			case b[0] == 0x1b:
				out <- "esc"
				b = b[1:]
			case b[0] == 0x03:
				out <- "ctrl+c"
				b = b[1:]
			default:
				out <- strings.ToLower(string(b[0]))
				b = b[1:]
			}
		}
	}
}
