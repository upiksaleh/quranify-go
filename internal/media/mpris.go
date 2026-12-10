//go:build unix && !darwin

package media

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

// BackendName is the OS media controls on this system.
const BackendName = "MPRIS"

const (
	mprisPath   = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	rootIface   = "org.mpris.MediaPlayer2"
	playerIface = "org.mpris.MediaPlayer2.Player"
)

// busAddressUsable reports whether a session bus address looks usable: a
// unix:path= entry must point to an existing file; other kinds (abstract,
// tcp, ...) are assumed to work.
func busAddressUsable(addr string) bool {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return false
	}
	for _, one := range strings.Split(addr, ";") {
		rest, ok := strings.CutPrefix(one, "unix:")
		if !ok {
			if one != "" {
				return true
			}
			continue
		}
		path := ""
		for _, kv := range strings.Split(rest, ",") {
			if p, ok := strings.CutPrefix(kv, "path="); ok {
				path = p
				break
			}
		}
		if path == "" {
			return true
		}
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

// precheck refuses to start without a session bus.
func precheck() error {
	addr := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	socket := false
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		if _, err := os.Stat(filepath.Join(d, "bus")); err == nil {
			socket = true
		}
	}
	if busAddressUsable(addr) || (addr == "" && socket) {
		return nil
	}
	return reason{"D-Bus sesi tidak ada", "no D-Bus session"}
}

type mpris struct {
	mu       sync.Mutex
	conn     *dbus.Conn
	props    *prop.Properties
	emit     func(Cmd)
	duration int64 // microseconds, 0 when unknown
	hasDur   bool
}

type mprisRoot struct{ s *mpris }

// Raise and Quit are accepted but do nothing: the player lives in a terminal.
func (mprisRoot) Raise() *dbus.Error { return nil }
func (mprisRoot) Quit() *dbus.Error  { return nil }

type mprisPlayer struct{ s *mpris }

func (p mprisPlayer) Next() *dbus.Error      { p.s.emit(Cmd{Kind: Next}); return nil }
func (p mprisPlayer) Previous() *dbus.Error  { p.s.emit(Cmd{Kind: Prev}); return nil }
func (p mprisPlayer) Pause() *dbus.Error     { p.s.emit(Cmd{Kind: Pause}); return nil }
func (p mprisPlayer) PlayPause() *dbus.Error { p.s.emit(Cmd{Kind: Toggle}); return nil }
func (p mprisPlayer) Stop() *dbus.Error      { p.s.emit(Cmd{Kind: Stop}); return nil }
func (p mprisPlayer) Play() *dbus.Error      { p.s.emit(Cmd{Kind: Play}); return nil }

// SeekBy implements Seek(offset µs).
func (p mprisPlayer) SeekBy(us int64) *dbus.Error {
	secs := float64(us) / 1e6
	if c, ok := osSeek(us > 0, abs(secs)); ok {
		p.s.emit(c)
	}
	return nil
}

// SetPosition jumps to a position; positions past the track length are
// ignored, as the specification asks.
func (p mprisPlayer) SetPosition(_ dbus.ObjectPath, us int64) *dbus.Error {
	if us < 0 {
		return nil
	}
	p.s.mu.Lock()
	dur, has := p.s.duration, p.s.hasDur
	p.s.mu.Unlock()
	if has && us > dur {
		return nil
	}
	p.s.emit(Cmd{Kind: SetPosition, Secs: float64(us) / 1e6})
	return nil
}

