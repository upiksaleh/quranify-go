package tui

import (
	"os"
	"runtime"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/upiksaleh/quranify-go/internal/config"
)

// frameInterval is how often the interface wakes without input.
const frameInterval = 120 * time.Millisecond

// Run starts the interface and blocks until it exits. On macOS and Windows it
// must be called from the main goroutine, which the program keeps on the
// main thread: the OS media controls are driven from there.
func Run(o Options) error {
	m := New(o)
	// Colours are already chosen by the theme's profile; pass them through.
	opts := []tea.ProgramOption{tea.WithColorProfile(colorprofile.TrueColor)}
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

// keyboardProtocolWanted reports whether terminal media keys may be used:
// QURANIFY_KEYBOARD_PROTOCOL=0 turns them off. On Windows the console reports
// no media keys of its own; the OS media controls (SMTC) handle them.
func keyboardProtocolWanted() bool {
	if runtime.GOOS == "windows" {
		return false
	}
	on, set := config.EnvFlag("QURANIFY_KEYBOARD_PROTOCOL")
	return on || !set
}

// Update applies one event.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyboardEnhancementsMsg:
		m.kbMedia = msg.SupportsKeyDisambiguation() && keyboardProtocolWanted()
	case tickMsg:
		m.syncMedia()
		cmd = tickCmd()
	case tea.KeyPressMsg:
		for _, k := range keyEvents(tea.Key(msg)) {
			m.onKey(k)
			if m.quit {
				break
			}
		}
	case tea.PasteMsg:
		// Bracketed paste stays off, so this only comes from terminals that
		// paste that way regardless: type the text key by key.
		for _, r := range msg.Content {
			k := keyEv{code: string(r)}
			switch r {
			case '\r', '\n':
				k.code = "enter"
			case '\t':
				k.code = "tab"
			}
			m.onKey(k)
			if m.quit {
				break
			}
		}
	case tea.MouseMsg:
		if ev, ok := mouseEvent(msg); ok {
			m.onMouse(ev)
		}
	default:
		m.handleMsg(msg)
	}
	if m.quit {
		return m, tea.Quit
	}
	return m, cmd
}

// View renders the frame.
func (m *Model) View() tea.View {
	var v tea.View
	if !m.quit {
		v.SetContent(m.draw(m.width, m.height).Render())
	}
	v.AltScreen = true
	// Paste arrives as typed keys, as in the reference implementation.
	v.DisableBracketedPasteMode = true
	v.MouseMode = tea.MouseModeNone
	if m.mouse {
		v.MouseMode = tea.MouseModeAllMotion
	}
	return v
}

var namedKeys = map[rune]string{
	tea.KeyUp:        "up",
	tea.KeyDown:      "down",
	tea.KeyLeft:      "left",
	tea.KeyRight:     "right",
	tea.KeyPgUp:      "pgup",
	tea.KeyPgDown:    "pgdown",
	tea.KeyHome:      "home",
	tea.KeyEnd:       "end",
	tea.KeyEnter:     "enter",
	tea.KeyKpEnter:   "enter",
	tea.KeyEscape:    "esc",
	tea.KeyBackspace: "backspace",
	tea.KeyDelete:    "delete",
	tea.KeyTab:       "tab",
	tea.KeyF1:        "f1",
	tea.KeyF2:        "f2",
	tea.KeyF3:        "f3",
	tea.KeyF4:        "f4",
	tea.KeyF5:        "f5",
	tea.KeyF6:        "f6",
}

var mediaKeys = map[rune]string{
	tea.KeyMediaPlay:        "play",
	tea.KeyMediaPause:       "pause",
	tea.KeyMediaPlayPause:   "playpause",
	tea.KeyMediaStop:        "stop",
	tea.KeyMediaNext:        "next",
	tea.KeyMediaPrev:        "prev",
	tea.KeyMediaFastForward: "fastforward",
	tea.KeyMediaRewind:      "rewind",
	tea.KeyRaiseVol:         "raisevolume",
	tea.KeyLowerVol:         "lowervolume",
	tea.KeyMute:             "mute",
	tea.KeyMediaReverse:     "reverse",
	tea.KeyMediaRecord:      "record",
}

// keyEvents converts a key press. Text typed in one burst yields one event
// per character.
func keyEvents(k tea.Key) []keyEv {
	ctrl := k.Mod.Contains(tea.ModCtrl)
	shift := k.Mod.Contains(tea.ModShift)
	if name, ok := mediaKeys[k.Code]; ok {
		return []keyEv{{media: name}}
	}
	if name, ok := namedKeys[k.Code]; ok {
		if name == "tab" && shift {
			return []keyEv{{code: "backtab"}}
		}
		return []keyEv{{code: name, ctrl: ctrl, shift: shift}}
	}
	if k.Text != "" && !ctrl && !k.Mod.Contains(tea.ModAlt) {
		out := make([]keyEv, 0, len(k.Text))
		for _, r := range k.Text {
			out = append(out, keyEv{code: string(r), shift: shift})
		}
		return out
	}
	r := k.Code
	if r == tea.KeySpace {
		return []keyEv{{code: " ", ctrl: ctrl, shift: shift}}
	}
	if r < 0x20 || r == 0x7f || r > unicode.MaxRune || !unicode.IsPrint(r) {
		return nil
	}
	if shift {
		if k.ShiftedCode != 0 {
			r = k.ShiftedCode
		} else {
			r = unicode.ToUpper(r)
		}
	}
	return []keyEv{{code: string(r), ctrl: ctrl, shift: shift}}
}

func mouseEvent(msg tea.MouseMsg) (mouseEv, bool) {
	mo := msg.Mouse()
	ev := mouseEv{x: mo.X, y: mo.Y, shift: mo.Mod.Contains(tea.ModShift), left: mo.Button == tea.MouseLeft}
	switch msg.(type) {
	case tea.MouseClickMsg:
		switch mo.Button {
		case tea.MouseLeft, tea.MouseRight, tea.MouseMiddle:
			ev.action = "down"
		default:
			return ev, false
		}
	case tea.MouseReleaseMsg:
		ev.action = "up"
	case tea.MouseWheelMsg:
		switch mo.Button {
		case tea.MouseWheelUp:
			ev.action = "wheelup"
		case tea.MouseWheelDown:
			ev.action = "wheeldown"
		default:
			return ev, false
		}
	case tea.MouseMotionMsg:
		ev.action = "move"
		if mo.Button != tea.MouseNone {
			ev.action = "drag"
		}
	default:
		return ev, false
	}
	return ev, true
}
