package tui

import (
	"fmt"

	"github.com/ohp1x/saleh-cli/internal/mpris"
	"github.com/ohp1x/saleh-cli/internal/player"
)

type mediaMsg mpris.Command

// mediaControls bridges playback to the desktop media controls. A nil value
// means the feature is off.
type mediaControls = *mediaBridge

type mediaBridge struct {
	srv *mpris.Server
	err error
}

func startMedia(m *Model) *mediaBridge {
	srv, err := mpris.Start("saleh", func(c mpris.Command) { m.send(mediaMsg(c)) })
	return &mediaBridge{srv: srv, err: err}
}

func (b *mediaBridge) label() string {
	switch {
	case b == nil:
		return t("tui.off")
	case b.err != nil:
		return t("tui.media.unavailable")
	}
	return t("tui.media.active")
}

func (b *mediaBridge) state(m *Model) mpris.State {
	st := mpris.State{Status: mpris.Stopped, Volume: float64(m.status.Volume) / 100}
	tr, ok := m.current()
	if ok {
		st.TrackID = fmt.Sprintf("%d_%d_%d_%d", tr.ReciterID, tr.MoshafID, tr.Surah, m.ctl.Playlist.Index)
		st.Title = tr.Title()
		st.Artist = tr.ReciterName
		st.Album = tr.MoshafName
		st.CanNext = m.ctl.Playlist.Index+1 < m.queueLen()
		st.CanPrev = m.ctl.Playlist.Index > 0
	}
	switch m.status.State {
	case player.Playing:
		st.Status = mpris.Playing
	case player.Paused:
		st.Status = mpris.Paused
	}
	if m.status.HasDur {
		st.Length = m.status.Duration
	}
	if m.status.HasPos {
		st.Position = m.status.Position
	}
	return st
}

func (b *mediaBridge) update(m *Model) {
	if b == nil || b.srv == nil {
		return
	}
	b.srv.Update(b.state(m))
}

func (b *mediaBridge) position(m *Model) {
	if b == nil || b.srv == nil || !m.status.HasPos {
		return
	}
	b.srv.SetPosition(m.status.Position)
}

func (b *mediaBridge) close() {
	if b != nil && b.srv != nil {
		b.srv.Close()
	}
}

func (m *Model) onMedia(c mediaMsg) {
	switch c.Name {
	case "playpause":
		m.togglePause()
	case "play":
		if m.status.State != player.Playing {
			m.togglePause()
		}
	case "pause":
		if m.status.State == player.Playing {
			m.togglePause()
		}
	case "stop":
		m.stop()
	case "next":
		m.next()
	case "previous":
		m.prevTrack()
	case "seek":
		m.seek(c.Arg)
		if m.media != nil && m.media.srv != nil {
			m.media.srv.Seeked(m.status.Position)
		}
	case "position":
		if m.ctl != nil {
			m.ctl.Engine.SeekTo(c.Arg)
			m.status = m.ctl.Engine.Status()
		}
	case "volume":
		ctl := m.controller()
		ctl.Engine.SetVolume(int(c.Arg*100 + 0.5))
		m.settings.Volume = ctl.Engine.Volume()
		m.status = ctl.Engine.Status()
	case "quit":
		m.quitting = true
	}
}
