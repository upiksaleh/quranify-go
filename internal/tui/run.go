package tui

import (
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// frameInterval is how often the interface wakes without input.
const frameInterval = 120 * time.Millisecond

// Run starts the interface and blocks until it exits.
func Run(o Options) error {
	m := New(o)
	opts := []tea.ProgramOption{tea.WithAltScreen(), tea.WithMouseAllMotion()}
	if os.Getenv("QURANIFY_TUI_INPUT") == "none" {
		opts = append(opts, tea.WithInput(nil))
	}
	p := tea.NewProgram(m, opts...)
	m.send = p.Send
	_, err := p.Run()
	m.shutdown()
	return err
}

func tickCmd() tea.Cmd {
	return tea.Tick(frameInterval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Init starts the frame clock.
func (m *Model) Init() tea.Cmd { return tickCmd() }

// Update applies one event.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		m.media.sync(m)
		m.tick()
		cmd = tickCmd()
	case tea.KeyMsg:
		for _, k := range keyEvents(msg) {
			m.onKey(k)
			if m.quit {
				break
			}
		}
	case tea.MouseMsg:
		if ev, ok := mouseEvent(msg); ok {
			m.onMouse(ev)
		}
	case mediaMsg:
		m.mediaCmd(msg)
	default:
		m.handleMsg(msg)
	}
	if m.quit {
		return m, tea.Quit
	}
	return m, cmd
}

// View renders the frame.
func (m *Model) View() string {
	if m.quit {
		return ""
	}
	return m.draw(m.width, m.height).Render()
}

// keyEvents converts a key message; pasted text yields one event per rune.
func keyEvents(msg tea.KeyMsg) []keyEv {
	switch msg.Type {
	case tea.KeyRunes:
		out := make([]keyEv, 0, len(msg.Runes))
		for _, r := range msg.Runes {
			out = append(out, keyEv{code: string(r)})
		}
		return out
	case tea.KeySpace:
		return []keyEv{{code: " "}}
	case tea.KeyUp:
		return []keyEv{{code: "up"}}
	case tea.KeyDown:
		return []keyEv{{code: "down"}}
	case tea.KeyLeft:
		return []keyEv{{code: "left"}}
	case tea.KeyRight:
		return []keyEv{{code: "right"}}
	case tea.KeyShiftLeft:
		return []keyEv{{code: "left", shift: true}}
	case tea.KeyShiftRight:
		return []keyEv{{code: "right", shift: true}}
	case tea.KeyShiftUp:
		return []keyEv{{code: "up", shift: true}}
	case tea.KeyShiftDown:
		return []keyEv{{code: "down", shift: true}}
	case tea.KeyPgUp:
		return []keyEv{{code: "pgup"}}
	case tea.KeyPgDown:
		return []keyEv{{code: "pgdown"}}
	case tea.KeyHome:
		return []keyEv{{code: "home"}}
	case tea.KeyEnd:
		return []keyEv{{code: "end"}}
	case tea.KeyEnter:
		return []keyEv{{code: "enter"}}
	case tea.KeyEsc:
		return []keyEv{{code: "esc"}}
	case tea.KeyBackspace:
		return []keyEv{{code: "backspace"}}
	case tea.KeyDelete:
		return []keyEv{{code: "delete"}}
	case tea.KeyTab:
		return []keyEv{{code: "tab"}}
	case tea.KeyShiftTab:
		return []keyEv{{code: "backtab"}}
	case tea.KeyF1, tea.KeyF2, tea.KeyF3, tea.KeyF4, tea.KeyF5, tea.KeyF6:
		return []keyEv{{code: msg.String()}}
	case tea.KeyCtrlC:
		return []keyEv{{code: "c", ctrl: true}}
	case tea.KeyCtrlQ:
		return []keyEv{{code: "q", ctrl: true}}
	case tea.KeyCtrlP:
		return []keyEv{{code: "p", ctrl: true}}
	case tea.KeyCtrlK:
		return []keyEv{{code: "k", ctrl: true}}
	case tea.KeyCtrlT:
		return []keyEv{{code: "t", ctrl: true}}
	}
	return nil
}

func mouseEvent(msg tea.MouseMsg) (mouseEv, bool) {
	ev := mouseEv{x: msg.X, y: msg.Y, shift: msg.Shift, left: msg.Button == tea.MouseButtonLeft}
	switch msg.Action {
	case tea.MouseActionPress:
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			ev.action = "wheelup"
		case tea.MouseButtonWheelDown:
			ev.action = "wheeldown"
		case tea.MouseButtonLeft, tea.MouseButtonRight, tea.MouseButtonMiddle:
			ev.action = "down"
		default:
			return ev, false
		}
	case tea.MouseActionRelease:
		ev.action = "up"
	case tea.MouseActionMotion:
		ev.action = "move"
		if msg.Button != tea.MouseButtonNone {
			ev.action = "drag"
		}
	default:
		return ev, false
	}
	return ev, true
}
