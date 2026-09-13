package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateMonarx(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadMonarxCmd(m.current.ID)}
		case "i":
			if !m.monarx.Installed {
				m.gotoConfirm(confirmInstallMonarx,
					"Install the Monarx malware scanner on "+m.current.Hostname+"?")
			}
		case "u":
			if m.monarx.Installed {
				m.gotoConfirm(confirmUninstallMonarx,
					"Uninstall Monarx from "+m.current.Hostname+"?")
			}
		}
	}
	return nil
}

func (m Model) viewMonarx() string {
	w := min(m.width-2, 100)
	title := m.styles.Title.Render("Malware scanner — " + m.current.Hostname)

	if !m.monarx.Installed {
		return m.styles.Box.Width(w).Render(
			title + "\n\n" + m.styles.Hint.Render("Monarx is not installed.") +
				"\n\nPress 'i' to install the agent.")
	}

	s := m.monarx
	scanWindow := "-"
	if !s.ScanStartedAt.IsZero() {
		scanWindow = s.ScanStartedAt.Format("2006-01-02 15:04")
		if !s.ScanEndedAt.IsZero() {
			scanWindow += " → " + s.ScanEndedAt.Format("15:04")
		}
	}
	malStyle := m.styles.StatusRunning
	if s.Malicious > 0 || s.Compromised > 0 {
		malStyle = m.styles.StatusStopped
	}
	rows := []string{
		m.styles.Label.Render("Status") + " " + m.styles.StatusRunning.Render("installed"),
		m.styles.Label.Render("Scanned") + " " + m.styles.Value.Render(fmt.Sprintf("%d files", s.ScannedFiles)),
		m.styles.Label.Render("Malicious") + " " + malStyle.Render(fmt.Sprintf("%d", s.Malicious)),
		m.styles.Label.Render("Compromised") + " " + malStyle.Render(fmt.Sprintf("%d", s.Compromised)),
		m.styles.Label.Render("Records") + " " + m.styles.Value.Render(fmt.Sprintf("%d", s.Records)),
		m.styles.Label.Render("Last scan") + " " + m.styles.Value.Render(scanWindow),
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}
