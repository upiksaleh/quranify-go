package player

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/config"
	"github.com/upiksaleh/quranify-go/internal/i18n"
)

// DefaultAmbientVolume is the initial background volume in percent.
const DefaultAmbientVolume = 15

// DefaultAmbientBaseURL hosts the preset loops. Override it with
// QURANIFY_AMBIENT_URL.
const DefaultAmbientBaseURL = "https://raw.githubusercontent.com/upiksaleh/quranify-rs/main/data/ambient/"

// Preset is a built-in background sound.
type Preset string

// Presets.
const (
	Rain     Preset = "rain"
	River    Preset = "river"
	Campfire Preset = "campfire"
)

// Presets lists the presets in menu order.
var Presets = []Preset{Rain, River, Campfire}

// ParsePreset accepts English and Indonesian names.
func ParsePreset(s string) (Preset, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "rain", "hujan":
		return Rain, true
	case "river", "sungai", "stream":
		return River, true
	case "campfire", "fire", "api", "api-unggun", "apiunggun":
		return Campfire, true
	}
	return "", false
}

// Label is the localised name.
func (p Preset) Label() string { return i18n.T("ambient." + string(p)) }

// AmbientSource is a preset or a local file.
type AmbientSource struct {
	Preset Preset
	File   string
}

// IsZero reports whether no source is set.
func (s AmbientSource) IsZero() bool { return s.Preset == "" && s.File == "" }

// Label is the localised display name.
func (s AmbientSource) Label() string {
	if s.Preset != "" {
		return s.Preset.Label()
	}
	return filepath.Base(s.File)
}

// LocalAmbient validates a user file.
func LocalAmbient(path string) (AmbientSource, error) {
	abs, err := filepath.Abs(config.ExpandTilde(path))
	if err != nil {
		return AmbientSource{}, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return AmbientSource{}, fmt.Errorf("%s: %w", i18n.T("ambient.cannotOpen", abs), err)
	}
	if !st.Mode().IsRegular() {
		return AmbientSource{}, errors.New(i18n.T("ambient.notFile", abs))
	}
	return AmbientSource{File: abs}, nil
}

func ambientBaseURL() string {
	if v, ok := config.Env("AMBIENT_URL"); ok && strings.TrimSpace(v) != "" {
		v = strings.TrimSpace(v)
		if !strings.HasSuffix(v, "/") {
			v += "/"
		}
		return v
	}
	return DefaultAmbientBaseURL
}

// PresetFile downloads a preset once and returns its cached path. The
// recordings are not compiled into quranify.
func PresetFile(ctx context.Context, p Preset) (string, error) {
	name := "ambient/" + string(p) + ".opus"
	_, info, err := cache.Fetch(ctx, name, ambientBaseURL()+string(p)+".opus", cache.Options{
		TTL: cache.Forever, Timeout: 2 * time.Minute,
		Validate: func(b []byte) error {
			if len(b) < 4 || string(b[:4]) != "OggS" {
				return errors.New("not an Ogg Opus file")
			}
			return nil
		},
	})
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.T("ambient.fetchFailed", p.Label()), err)
	}
	return info.Path, nil
}

// ambient plays a looping background sound in its own mpv instance so its
// volume is independent of the recitation.
type ambient struct {
	source    AmbientSource
	volume    int
	err       error
	mpv       *MPV
	nextCheck time.Time
}

func (a *ambient) setSource(s AmbientSource) {
	if a.source != s {
		a.stop()
		a.source = s
	}
	a.err = nil
}

func (a *ambient) running() bool { return a.mpv != nil }

func (a *ambient) start(binary, ao string, paused, muted bool) {
	if a.source.IsZero() || a.mpv != nil {
		return
	}
	path := a.source.File
	if a.source.Preset != "" {
		p, err := PresetFile(context.Background(), a.source.Preset)
		if err != nil {
			a.fail(err)
			return
		}
		path = p
	}
	m, err := StartMPV(binary, ao, a.volume, "--no-config", "--loop-file=inf", "--access-references=no", "--autoload-files=no")
	if err != nil {
		a.fail(err)
		return
	}
	if err := m.Set("mute", muted); err != nil {
		m.Close()
		a.fail(err)
		return
	}
	if err := m.Load(path, nil, 0, paused); err != nil {
		m.Close()
		a.fail(err)
		return
	}
	a.mpv, a.nextCheck = m, time.Now().Add(750*time.Millisecond)
}

func (a *ambient) control(fn func(*MPV) error) {
	if a.mpv == nil {
		return
	}
	if err := fn(a.mpv); err != nil {
		a.fail(err)
	}
}

func (a *ambient) setVolume(v int) {
	a.volume = clamp100(v)
	a.control(func(m *MPV) error { return m.Set("volume", a.volume) })
}

func (a *ambient) setPause(p bool) { a.control(func(m *MPV) error { return m.Set("pause", p) }) }
func (a *ambient) setMute(v bool)  { a.control(func(m *MPV) error { return m.Set("mute", v) }) }

func (a *ambient) poll() {
	if a.mpv == nil || time.Now().Before(a.nextCheck) {
		return
	}
	a.nextCheck = time.Now().Add(time.Second)
	if _, ok := a.mpv.Get("audio-params"); !a.mpv.Alive() || !ok {
		a.fail(errors.New(i18n.T("ambient.cannotPlay")))
	}
}

func (a *ambient) fail(err error) {
	a.stop()
	a.source = AmbientSource{}
	a.err = err
}

func (a *ambient) stop() {
	if a.mpv != nil {
		a.mpv.Close()
		a.mpv = nil
	}
}
