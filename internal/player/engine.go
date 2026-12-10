package player

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/upiksaleh/quranify-go/internal/cache"
	"github.com/upiksaleh/quranify-go/internal/i18n"
	"github.com/upiksaleh/quranify-go/internal/policy"
)

// State is the playback state.
type State int

// Playback states.
const (
	Idle State = iota
	Playing
	Paused
	Stopped
	Errored
)

// Label is the localised state name.
func (s State) Label() string {
	switch s {
	case Playing:
		return i18n.T("state.playing")
	case Paused:
		return i18n.T("state.paused")
	case Stopped:
		return i18n.T("state.stopped")
	case Errored:
		return i18n.T("state.error")
	}
	return i18n.T("state.idle")
}

// Status is a snapshot of the engine.
type Status struct {
	State     State
	Position  float64
	HasPos    bool
	Duration  float64
	HasDur    bool
	Volume    int
	Muted     bool
	Speed     float64
	Buffering bool
	Backend   string
	Err       string
}

// QuranifyHeaders are sent when streaming Quranify media, like its web player.
var QuranifyHeaders = []string{"Referer: https://quranify.pro/en", "Origin: https://quranify.pro"}

// Engine owns the player process. It is safe for concurrent use.
type Engine struct {
	mu      sync.Mutex
	ao      string
	volume  int
	muted   bool
	speed   float64
	backend Backend
	hasBack bool
	mpv     *MPV
	fb      *Fallback
	amb     ambient
	source  string
	err     string
	stopped bool
}

// NewEngine detects a backend (preferred may be "" or "auto").
func NewEngine(preferred, ao string, volume int) *Engine {
	b, ok := Detect(preferred)
	return &Engine{ao: ao, volume: clamp100(volume), speed: 1, backend: b, hasBack: ok, stopped: true, amb: ambient{volume: DefaultAmbientVolume}}
}

// Available reports whether a backend exists.
func (e *Engine) Available() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.hasBack }

// BackendKind is the active backend ("" when none).
func (e *Engine) BackendKind() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.backend.Kind
}

// SupportsSpeed reports whether speed and ambient sounds work (mpv only).
func (e *Engine) SupportsSpeed() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.backend.Kind == "mpv"
}

func (e *Engine) effectiveVolume() int {
	if e.muted {
		return 0
	}
	return e.volume
}

func (e *Engine) ensure(needMPV bool) error {
	if needMPV && e.backend.Kind != "mpv" {
		b, ok := Detect("mpv")
		if !ok {
			return errors.New(i18n.T("player.needsMPV") + "\n" + InstallHints())
		}
		e.closeSession()
		e.backend, e.hasBack = b, true
	}
	if !e.hasBack {
		return errors.New(InstallHints())
	}
	if e.backend.Kind == "mpv" {
		if e.mpv != nil && e.mpv.Alive() {
			return nil
		}
		m, err := StartMPV(e.backend.Path, e.ao, e.volume)
		if err != nil {
			return err
		}
		e.mpv = m
		return nil
	}
	if e.fb == nil {
		e.fb = &Fallback{Kind: e.backend.Kind, Binary: e.backend.Path, Volume: e.effectiveVolume()}
	}
	return nil
}

func (e *Engine) closeSession() {
	if e.mpv != nil {
		e.mpv.Close()
		e.mpv = nil
	}
	if e.fb != nil {
		e.fb.Kill()
		e.fb = nil
	}
}

type offlineStreamError struct{}

func (offlineStreamError) Error() string { return i18n.T("player.offlineStream") }

// ErrOfflineStream is returned by Play for remote media in offline mode.
var ErrOfflineStream error = offlineStreamError{}

// IsRemote reports whether media is a network URL rather than a local file.
func IsRemote(media string) bool {
	l := strings.ToLower(media)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// Play loads media from start seconds. Quranify media is refused unless
// allowQuranify is set, and then always streams through mpv. In offline mode
// only local files play.
func (e *Engine) Play(media string, start float64, allowQuranify bool) error {
	if err := policy.CheckPlayable(media, allowQuranify); err != nil {
		return err
	}
	if cache.Offline() && IsRemote(media) {
		return ErrOfflineStream
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	isQF := policy.IsQuranifyMedia(media)
	var headers []string
	if isQF {
		headers = QuranifyHeaders
	}
	err := e.ensure(isQF)
	if err == nil {
		if e.mpv != nil {
			err = e.mpv.Load(media, headers, start, false)
			if err == nil {
				_ = e.mpv.Set("volume", e.volume)
				_ = e.mpv.Set("mute", e.muted)
				_ = e.mpv.Set("speed", e.speed)
			}
		} else {
			err = e.fb.Load(media, start)
		}
	}
	if err != nil {
		e.amb.stop()
		e.err = err.Error()
		return err
	}
	e.source, e.err, e.stopped = media, "", false
	if e.amb.running() {
		e.amb.setPause(false)
	} else {
		e.startAmbient(false)
	}
	return nil
}

func (e *Engine) startAmbient(paused bool) {
	if e.backend.Kind == "mpv" {
		e.amb.start(e.backend.Path, e.ao, paused, e.muted)
	}
}

// TogglePause pauses or resumes, keeping the ambient sound in step.
func (e *Engine) TogglePause() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped {
		return
	}
	var err error
	switch {
	case e.mpv != nil:
		p := !e.mpv.Paused()
		if err = e.mpv.Set("pause", p); err == nil {
			e.amb.setPause(p)
		}
	case e.fb != nil:
		err = e.fb.TogglePause()
	}
	if err != nil {
		e.err = err.Error()
	}
}

// SetPause pauses or resumes.
func (e *Engine) SetPause(p bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped {
		return
	}
	switch {
	case e.mpv != nil:
		if e.mpv.Set("pause", p) == nil {
			e.amb.setPause(p)
		}
	case e.fb != nil && e.fb.Paused() != p:
		_ = e.fb.TogglePause()
	}
}

// Seek moves relative to the current position.
func (e *Engine) Seek(secs float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped {
		return
	}
	switch {
	case e.mpv != nil:
		_ = e.mpv.Seek(secs, "relative")
	case e.fb != nil:
		_ = e.fb.SeekRelative(secs)
	}
}

// SeekTo moves to an absolute position.
func (e *Engine) SeekTo(secs float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped {
		return
	}
	switch {
	case e.mpv != nil:
		_ = e.mpv.Seek(max(secs, 0), "absolute")
	case e.fb != nil:
		pos, _ := e.fb.Position()
		_ = e.fb.SeekRelative(secs - pos)
	}
}

// Volume returns the recitation volume.
func (e *Engine) Volume() int { e.mu.Lock(); defer e.mu.Unlock(); return e.volume }

// SetVolume sets the recitation volume (0-100).
func (e *Engine) SetVolume(v int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.volume = clamp100(v)
	switch {
	case e.mpv != nil:
		_ = e.mpv.Set("volume", e.volume)
	case e.fb != nil:
		_ = e.fb.SetVolume(e.effectiveVolume())
	}
}

// AdjustVolume changes the volume by delta.
func (e *Engine) AdjustVolume(delta int) { e.SetVolume(e.Volume() + delta) }

// Muted reports the mute flag.
func (e *Engine) Muted() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.muted }

