package tui

import "github.com/charmbracelet/lipgloss"

type styles struct {
	Title   lipgloss.Style
	Help    lipgloss.Style
	Error   lipgloss.Style
	Success lipgloss.Style
	Box     lipgloss.Style
	Label   lipgloss.Style
	Value   lipgloss.Style
	Hint    lipgloss.Style

	StatusRunning      lipgloss.Style
	StatusStopped      lipgloss.Style
	StatusTransitional lipgloss.Style
	StatusUnknown      lipgloss.Style
}

func defaultStyles() styles {
	return styles{
		Title:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12")),
		Help:    lipgloss.NewStyle().Faint(true),
		Error:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("9")),
		Success: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("10")),
		Box:     lipgloss.NewStyle().Padding(1, 2).Border(lipgloss.RoundedBorder()),
		Label:   lipgloss.NewStyle().Faint(true).Width(14),
		Value:   lipgloss.NewStyle().Bold(true),
		Hint:    lipgloss.NewStyle().Faint(true).Italic(true),

		StatusRunning:      lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true),
		StatusStopped:      lipgloss.NewStyle().Foreground(lipgloss.Color("9")),
		StatusTransitional: lipgloss.NewStyle().Foreground(lipgloss.Color("11")),
		StatusUnknown:      lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
	}
}

// StyleStatus returns the styled status string based on its value.
func (s styles) StyleStatus(status string) string {
	if status == "" {
		return s.StatusUnknown.Render("unknown")
	}
	switch status {
	case "running", "active", "started", "online":
		return s.StatusRunning.Render(status)
	case "stopped", "off", "shutoff", "halted":
		return s.StatusStopped.Render(status)
	case "starting", "stopping", "restarting", "rebooting", "provisioning", "installing", "pending", "creating":
		return s.StatusTransitional.Render(status)
	default:
		return s.StatusUnknown.Render(status)
	}
}
