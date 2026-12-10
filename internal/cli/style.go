package cli

import "github.com/charmbracelet/lipgloss"

func lipglossBlock(c lipgloss.TerminalColor) string {
	return lipgloss.NewStyle().Background(c).Render("    ")
}
