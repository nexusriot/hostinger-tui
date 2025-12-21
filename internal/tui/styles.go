package tui

import "github.com/charmbracelet/lipgloss"

type styles struct {
	Title   lipgloss.Style
	Help    lipgloss.Style
	Error   lipgloss.Style
	Success lipgloss.Style
	Box     lipgloss.Style
}

func defaultStyles() styles {
	return styles{
		Title:   lipgloss.NewStyle().Bold(true),
		Help:    lipgloss.NewStyle().Faint(true),
		Error:   lipgloss.NewStyle().Bold(true),
		Success: lipgloss.NewStyle().Bold(true),
		Box:     lipgloss.NewStyle().Padding(1, 2).Border(lipgloss.RoundedBorder()),
	}
}
