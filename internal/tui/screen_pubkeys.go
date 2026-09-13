package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updatePubKeys(msg tea.Msg) []tea.Cmd {
	if m.addingPK {
		return m.updatePKForm(msg)
	}
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadPubKeysCmd()}
		case "j", "down":
			if m.pubKeyIdx < len(m.pubKeys)-1 {
				m.pubKeyIdx++
			}
		case "k", "up":
			if m.pubKeyIdx > 0 {
				m.pubKeyIdx--
			}
		case "n":
			// Two-step: ask for name via screenInput, then key content inline.
			m.gotoInput(inpPubKeyName, "Key label", "e.g. laptop", false)
		case "d":
			if m.pubKeyIdx < len(m.pubKeys) {
				k := m.pubKeys[m.pubKeyIdx]
				m.gotoConfirm(confirmDeletePubKey,
					fmt.Sprintf("Delete public key %q (id=%d)?", k.Name, k.ID))
			}
		case "A":
			if m.pubKeyIdx < len(m.pubKeys) && m.current.ID != "" {
				k := m.pubKeys[m.pubKeyIdx]
				api := m.api
				vmID := m.current.ID
				m.busy = true
				return []tea.Cmd{func() tea.Msg {
					ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					act, err := api.AttachPublicKeys(ctx, vmID, []int{k.ID})
					if err != nil {
						return errMsg{err: err}
					}
					return actionDoneMsg{action: "attach-pubkey", vmID: vmID, actionID: act.ID}
				}}
			}
		}
	}
	return nil
}

// updatePKForm handles the inline key-content entry (second step).
func (m *Model) updatePKForm(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc":
			m.addingPK = false
			m.pkInputs[m.pkFocus].Blur()
			return nil
		case "tab", "down":
			m.pkInputs[m.pkFocus].Blur()
			m.pkFocus = (m.pkFocus + 1) % len(m.pkInputs)
			m.pkInputs[m.pkFocus].Focus()
			return nil
		case "shift+tab", "up":
			m.pkInputs[m.pkFocus].Blur()
			m.pkFocus = (m.pkFocus - 1 + len(m.pkInputs)) % len(m.pkInputs)
			m.pkInputs[m.pkFocus].Focus()
			return nil
		case "enter":
			name := strings.TrimSpace(m.pkInputs[0].Value())
			key := strings.TrimSpace(m.pkInputs[1].Value())
			if name == "" || key == "" {
				m.lastErr = fmt.Errorf("both name and key content are required")
				return nil
			}
			m.addingPK = false
			m.pkInputs[m.pkFocus].Blur()
			api := m.api
			m.busy = true
			return []tea.Cmd{
				mutateThen(func() tea.Msg {
					ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					defer cancel()
					if _, err := api.CreatePublicKey(ctx, name, key); err != nil {
						return errMsg{err: err}
					}
					return statusMsg("public key added: " + name)
				},
					m.loadPubKeysCmd()),
			}
		}
	}
	var cmd tea.Cmd
	m.pkInputs[m.pkFocus], cmd = m.pkInputs[m.pkFocus].Update(msg)
	return []tea.Cmd{cmd}
}

func (m Model) viewPubKeys() string {
	w := min(m.width-2, 100)
	vmHint := ""
	if m.current.ID != "" {
		vmHint = m.styles.Hint.Render("  (A to attach selected to " + m.current.Hostname + ")")
	}
	title := m.styles.Title.Render("Public SSH keys") + vmHint

	if m.addingPK {
		labels := []string{"Label", "Public key (ssh-ed25519 AAAA… or ssh-rsa AAAA…)"}
		var rows []string
		for i, l := range labels {
			rows = append(rows, m.styles.Label.Render(l)+" "+m.pkInputs[i].View())
		}
		return m.styles.Box.Width(w).Render(
			title + "\n\n" + m.styles.Hint.Render("─── Add key ───") + "\n" +
				strings.Join(rows, "\n"))
	}

	if len(m.pubKeys) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(none — press 'n' to add)")
	}
	var rows []string
	for i, k := range m.pubKeys {
		mark := "  "
		if i == m.pubKeyIdx {
			mark = "→ "
		}
		// Truncate the key for display.
		keyPreview := k.Key
		if len(keyPreview) > 48 {
			keyPreview = keyPreview[:48] + "…"
		}
		rows = append(rows, fmt.Sprintf("%sid=%-6d  %-20s  %s",
			mark, k.ID, k.Name, keyPreview))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}