func (mprisPlayer) OpenUri(string) *dbus.Error { return nil }

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func startBackend(emit func(Cmd)) (backend, error) {
	if err := precheck(); err != nil {
		return nil, err
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	s := &mpris{conn: conn, emit: emit}
	fail := func(err error) (backend, error) {
		conn.Close()
		return nil, err
	}
	if err := conn.Export(mprisRoot{s}, mprisPath, rootIface); err != nil {
		return fail(err)
	}
	if err := conn.ExportWithMap(mprisPlayer{s}, map[string]string{"SeekBy": "Seek"}, mprisPath, playerIface); err != nil {
		return fail(err)
	}
	ro := func(v any) *prop.Prop { return &prop.Prop{Value: v, Writable: false, Emit: prop.EmitTrue} }
	props, err := prop.Export(conn, mprisPath, prop.Map{
		rootIface: {
			"CanQuit":             ro(true),
			"CanRaise":            ro(true),
			"HasTrackList":        ro(false),
			"Identity":            ro("Quranify"),
			"SupportedUriSchemes": ro([]string{}),
			"SupportedMimeTypes":  ro([]string{}),
		},
		playerIface: {
			"PlaybackStatus": ro("Stopped"),
			"Rate":           ro(1.0),
			"Metadata":       ro(metadataMap(NowPlaying{}, false)),
			"Volume": {Value: 1.0, Writable: true, Emit: prop.EmitTrue, Callback: func(c *prop.Change) *dbus.Error {
				if v, ok := c.Value.(float64); ok {
					if cmd, ok := osVolume(v); ok {
						emit(cmd)
					}
				}
				return nil
			}},
			"Position":      {Value: int64(0), Writable: false, Emit: prop.EmitFalse},
			"MinimumRate":   ro(1.0),
			"MaximumRate":   ro(1.0),
			"CanGoNext":     ro(true),
			"CanGoPrevious": ro(true),
			"CanPlay":       ro(true),
			"CanPause":      ro(true),
			"CanSeek":       ro(true),
			"CanControl":    ro(true),
		},
	})
	if err != nil {
		return fail(err)
	}
	s.props = props
	node := &introspect.Node{
		Name: string(mprisPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{Name: rootIface, Methods: introspect.Methods(mprisRoot{s}), Properties: props.Introspection(rootIface)},
			{Name: playerIface, Methods: playerMethods(s), Properties: props.Introspection(playerIface)},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(node), mprisPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return fail(err)
	}
	name := fmt.Sprintf("org.mpris.MediaPlayer2.quranify.instance%d", os.Getpid())
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil {
		return fail(err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return fail(fmt.Errorf("bus name %s is taken", name))
	}
	return s, nil
}

// metadataMap is the MPRIS metadata. The track id is "/" so SetPosition is
// accepted; there is no art URL.
func metadataMap(np NowPlaying, set bool) map[string]dbus.Variant {
	md := map[string]dbus.Variant{"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/"))}
	if !set {
		return md
	}
	if d, ok := np.duration(); ok {
		md["mpris:length"] = dbus.MakeVariant(int64(d * 1e6))
	}
	if np.Title != "" {
		md["xesam:title"] = dbus.MakeVariant(np.Title)
	}
	if np.Artist != "" {
		md["xesam:artist"] = dbus.MakeVariant([]string{np.Artist})
	}
	if np.Album != "" {
		md["xesam:album"] = dbus.MakeVariant(np.Album)
	}
	return md
}

func (s *mpris) setMetadata(np NowPlaying) error {
	d, ok := np.duration()
	s.mu.Lock()
	s.duration, s.hasDur = int64(d*1e6), ok
	s.mu.Unlock()
	return s.put("Metadata", metadataMap(np, true))
}

func (s *mpris) setPlayback(np NowPlaying) error {
	status := "Stopped"
	switch np.State {
	case Playing:
		status = "Playing"
	case Paused:
		status = "Paused"
	}
	var pos int64
	if p, ok := np.progress(); ok {
		pos = int64(p * 1e6)
	}
	if err := s.put("Position", pos); err != nil {
		return err
	}
	return s.put("PlaybackStatus", status)
}

func (s *mpris) setVolume(v int) error {
	return s.put("Volume", float64(v)/100)
}

// put stores a player property and signals the change.
func (s *mpris) put(name string, v any) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("mpris %s: %v", name, r)
		}
	}()
	s.props.SetMust(playerIface, name, v)
	return nil
}

func (s *mpris) pump() {}

func (s *mpris) close() { s.conn.Close() }

// playerMethods lists the player methods under their D-Bus names.
func playerMethods(s *mpris) []introspect.Method {
	ms := introspect.Methods(mprisPlayer{s})
	for i := range ms {
		if ms[i].Name == "SeekBy" {
			ms[i].Name = "Seek"
		}
	}
	return ms
}
