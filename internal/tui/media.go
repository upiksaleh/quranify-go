package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/upiksaleh/quranify-go/internal/media"
	"github.com/upiksaleh/quranify-go/internal/player"
	"github.com/upiksaleh/quranify-go/internal/track"
)

// syncMedia follows the media controls setting, runs the OS event loop once,
// applies the commands that arrived and advances the interface. Called once
// per frame on the main goroutine; the order matches the reference
// implementation: restart, pump, drain, tick, publish.
func (m *Model) syncMedia() {
	if m.mediaWant != m.bridgeOn {
		// Release the old registration before making a new one.
		m.bridge.Close()
		m.bridge = media.NewOff()
		if m.mediaWant {
			m.bridge = media.Start(isID())
		}
		m.bridgeOn = m.mediaWant
	}
	m.bridge.SetLanguage(isID())
	m.bridge.Pump()
	for _, c := range m.bridge.Drain() {
		m.mediaCmd(c)
	}
	m.tick()
	if m.bridgeOn {
		m.bridge.Publish(m.nowPlaying())
	}
	m.mediaStatus = m.bridge.Status()
}

// closeMedia marks playback stopped and unregisters from the OS.
func (m *Model) closeMedia() {
	m.bridge.Close()
	m.bridge = media.NewOff()
	m.bridgeOn = false
}

// mediaKey runs a terminal media key (kitty keyboard protocol). Keys only
// count while the protocol is active, as in the reference implementation.
func (m *Model) mediaKey(name string) {
	if !m.kbMedia {
		return
	}
	if c, ok := media.FromKey(name); ok {
		m.mediaCmd(c)
	}
}

// nowPlaying is the metadata for the OS: title "number · Latin · Arabic",
// artist the reciter, album the riwayah or moshaf (or the stream origin).
// No media URL is published.
func (m *Model) nowPlaying() media.NowPlaying {
	tk, ok := m.currentTrack()
	if !ok {
		return media.Idle()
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
	np := media.NowPlaying{Title: title, Artist: tk.ReciterName, Album: album, State: media.Stopped}
	if s := m.status; s != nil {
		switch s.State {
		case player.Playing:
			np.State = media.Playing
		case player.Paused:
			np.State = media.Paused
		}
		np.Duration, np.HasDuration = s.Duration, s.HasDur
		np.Position, np.HasPosition = s.Position, s.HasPos
		np.Volume, np.HasVolume = s.Volume, true
		if s.Muted {
			np.Volume = 0
		}
	}
	return np
}

// mediaCmd runs a command from the OS media controls or a media key.
func (m *Model) mediaCmd(c media.Cmd) {
	var state player.State = -1
	if m.ctl != nil {
		state = m.ctl.Engine.Status().State
	}
	switch c.Kind {
	case media.Toggle:
		m.playerCmd(CtrlPlay)
	case media.Play:
		switch state {
		case player.Paused:
			m.ctl.Engine.SetPause(false)
		case player.Playing:
		default:
			m.playerCmd(CtrlPlay)
		}
	case media.Pause:
		if state == player.Playing {
			m.ctl.Engine.SetPause(true)
		}
	case media.Next:
		m.playerCmd(CtrlNext)
	case media.Prev:
		m.playerCmd(CtrlPrev)
	case media.Stop:
		m.playerCmd(CtrlStop)
	case media.SeekBy:
		if m.ctl != nil {
			m.ctl.Engine.Seek(c.Secs)
		}
	case media.SetPosition:
		if m.ctl != nil {
			m.ctl.Engine.SeekTo(max(c.Secs, 0))
		}
	case media.SetVolume:
		if m.ctl != nil {
			m.ctl.Engine.SetVolume(c.Vol)
		}
	case media.VolumeBy:
		if m.ctl != nil {
			m.ctl.Engine.AdjustVolume(c.Vol)
		}
	case media.ToggleMute:
		m.toggleMute()
	}
	// refresh the status on the next frame
	m.lastStatus = time.Now().Add(-time.Second)
}
