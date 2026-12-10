package media

import (
	"strings"
	"testing"
	"time"
)

func TestOSEventsMapToCommands(t *testing.T) {
	if c, ok := osSeek(false, SeekStep); !ok || c != (Cmd{Kind: SeekBy, Secs: -SeekStep}) {
		t.Fatalf("seek back = %+v %v", c, ok)
	}
	if c, ok := osSeek(true, 15); !ok || c != (Cmd{Kind: SeekBy, Secs: 15}) {
		t.Fatalf("seek 15 = %+v %v", c, ok)
	}
	if _, ok := osSeek(true, 0); ok {
		t.Fatal("zero seek should be ignored")
	}
	for in, want := range map[float64]int{0.734: 73, 3.0: 100, -1: 0} {
		if c, ok := osVolume(in); !ok || c != (Cmd{Kind: SetVolume, Vol: want}) {
			t.Fatalf("volume %v = %+v %v", in, c, ok)
		}
	}
	nan := 0.0
	if _, ok := osVolume(nan / nan); ok {
		t.Fatal("NaN volume should be ignored")
	}
}

func TestTerminalMediaKeysMapToCommands(t *testing.T) {
	want := map[string]Cmd{
		"playpause":   {Kind: Toggle},
		"play":        {Kind: Play},
		"pause":       {Kind: Pause},
		"stop":        {Kind: Stop},
		"next":        {Kind: Next},
		"prev":        {Kind: Prev},
		"fastforward": {Kind: SeekBy, Secs: 10},
		"rewind":      {Kind: SeekBy, Secs: -10},
		"raisevolume": {Kind: VolumeBy, Vol: 5},
		"lowervolume": {Kind: VolumeBy, Vol: -5},
		"mute":        {Kind: ToggleMute},
	}
	for k, w := range want {
		if c, ok := FromKey(k); !ok || c != w {
			t.Errorf("%s = %+v %v, want %+v", k, c, ok, w)
		}
	}
	for _, k := range []string{"record", "reverse", ""} {
		if _, ok := FromKey(k); ok {
			t.Errorf("%s should have no command", k)
		}
	}
}

func np(state PlayKind, pos float64) NowPlaying {
	return NowPlaying{
		Title: "1 · Al-Fatihah · الفاتحة", Artist: "Yasser Al-Dosari", Album: "Hafs",
		Duration: 55, HasDuration: true, Position: pos, HasPosition: true,
		State: state, Volume: 70, HasVolume: true,
	}
}

func TestNowPlayingConversion(t *testing.T) {
	if d, ok := np(Playing, 21).duration(); !ok || d != 55 {
		t.Fatalf("duration = %v %v", d, ok)
	}
	if p, ok := np(Paused, -3).progress(); !ok || p != 0 {
		t.Fatalf("progress = %v %v", p, ok)
	}
	idle := Idle()
	if _, ok := idle.progress(); ok || idle.State != Stopped || idle.Title != "Quranify" || idle.Artist != "" {
		t.Fatalf("idle = %+v", idle)
	}
	if _, ok := idle.duration(); ok {
		t.Fatal("idle has no duration")
	}
}

func TestPlanOnlyRepublishesOnChange(t *testing.T) {
	t0 := time.Now()
	if p := plan(nil, np(Playing, 10), t0); !p.Metadata || !p.Playback || !p.Volume {
		t.Fatalf("first = %+v", p)
	}
	prev := &published{np: np(Playing, 10), at: t0}
	if p := plan(prev, np(Playing, 13), t0.Add(3*time.Second)); p != (Plan{}) {
		t.Fatalf("steady = %+v", p)
	}
	if p := plan(prev, np(Playing, 40), t0.Add(3*time.Second)); !p.Playback || p.Metadata {
		t.Fatalf("seek = %+v", p)
	}
	if p := plan(prev, np(Paused, 10.5), t0.Add(500*time.Millisecond)); !p.Playback || p.Metadata {
		t.Fatalf("pause = %+v", p)
	}
	other := np(Playing, 0)
	other.Title = "2 · Al-Baqarah · البقرة"
	if p := plan(prev, other, t0.Add(time.Second)); !p.Metadata || !p.Playback {
		t.Fatalf("track = %+v", p)
	}
	v := np(Playing, 11)
	v.Volume = 40
	if p := plan(prev, v, t0.Add(time.Second)); !p.Volume || p.Playback {
		t.Fatalf("volume = %+v", p)
	}
	if p := plan(prev, np(Playing, 20), t0.Add(refresh)); !p.Playback {
		t.Fatalf("refresh = %+v", p)
	}
}

