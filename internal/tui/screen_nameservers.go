package tui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateNameservers(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc":
			m.nsInputs[m.nsFocus].Blur()
			m.screen = m.prevScrnOr(screenList)
			return nil
		case "tab", "down":
			m.nsInputs[m.nsFocus].Blur()
			m.nsFocus = (m.nsFocus + 1) % len(m.nsInputs)
			m.nsInputs[m.nsFocus].Focus()
			return nil
		case "shift+tab", "up":
			m.nsInputs[m.nsFocus].Blur()
			m.nsFocus = (m.nsFocus - 1 + len(m.nsInputs)) % len(m.nsInputs)
			m.nsInputs[m.nsFocus].Focus()
			return nil
		case "enter":
			ns1 := strings.TrimSpace(m.nsInputs[0].Value())
			ns2 := strings.TrimSpace(m.nsInputs[1].Value())
			ns3 := strings.TrimSpace(m.nsInputs[2].Value())
			if ns1 == "" || ns2 == "" {
				m.lastErr = fmtErr("NS1 and NS2 are required")
				return nil
			}
			m.nsInputs[m.nsFocus].Blur()
			m.screen = m.prevScrnOr(screenList)
			vmID := m.current.ID
			api := m.api
			m.busy = true
			return []tea.Cmd{func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				act, err := api.UpdateNameservers(ctx, vmID, ns1, ns2, ns3)
				if err != nil {
					return errMsg{err: err}
				}
				return actionDoneMsg{action: "update-nameservers", vmID: vmID, actionID: act.ID}
			}}
		}
	}
	var cmd tea.Cmd
	m.nsInputs[m.nsFocus], cmd = m.nsInputs[m.nsFocus].Update(msg)
	return []tea.Cmd{cmd}
}

func (m Model) viewNameservers() string {
	labels := []string{"NS1 (required)", "NS2 (required)", "NS3 (optional)"}
	var rows []string
	for i, l := range labels {
		rows = append(rows, m.styles.Label.Render(l)+" "+m.nsInputs[i].View())
	}
	body := m.styles.Title.Render("Nameservers for "+m.current.Hostname) +
		"\n\n" + strings.Join(rows, "\n")
	return m.styles.Box.Width(min(m.width-2, 80)).Render(body)
}

func fmtErr(s string) error {
	return errVal(s)
}

type errVal string

func (e errVal) Error() string { return string(e) }
