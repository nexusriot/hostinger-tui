package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updatePostInstall(msg tea.Msg) []tea.Cmd {
	if m.piEditing {
		return m.updatePIForm(msg)
	}
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadPostInstallCmd()}
		case "j", "down":
			if m.postInstallIdx < len(m.postInstall)-1 {
				m.postInstallIdx++
			}
		case "k", "up":
			if m.postInstallIdx > 0 {
				m.postInstallIdx--
			}
		case "n":
			m.openPIForm(0)
		case "e":
			if m.postInstallIdx < len(m.postInstall) {
				m.openPIForm(m.postInstall[m.postInstallIdx].ID)
			}
		case "d":
			if m.postInstallIdx < len(m.postInstall) {
				s := m.postInstall[m.postInstallIdx]
				m.gotoConfirm(confirmDeletePostInstall,
					fmt.Sprintf("Delete post-install script %q (id=%d)?", s.Name, s.ID))
			}
		}
	}
	return nil
}

func (m *Model) openPIForm(editID int) {
	m.piEditing = true
	m.piEditID = editID
	m.piFocus = 0
	for i := range m.piInputs {
		m.piInputs[i].SetValue("")
		m.piInputs[i].Blur()
	}
	if editID > 0 {
		for _, s := range m.postInstall {
			if s.ID == editID {
				m.piInputs[0].SetValue(s.Name)
				break
			}
		}
	}
	m.piInputs[0].Focus()
}

func (m *Model) updatePIForm(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc":
			m.piEditing = false
			m.piInputs[m.piFocus].Blur()
			return nil
		case "tab", "down":
			m.piInputs[m.piFocus].Blur()
			m.piFocus = (m.piFocus + 1) % len(m.piInputs)
			m.piInputs[m.piFocus].Focus()
			return nil
		case "shift+tab", "up":
			m.piInputs[m.piFocus].Blur()
			m.piFocus = (m.piFocus - 1 + len(m.piInputs)) % len(m.piInputs)
			m.piInputs[m.piFocus].Focus()
			return nil
		case "enter":
			name := strings.TrimSpace(m.piInputs[0].Value())
			path := strings.TrimSpace(m.piInputs[1].Value())
			if name == "" {
				m.lastErr = fmt.Errorf("script name is required")
				return nil
			}
			editID := m.piEditID
			content := ""
			if path != "" {
				b, err := os.ReadFile(expandTilde(path))
				if err != nil {
					m.lastErr = fmt.Errorf("read script file: %w", err)
					return nil
				}
				content = string(b)
			} else if editID > 0 {
				// keep existing content when editing without a new file
				for _, s := range m.postInstall {
					if s.ID == editID {
						content = s.Content
					}
				}
			} else {
				m.lastErr = fmt.Errorf("a script file path is required for a new script")
				return nil
			}
			m.piEditing = false
			m.piInputs[m.piFocus].Blur()
			api := m.api
			m.busy = true
			return []tea.Cmd{
				mutateThen(func() tea.Msg {
					ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					defer cancel()
					var err error
					if editID > 0 {
						_, err = api.UpdatePostInstallScript(ctx, editID, name, content)
					} else {
						_, err = api.CreatePostInstallScript(ctx, name, content)
					}
					if err != nil {
						return errMsg{err: err}
					}
					return statusMsg("post-install script saved: " + name)
				},
					m.loadPostInstallCmd()),
			}
		}
	}
	var cmd tea.Cmd
	m.piInputs[m.piFocus], cmd = m.piInputs[m.piFocus].Update(msg)
	return []tea.Cmd{cmd}
}

func (m Model) viewPostInstall() string {
	w := min(m.width-2, 110)
	title := m.styles.Title.Render("Post-install scripts")

	if m.piEditing {
		verb := "New"
		if m.piEditID > 0 {
			verb = "Edit"
		}
		labels := []string{"Name", "Script file path (~ ok; blank keeps content when editing)"}
		var rows []string
		for i, l := range labels {
			rows = append(rows, m.styles.Label.Render(l)+" "+m.piInputs[i].View())
		}
		return m.styles.Box.Width(w).Render(
			title + "\n\n" + m.styles.Hint.Render("─── "+verb+" script ───") + "\n" +
				strings.Join(rows, "\n"))
	}

	if len(m.postInstall) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(none — press 'n' to add)")
	}
	var rows []string
	for i, s := range m.postInstall {
		mark := "  "
		if i == m.postInstallIdx {
			mark = "→ "
		}
		ts := ""
		if !s.CreatedAt.IsZero() {
			ts = s.CreatedAt.Format("2006-01-02")
		}
		preview := strings.ReplaceAll(s.Content, "\n", " ")
		if len(preview) > 40 {
			preview = preview[:40] + "…"
		}
		rows = append(rows, fmt.Sprintf("%sid=%-6d  %-24s  %-10s  %s",
			mark, s.ID, truncate(s.Name, 24), ts, preview))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

// expandTilde expands a leading ~ to the user's home directory.
func expandTilde(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}
