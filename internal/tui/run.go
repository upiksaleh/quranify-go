package tui

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

// Run starts the interface and blocks until it exits.
func Run(o Options) error {
	m := New(o)
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if m.mouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	if os.Getenv("SALEH_TUI_INPUT") == "none" {
		opts = append(opts, tea.WithInput(nil))
	}
	p := tea.NewProgram(m, opts...)
	m.send = p.Send
	_, err := p.Run()
	if !m.quitting {
		m.shutdown()
	}
	return err
}
