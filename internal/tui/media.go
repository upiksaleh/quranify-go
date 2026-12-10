package tui

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/mpris"
	"github.com/upiksaleh/quranify-go/internal/player"
	"github.com/upiksaleh/quranify-go/internal/track"
)

// mediaMsg is a command from the desktop media controls.
type mediaMsg mpris.Command

// mediaControls bridges playback to the desktop media controls (MPRIS).
type mediaControls struct {
	want bool
	srv  *mpris.Server
	err  error
	on   bool
}

func mediaBackend() string {
	switch runtime.GOOS {
	case "darwin":
		return "Now Playing"
	case "windows":
		return "SMTC"
	}
	return "MPRIS"
}

func (c *mediaControls) label() string {
	switch {
	case !c.on:
		return tr("mati", "off")
	case c.err != nil:
		reason := strings.SplitN(c.err.Error(), "\n", 2)[0]
		return tr("tidak tersedia ("+reason+")", "unavailable ("+reason+")")
	}
	return tr("aktif · ", "active · ") + mediaBackend()
}

// sync starts or stops the bridge to follow the setting and publishes the
// current state.
func (c *mediaControls) sync(m *Model) {
	if c.want != c.on {
		c.stop()
		if c.want {
			c.srv, c.err = mpris.Start("quranify", func(cmd mpris.Command) { m.send(mediaMsg(cmd)) })
		}
		c.on = c.want
	}
	if c.on && c.srv != nil {
		c.srv.Update(m.nowPlaying())
	}
}

func (c *mediaControls) stop() {
	if c.srv != nil {
		c.srv.Close()
	}
	c.srv, c.err, c.on = nil, nil, false
}

// nowPlaying is the metadata for the OS: title "number · Latin · Arabic",
// artist the reciter, album the riwayah or moshaf (or the stream origin).
func (m *Model) nowPlaying() mpris.State {
	st := mpris.State{Status: mpris.Stopped}
	tk, ok := m.currentTrack()
	if !ok {
		return st
	}
	latin, arabic := tk.SurahName, tk.SurahNameAr
	if s := m.cat.Surah(tk.Surah); s != nil {
		if latin == "" {
			latin = s.Transliteration
		}
		if arabic == "" {
			arabic = s.NameArabic
		}
	}
	title := fmt.Sprint(tk.Surah)
	for _, part := range []string{latin, arabic} {
		if p := strings.TrimSpace(part); p != "" {
			title += " · " + p
		}
	}
	album := tk.Riwayah
	if album == "" {
		album = tk.MoshafName
	}
	if album == "" {
		album = "Quranify"
		if tk.Origin == track.Stream {
			album = "MP3Quran"
		}
	}
	st.TrackID = fmt.Sprintf("%d_%d_%d_%d", tk.ReciterID, tk.MoshafID, tk.Surah, m.ctl.Playlist.Index)
	st.Title, st.Artist, st.Album = title, tk.ReciterName, album
	st.CanNext = m.ctl.Playlist.Index+1 < m.queueLen()
	st.CanPrev = m.ctl.Playlist.Index > 0
	if s := m.status; s != nil {
		switch s.State {
		case player.Playing:
			st.Status = mpris.Playing
		case player.Paused:
			st.Status = mpris.Paused
		}
		if s.HasDur {
			st.Length = s.Duration
		}
		if s.HasPos {
			st.Position = s.Position
		}
		st.Volume = float64(s.Volume) / 100
		if s.Muted {
			st.Volume = 0
		}
	}
	return st
}

// mediaCmd runs a command from the media controls.
func (m *Model) mediaCmd(c mediaMsg) {
	var state player.State = -1
	if m.ctl != nil {
		state = m.ctl.Engine.Status().State
	}
	switch c.Name {
	case "playpause":
		m.playerCmd(CtrlPlay)
	case "play":
		switch state {
		case player.Paused:
			m.ctl.Engine.SetPause(false)
		case player.Playing:
		default:
			m.playerCmd(CtrlPlay)
		}
	case "pause":
		if state == player.Playing {
			m.ctl.Engine.SetPause(true)
		}
	case "next":
		m.playerCmd(CtrlNext)
	case "previous":
		m.playerCmd(CtrlPrev)
	case "stop":
		m.playerCmd(CtrlStop)
	case "seek":
		if m.ctl != nil {
			m.ctl.Engine.Seek(c.Arg)
		}
	case "position":
		if m.ctl != nil {
			m.ctl.Engine.SeekTo(max(c.Arg, 0))
		}
	case "volume":
		if m.ctl != nil {
			m.ctl.Engine.SetVolume(int(c.Arg*100 + 0.5))
		}
	case "quit":
		m.quit = true
	}
	m.lastStatus = time.Now().Add(-time.Second)
}
