//go:build linux

package mpris

import (
	"fmt"
	"os"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	objectPath  = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	rootIface   = "org.mpris.MediaPlayer2"
	playerIface = "org.mpris.MediaPlayer2.Player"
)

// Server is an MPRIS player on the session bus.
type Server struct {
	mu      sync.Mutex
	conn    *dbus.Conn
	props   *prop.Properties
	handler func(Command)
	last    State
}

type root struct{ s *Server }

func (r root) Raise() *dbus.Error { r.s.handler(Command{Name: "raise"}); return nil }
func (r root) Quit() *dbus.Error  { r.s.handler(Command{Name: "quit"}); return nil }

type playerObj struct{ s *Server }

func (p playerObj) Next() *dbus.Error      { p.s.handler(Command{Name: "next"}); return nil }
func (p playerObj) Previous() *dbus.Error  { p.s.handler(Command{Name: "previous"}); return nil }
func (p playerObj) Pause() *dbus.Error     { p.s.handler(Command{Name: "pause"}); return nil }
func (p playerObj) PlayPause() *dbus.Error { p.s.handler(Command{Name: "playpause"}); return nil }
func (p playerObj) Stop() *dbus.Error      { p.s.handler(Command{Name: "stop"}); return nil }
func (p playerObj) Play() *dbus.Error      { p.s.handler(Command{Name: "play"}); return nil }
func (p playerObj) SeekBy(us int64) *dbus.Error {
	p.s.handler(Command{Name: "seek", Arg: float64(us) / 1e6})
	return nil
}
func (p playerObj) SetPosition(_ dbus.ObjectPath, us int64) *dbus.Error {
	p.s.handler(Command{Name: "position", Arg: float64(us) / 1e6})
	return nil
}
func (p playerObj) OpenUri(string) *dbus.Error { return nil }

// Start connects to the session bus and registers the player.
func Start(name string, handler func(Command)) (*Server, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	s := &Server{conn: conn, handler: handler}
	busName := fmt.Sprintf("org.mpris.MediaPlayer2.%s.instance%d", name, os.Getpid())
	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		conn.Close()
		if err == nil {
			err = fmt.Errorf("bus name %s is taken", busName)
		}
		return nil, err
	}
	if err := conn.Export(root{s}, objectPath, rootIface); err != nil {
		conn.Close()
		return nil, err
	}
	if err := conn.ExportWithMap(playerObj{s}, map[string]string{"SeekBy": "Seek"}, objectPath, playerIface); err != nil {
		conn.Close()
		return nil, err
	}
	ro := func(v any) *prop.Prop { return &prop.Prop{Value: v, Writable: false, Emit: prop.EmitTrue} }
	props, err := prop.Export(conn, objectPath, prop.Map{
		rootIface: {
			"CanQuit":             ro(true),
			"CanRaise":            ro(false),
			"HasTrackList":        ro(false),
			"Identity":            ro(name),
			"SupportedUriSchemes": ro([]string{}),
			"SupportedMimeTypes":  ro([]string{}),
		},
		playerIface: {
			"PlaybackStatus": ro(Stopped),
			"LoopStatus":     ro("Playlist"),
			"Rate":           ro(1.0),
			"Shuffle":        ro(false),
			"Metadata":       ro(map[string]dbus.Variant{"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/org/mpris/MediaPlayer2/TrackList/NoTrack"))}),
			"Volume": {Value: 1.0, Writable: true, Emit: prop.EmitTrue, Callback: func(c *prop.Change) *dbus.Error {
				if v, ok := c.Value.(float64); ok {
					handler(Command{Name: "volume", Arg: v})
				}
				return nil
			}},
			"Position":      {Value: int64(0), Writable: false, Emit: prop.EmitFalse},
			"MinimumRate":   ro(0.75),
			"MaximumRate":   ro(1.5),
			"CanGoNext":     ro(false),
			"CanGoPrevious": ro(false),
			"CanPlay":       ro(true),
			"CanPause":      ro(true),
			"CanSeek":       ro(true),
			"CanControl":    {Value: true, Writable: false, Emit: prop.EmitFalse},
		},
	})
	if err != nil {
		conn.Close()
		return nil, err
	}
	s.props = props
	node := &introspect.Node{
		Name: string(objectPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{Name: rootIface, Methods: introspect.Methods(root{s}), Properties: props.Introspection(rootIface)},
			{Name: playerIface, Methods: playerMethods(s), Properties: props.Introspection(playerIface)},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(node), objectPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		conn.Close()
		return nil, err
	}
	return s, nil
}

func trackPath(id string) dbus.ObjectPath {
	clean := make([]byte, 0, len(id))
	for i := 0; i < len(id); i++ {
		c := id[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
			clean = append(clean, c)
		} else {
			clean = append(clean, '_')
		}
	}
	if len(clean) == 0 {
		return "/org/mpris/MediaPlayer2/TrackList/NoTrack"
	}
	return dbus.ObjectPath("/org/quranify/track/" + string(clean))
}

// Update publishes a new state; unchanged properties are not re-sent.
func (s *Server) Update(st State) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last.Status != st.Status {
		s.props.SetMust(playerIface, "PlaybackStatus", st.Status)
	}
	if s.last.TrackID != st.TrackID || s.last.Title != st.Title || s.last.Length != st.Length {
		md := map[string]dbus.Variant{
			"mpris:trackid": dbus.MakeVariant(trackPath(st.TrackID)),
			"xesam:title":   dbus.MakeVariant(st.Title),
			"xesam:artist":  dbus.MakeVariant([]string{st.Artist}),
			"xesam:album":   dbus.MakeVariant(st.Album),
		}
		if st.Length > 0 {
			md["mpris:length"] = dbus.MakeVariant(int64(st.Length * 1e6))
		}
		s.props.SetMust(playerIface, "Metadata", md)
	}
	if s.last.Volume != st.Volume {
		s.props.SetMust(playerIface, "Volume", st.Volume)
	}
	if s.last.CanNext != st.CanNext {
		s.props.SetMust(playerIface, "CanGoNext", st.CanNext)
	}
	if s.last.CanPrev != st.CanPrev {
		s.props.SetMust(playerIface, "CanGoPrevious", st.CanPrev)
	}
	s.props.SetMust(playerIface, "Position", int64(st.Position*1e6))
	s.last = st
}

// SetPosition updates the position without a change signal.
func (s *Server) SetPosition(secs float64) {
	if s == nil {
		return
	}
	s.props.SetMust(playerIface, "Position", int64(secs*1e6))
}

// Seeked tells clients the position jumped.
func (s *Server) Seeked(secs float64) {
	if s == nil {
		return
	}
	_ = s.conn.Emit(objectPath, playerIface+".Seeked", int64(secs*1e6))
}

// Close releases the bus name.
func (s *Server) Close() {
	if s != nil && s.conn != nil {
		s.conn.Close()
	}
}

// playerMethods lists the player methods under their D-Bus names.
func playerMethods(s *Server) []introspect.Method {
	ms := introspect.Methods(playerObj{s})
	for i := range ms {
		if ms[i].Name == "SeekBy" {
			ms[i].Name = "Seek"
		}
	}
	return ms
}