func TestStatusLabels(t *testing.T) {
	if got := (Status{}).Label(true); got != "mati" {
		t.Fatal(got)
	}
	if got := (Status{}).Label(false); got != "off" {
		t.Fatal(got)
	}
	if got := (Status{Kind: Active, Backend: "MPRIS"}).Label(true); got != "aktif · MPRIS" {
		t.Fatal(got)
	}
	if got := (Status{Kind: Unavailable, Reason: "x"}).Label(false); got != "unavailable (x)" {
		t.Fatal(got)
	}
	if !strings.HasPrefix((Status{Kind: Unavailable, Reason: "D-Bus sesi tidak ada"}).Label(true), "tidak tersedia") {
		t.Fatal("unavailable label")
	}
	if NewOff().Status().Kind == Active {
		t.Fatal("off bridge is not active")
	}
	var nilBridge *Bridge
	nilBridge.Publish(Idle())
	nilBridge.Pump()
	nilBridge.Close()
	if nilBridge.Drain() != nil {
		t.Fatal("nil bridge drains nothing")
	}
}

// fakeBackend records what the bridge sends.
type fakeBackend struct {
	meta, play, vol int
	fail            error
	closed          bool
}

func (f *fakeBackend) setMetadata(NowPlaying) error { f.meta++; return f.fail }
func (f *fakeBackend) setPlayback(NowPlaying) error { f.play++; return f.fail }
func (f *fakeBackend) setVolume(int) error          { f.vol++; return f.fail }
func (f *fakeBackend) pump()                        {}
func (f *fakeBackend) close()                       { f.closed = true }

func TestBridgePublishAndFailure(t *testing.T) {
	f := &fakeBackend{}
	b := &Bridge{be: f, cmds: make(chan Cmd, 2), status: Status{Kind: Active, Backend: "x"}}
	b.Publish(np(Playing, 1))
	b.Publish(np(Playing, 1))
	if f.meta != 1 || f.play != 1 || f.vol != 1 {
		t.Fatalf("published %+v", f)
	}
	b.emit(Cmd{Kind: Next})
	b.emit(Cmd{Kind: Prev})
	b.emit(Cmd{Kind: Stop}) // queue full: dropped, never blocks
	if got := b.Drain(); len(got) != 2 || got[0].Kind != Next {
		t.Fatalf("drain = %+v", got)
	}
	f.fail = reason{"putus", "gone"}
	b.Publish(np(Paused, 1))
	if !f.closed || b.Status().Kind != Unavailable || b.Status().Reason != "gone" {
		t.Fatalf("status after failure = %+v", b.Status())
	}
	b.SetLanguage(true)
	if b.Status().Reason != "putus" {
		t.Fatalf("reason = %q", b.Status().Reason)
	}
}

func TestPinterfaceIID(t *testing.T) {
	// IIterable<String>, a documented id.
	if got := pinterfaceIID("pinterface({faa585ea-6214-4217-afda-7f46de5869b3};string)").String(); got != "e2fcc7c1-3bfc-5a0b-b2b0-72e769d1cb7e" {
		t.Fatalf("IIterable<String> = %s", got)
	}
	// IVector<String>
	if got := pinterfaceIID("pinterface({913337e9-11a1-4345-a3a2-4e7f956e222d};string)").String(); got != "98b9acc1-4b56-532e-ac73-03d5291cca90" {
		t.Fatalf("IVector<String> = %s", got)
	}
	if got := buttonHandlerIID().String(); got != "0557e996-7b23-5bae-aa81-ea0d671143a4" {
		t.Fatalf("button handler = %s", got)
	}
	t.Logf("position handler %s", positionHandlerIID())
}
