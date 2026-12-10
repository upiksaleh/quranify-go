// Package media connects playback to the operating system's media controls
// and maps terminal media keys to player commands.
//
//   - OS: macOS MPNowPlayingInfoCenter / MPRemoteCommandCenter (Now Playing in
//     Control Center, media keys, AirPods), Linux MPRIS over D-Bus and Windows
//     System Media Transport Controls.
//   - Terminal: media keys reported through the kitty keyboard protocol
//     (Ghostty, kitty, WezTerm, foot) map to the same commands.
//
// Every path fails softly: when the platform service is missing (no D-Bus
// session, no window handle, ...) the status is Unavailable and the interface
// keeps working. Only metadata (title, reciter, position) is published: no
// media URL, artwork or file is ever handed to the OS.
package media

import (
	"math"
	"strings"
	"time"
)

// SeekStep is the seek distance in seconds for keys and buttons without an
// amount of their own.
const SeekStep = 10.0

// VolStep is the volume step in percent for the terminal volume keys.
const VolStep = 5

// Kind identifies a player command.
type Kind int

// Player commands.
const (
	Play Kind = iota
	Pause
	Toggle
	Next
	Prev
	Stop
	// SeekBy jumps by Secs (negative goes back).
	SeekBy
	// SetPosition jumps to Secs.
	SetPosition
	// SetVolume sets the volume to Vol (0–100).
	SetVolume
	// VolumeBy changes the volume by Vol percent.
	VolumeBy
	ToggleMute
)

// Cmd is a player command from the OS media controls or a terminal media key.
type Cmd struct {
	Kind Kind
	Secs float64
	Vol  int
}

// osSeek converts a seek request of secs in one direction; zero, negative and
// non-finite amounts are ignored.
func osSeek(forward bool, secs float64) (Cmd, bool) {
	if math.IsNaN(secs) || math.IsInf(secs, 0) || secs <= 0 {
		return Cmd{}, false
	}
	if !forward {
		secs = -secs
	}
	return Cmd{Kind: SeekBy, Secs: secs}, true
}

// osVolume converts a 0.0–1.0 volume request; out-of-range values are
// clamped and NaN is ignored.
func osVolume(v float64) (Cmd, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return Cmd{}, false
	}
	return Cmd{Kind: SetVolume, Vol: int(math.Round(math.Max(0, math.Min(1, v)) * 100))}, true
}

// FromKey maps a terminal media key to a command. Names: play, pause,
// playpause, stop, next, prev, fastforward, rewind, raisevolume, lowervolume,
// mute; reverse and record have no command.
func FromKey(name string) (Cmd, bool) {
	switch name {
	case "play":
		return Cmd{Kind: Play}, true
	case "pause":
		return Cmd{Kind: Pause}, true
	case "playpause":
		return Cmd{Kind: Toggle}, true
	case "stop":
		return Cmd{Kind: Stop}, true
	case "next":
		return Cmd{Kind: Next}, true
	case "prev":
		return Cmd{Kind: Prev}, true
	case "fastforward":
		return Cmd{Kind: SeekBy, Secs: SeekStep}, true
	case "rewind":
		return Cmd{Kind: SeekBy, Secs: -SeekStep}, true
	case "raisevolume":
		return Cmd{Kind: VolumeBy, Vol: VolStep}, true
	case "lowervolume":
		return Cmd{Kind: VolumeBy, Vol: -VolStep}, true
	case "mute":
		return Cmd{Kind: ToggleMute}, true
	}
	return Cmd{}, false
}

// PlayKind is the playback state shown by the OS.
type PlayKind int

// Playback states.
const (
	Playing PlayKind = iota
	Paused
	Stopped
)

// NowPlaying is what is published to the OS. It never carries a media URL.
type NowPlaying struct {
	Title, Artist, Album string
	Duration             float64
	HasDuration          bool
	Position             float64
	HasPosition          bool
	State                PlayKind
	// Volume is 0–100 (published on MPRIS only).
	Volume    int
	HasVolume bool
}

// Idle is the card shown without a track: "Quranify", stopped.
func Idle() NowPlaying { return NowPlaying{Title: "Quranify", State: Stopped} }

// duration returns the duration to publish, if any.
func (n NowPlaying) duration() (float64, bool) {
	if n.HasDuration && !math.IsNaN(n.Duration) && !math.IsInf(n.Duration, 0) && n.Duration > 0 {
		return n.Duration, true
	}
	return 0, false
}

// progress returns the position to publish while playing or paused.
func (n NowPlaying) progress() (float64, bool) {
	if n.State == Stopped || !n.HasPosition || math.IsNaN(n.Position) || math.IsInf(n.Position, 0) {
		return 0, false
	}
	return math.Max(n.Position, 0), true
}

type published struct {
	np NowPlaying
	at time.Time
}

// Plan says which parts must be sent to the OS again.
type Plan struct {
	Metadata, Playback, Volume bool
}

const (
	// drift is the position jump (seconds) that triggers a new publish.
	drift = 2.0
	// refresh republishes the position periodically while playing.
	refresh = 10 * time.Second
)

