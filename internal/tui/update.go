package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ohp1x/saleh-cli/internal/download"
	"github.com/ohp1x/saleh-cli/internal/player"
)

// Init starts loading the catalog and the clock.
func (m *Model) Init() tea.Cmd {
	m.catLoading = true
	if len(m.opt.Notices) > 0 {
		m.flash(strings.Join(m.opt.Notices, " · "))
	}
	return tea.Batch(loadCatalog(false), tick(), tea.SetWindowTitle("saleh"))
}

// Update handles one message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		m.onTick()
		if m.quitting {
			return m, nil
		}
		return m, tick()
	case catalogMsg:
		m.catLoading = false
		if msg.err != nil {
			m.catErr = msg.err.Error()
			m.flash(m.catErr)
			break
		}
		m.cat, m.catErr, m.catStale = msg.cat, "", msg.stale
		for i := range m.browses {
			b := m.browses[i]
			b.Rebuild(m.ctx())
			b.SelectFirst()
		}
		m.syncDetails()
		if msg.stale {
			m.flash(t("tui.catalogStale"))
		}
	case mp3Msg:
		m.mp3Loading = false
		if msg.err != nil {
			m.mp3Status = msg.err.Error()
			break
		}
		m.mp3 = msg.cat
		m.mp3Status = t("tui.mp3Loaded", len(msg.cat.Reciters))
	case versesMsg:
		m.text.loading = false
		if msg.err != nil {
			m.text.err = msg.err.Error()
			break
		}
		m.verses[msg.surah] = msg.verses
		if msg.basmala != "" {
			m.basmala[msg.surah] = msg.basmala
		}
		m.text.err = ""
		// another surah may have been requested while this one loaded
		if _, ok := m.verses[m.text.surah]; !ok && m.sec.isReader() {
			m.requestVerses(m.text.surah)
		}
	case resolvedMsg:
		prev := m.enqueue
		m.enqueue = msg.enqueue
		m.startResolution(msg.res, msg.start, msg.shuffle, msg.recent)
		m.enqueue = prev
	case dlEventMsg:
		m.onDownloadEvent(download.Event(msg))
	case dlDoneMsg:
		c := download.Counts(msg)
		m.dl.running = false
		m.dl.counts = &c
		m.flash(t("tui.dl.finished", c.OK, c.Skipped, c.Failed, c.Stopped))
	case mediaMsg:
		m.onMedia(msg)
	case tea.KeyMsg:
		if cmd := m.onKey(msg); cmd != nil {
			return m, cmd
		}
	case tea.MouseMsg:
		if m.mouse {
			m.onMouse(msg)
		}
	}
	if m.quitting {
		m.shutdown()
		return m, tea.Quit
	}
	if cmd := m.pendingCmd; cmd != nil {
		m.pendingCmd = nil
		return m, cmd
	}
	return m, nil
}

func (m *Model) onTick() {
	if !m.sleepUntil.IsZero() && time.Now().After(m.sleepUntil) {
		m.sleepUntil = time.Time{}
		if m.ctl != nil {
			m.ctl.Engine.SetPause(true)
		}
		m.flash(t("tui.sleepPaused"))
	}
	if m.ctl == nil {
		return
	}
	prev := m.status.State
	st := m.ctl.Engine.Status()
	eof := st.State != player.Stopped && st.State != player.Idle && m.ctl.Engine.EOF()
	m.status = st
	if err := m.ctl.Engine.TakeAmbientError(); err != nil {
		m.flash(err.Error())
	}
	if eof {
		tr, ok, err := m.ctl.OnEOF()
		switch {
		case err != nil:
			m.flash(err.Error())
		case ok:
			m.flash(glyphPlay() + " " + tr.Label())
		}
		m.status = m.ctl.Engine.Status()
		m.afterTrackChange()
		return
	}
	if prev != st.State {
		m.media.update(m)
	} else {
		m.media.position(m)
	}
}

// shutdown stops playback and saves state.
func (m *Model) shutdown() {
	if m.dl.cancel != nil {
		m.dl.cancel()
	}
	if m.eng != nil {
		m.settings.Volume = m.eng.Volume()
		_, m.settings.AmbientVolume = m.eng.Ambient()
		m.eng.Close()
	}
	m.media.close()
	_ = m.settings.SaveTo(m.opt.SettingsPath)
}
