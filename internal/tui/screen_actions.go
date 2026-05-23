package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateActions(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadActionsCmd(m.current.ID)}
		case "j", "down":
			if m.actionsIdx < len(m.vmActions)-1 {
				m.actionsIdx++
			}
		case "k", "up":
			if m.actionsIdx > 0 {
				m.actionsIdx--
			}
		}
	}
	return nil
}

func (m Model) viewActions() string {
	w := min(m.width-2, 100)
	title := m.styles.Title.Render("Action log: " + m.current.Hostname)
	if len(m.vmActions) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(no actions)")
	}
	var rows []string
	for i, a := range m.vmActions {
		mark := "  "
		if i == m.actionsIdx {
			mark = "→ "
		}
		ts := "-"
		if !a.CreatedAt.IsZero() {
			ts = a.CreatedAt.UTC().Format("2006-01-02 15:04")
		}
		age := ""
		if !a.CreatedAt.IsZero() {
			d := time.Since(a.CreatedAt).Truncate(time.Minute)
			age = fmt.Sprintf(" (%s ago)", d)
		}
		stateStyle := m.styles.Value.Render(a.State)
		switch a.State {
		case "completed":
			stateStyle = m.styles.StatusRunning.Render(a.State)
		case "failed":
			stateStyle = m.styles.StatusStopped.Render(a.State)
		case "pending":
			stateStyle = m.styles.StatusTransitional.Render(a.State)
		}
		rows = append(rows, fmt.Sprintf("%s%-22s  %s  %s%s",
			mark, a.Name, ts, stateStyle, age))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}