// plan decides what to send compared with the last publish.
func plan(prev *published, cur NowPlaying, now time.Time) Plan {
	if prev == nil {
		return Plan{Metadata: true, Playback: true, Volume: cur.HasVolume}
	}
	old := prev.np
	durChanged := old.HasDuration != cur.HasDuration || (old.HasDuration && math.Abs(old.Duration-cur.Duration) > 0.5)
	metadata := old.Title != cur.Title || old.Artist != cur.Artist || old.Album != cur.Album || durChanged
	elapsed := max(now.Sub(prev.at), 0)
	moved := old.HasPosition != cur.HasPosition
	if old.HasPosition && cur.HasPosition {
		expect := old.Position
		if old.State == Playing {
			expect += elapsed.Seconds()
		}
		moved = math.Abs(cur.Position-expect) > drift
	}
	playback := metadata || old.State != cur.State || moved || (cur.State == Playing && elapsed >= refresh)
	volume := cur.HasVolume && (!old.HasVolume || old.Volume != cur.Volume)
	return Plan{Metadata: metadata, Playback: playback, Volume: volume}
}

// StatusKind says whether the OS media controls run.
type StatusKind int

// Status kinds.
const (
	// Off: turned off by the user (setting, --no-media-controls, environment).
	Off StatusKind = iota
	// Active with Backend.
	Active
	// Unavailable: requested but not available (Reason).
	Unavailable
)

// Status of the OS media controls, shown in Settings and the help.
type Status struct {
	Kind    StatusKind
	Backend string
	Reason  string
}

// Label is the status text, in Indonesian when id is set.
func (s Status) Label(id bool) string {
	switch s.Kind {
	case Active:
		if id {
			return "aktif · " + s.Backend
		}
		return "active · " + s.Backend
	case Unavailable:
		if id {
			return "tidak tersedia (" + s.Reason + ")"
		}
		return "unavailable (" + s.Reason + ")"
	}
	if id {
		return "mati"
	}
	return "off"
}

// backend is one platform's media controls. Its methods run on the thread
// that started it (the main thread on macOS and Windows).
type backend interface {
	setMetadata(NowPlaying) error
	setPlayback(NowPlaying) error
	setVolume(int) error
	pump()
	close()
}

// reason localises a short failure reason.
type reason struct{ id, en string }

func (r reason) Error() string { return r.en }

func (r reason) text(id bool) string {
	if id {
		return r.id
	}
	return r.en
}

func errText(err error, id bool) string {
	if r, ok := err.(reason); ok {
		return r.text(id)
	}
	return strings.SplitN(err.Error(), "\n", 2)[0]
}

// Bridge connects the player to the OS media controls. Every method is safe
// to call on a bridge that is off.
type Bridge struct {
	be     backend
	cmds   chan Cmd
	last   *published
	status Status
	err    error
	id     bool
}

// NewOff returns a bridge that does nothing.
func NewOff() *Bridge { return &Bridge{} }

// Start registers with the OS. It never panics; a failure gives an
// Unavailable status. On macOS and Windows it must run on the main thread,
// and so must every later call. id selects Indonesian status text.
func Start(id bool) *Bridge {
	b := &Bridge{cmds: make(chan Cmd, 64), id: id}
	be, err := startBackend(b.emit)
	if err != nil {
		b.cmds = nil
		b.err = err
		b.status = Status{Kind: Unavailable, Reason: errText(err, id)}
		return b
	}
	b.be = be
	b.status = Status{Kind: Active, Backend: BackendName}
	return b
}

// emit queues a command; it never blocks (commands beyond the queue are
// dropped) because it can run inside Pump.
func (b *Bridge) emit(c Cmd) {
	select {
	case b.cmds <- c:
	default:
	}
}

// Status reports whether the controls run.
func (b *Bridge) Status() Status {
	if b == nil {
		return Status{}
	}
	return b.status
}

// SetLanguage switches the language of the status text.
func (b *Bridge) SetLanguage(id bool) {
	if b == nil || b.id == id {
		return
	}
	b.id = id
	if b.status.Kind == Unavailable && b.err != nil {
		b.status.Reason = errText(b.err, id)
	}
}

// Drain returns the pending commands from the OS.
func (b *Bridge) Drain() []Cmd {
	if b == nil || b.cmds == nil {
		return nil
	}
	var out []Cmd
	for {
		select {
		case c := <-b.cmds:
			out = append(out, c)
		default:
			return out
		}
	}
}

// Pump runs the platform's event loop once without blocking (macOS: NSApp
// events and the main run loop; Windows: the hidden window's messages).
func (b *Bridge) Pump() {
	if b != nil && b.be != nil {
		b.be.pump()
	}
}

// Publish sends the metadata and playback state when they changed.
func (b *Bridge) Publish(np NowPlaying) {
	if b == nil || b.be == nil {
		return
	}
	now := time.Now()
	p := plan(b.last, np, now)
	if p == (Plan{}) {
		return
	}
	var err error
	if p.Metadata {
		err = b.be.setMetadata(np)
	}
	if err == nil && p.Playback {
		err = b.be.setPlayback(np)
	}
	if err == nil && p.Volume && np.HasVolume {
		err = b.be.setVolume(np.Volume)
	}
	if err != nil {
		// The service went away: switch off quietly.
		b.be.close()
		b.be, b.cmds, b.err = nil, nil, err
		b.status = Status{Kind: Unavailable, Reason: errText(err, b.id)}
		return
	}
	b.last = &published{np: np, at: now}
}

// Close marks playback stopped and unregisters from the OS.
func (b *Bridge) Close() {
	if b == nil || b.be == nil {
		return
	}
	_ = b.be.setPlayback(NowPlaying{State: Stopped})
	b.be.close()
	b.be, b.cmds = nil, nil
}