// SetMute mutes or unmutes recitation and ambient sound.
func (e *Engine) SetMute(m bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.muted = m
	switch {
	case e.mpv != nil:
		_ = e.mpv.Set("mute", m)
	case e.fb != nil:
		_ = e.fb.SetVolume(e.effectiveVolume())
	}
	e.amb.setMute(m)
}

// ToggleMute flips the mute flag.
func (e *Engine) ToggleMute() { e.SetMute(!e.Muted()) }

// Speed is the playback rate.
func (e *Engine) Speed() float64 { e.mu.Lock(); defer e.mu.Unlock(); return e.speed }

// SetSpeed sets the playback rate (mpv only, clamped to 0.5-2.0).
func (e *Engine) SetSpeed(s float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.backend.Kind != "mpv" {
		return
	}
	e.speed = min(max(s, 0.5), 2)
	if e.mpv != nil {
		_ = e.mpv.Set("speed", e.speed)
	}
}

// Ambient returns the current background source and its volume.
func (e *Engine) Ambient() (AmbientSource, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.amb.source, e.amb.volume
}

// SetAmbient selects a background sound (zero value turns it off).
func (e *Engine) SetAmbient(s AmbientSource) error {
	if s.Preset != "" {
		if _, err := PresetFile(context.Background(), s.Preset); err != nil {
			return err
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !s.IsZero() && e.backend.Kind != "mpv" {
		if b, ok := Detect("mpv"); ok && e.stopped {
			e.closeSession()
			e.backend, e.hasBack = b, true
		} else {
			return errors.New(i18n.T("ambient.needsMPV"))
		}
	}
	e.amb.setSource(s)
	if !e.stopped && e.err == "" && !s.IsZero() && !e.amb.running() && e.mpv != nil {
		e.startAmbient(e.mpv.Paused())
	}
	return e.amb.err
}

// SetAmbientVolume sets the background volume.
func (e *Engine) SetAmbientVolume(v int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.amb.setVolume(v)
}

// TakeAmbientError returns and clears the last background error.
func (e *Engine) TakeAmbientError() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	err := e.amb.err
	e.amb.err = nil
	return err
}

// ResetError clears the error and detects backends again.
func (e *Engine) ResetError() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.err = ""
	if !e.hasBack {
		e.backend, e.hasBack = Detect("")
	}
}

// Stop stops playback and the ambient sound.
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopped = true
	e.amb.stop()
	switch {
	case e.mpv != nil:
		_ = e.mpv.Stop()
	case e.fb != nil:
		e.fb.Kill()
	}
}

// EOF reports whether the current file finished.
func (e *Engine) EOF() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped {
		return false
	}
	switch {
	case e.mpv != nil:
		return e.mpv.EOF()
	case e.fb != nil:
		return e.fb.EOF()
	}
	return false
}

// Source is the media being played.
func (e *Engine) Source() string { e.mu.Lock(); defer e.mu.Unlock(); return e.source }

// CacheOnDisk reports mpv's cache-on-disk property (must be false).
func (e *Engine) CacheOnDisk() (bool, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mpv == nil {
		return false, false
	}
	v, ok := e.mpv.Get("cache-on-disk")
	b, isBool := v.(bool)
	return b, ok && isBool
}

// Status samples the engine state.
func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := Status{Volume: e.volume, Muted: e.muted, Speed: e.speed, Backend: e.backend.Kind}
	e.amb.poll()
	switch {
	case !e.hasBack:
		st.State, st.Err = Errored, InstallHints()
	case e.err != "":
		st.State, st.Err = Errored, e.err
	case e.stopped:
		st.State = Stopped
		if e.source == "" {
			st.State = Idle
		}
	case e.mpv != nil:
		st.Position, st.HasPos = e.mpv.Position()
		st.Duration, st.HasDur = e.mpv.Duration()
		st.Buffering = e.mpv.Buffering()
		st.State = Playing
		if e.mpv.Paused() {
			st.State = Paused
		}
	case e.fb != nil:
		st.Position, st.HasPos = e.fb.Position()
		st.State = Playing
		if e.fb.Paused() {
			st.State = Paused
		}
	}
	return st
}

// Close releases all player processes.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.amb.stop()
	e.closeSession()
}
