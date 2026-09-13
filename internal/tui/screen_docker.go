package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateDocker(msg tea.Msg) []tea.Cmd {
	if m.dockerCreating {
		return m.updateDockerCreateForm(msg)
	}
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadDockerCmd(m.current.ID)}
		case "c":
			m.dockerCreating = true
			m.dcFocus = 0
			for i := range m.dcInputs {
				m.dcInputs[i].SetValue("")
				m.dcInputs[i].Blur()
			}
			m.dcInputs[0].Focus()
		case "j", "down":
			if m.dockerProjectIdx < len(m.dockerProjects)-1 {
				m.dockerProjectIdx++
			}
		case "k", "up":
			if m.dockerProjectIdx > 0 {
				m.dockerProjectIdx--
			}
		case "enter":
			if m.dockerProjectIdx < len(m.dockerProjects) {
				proj := m.dockerProjects[m.dockerProjectIdx]
				m.busy = true
				return []tea.Cmd{m.loadDockerDetailCmd(m.current.ID, proj.Name)}
			}
		case "s":
			if m.dockerProjectIdx < len(m.dockerProjects) {
				proj := m.dockerProjects[m.dockerProjectIdx]
				return m.dockerActionCmd("start", m.current.ID, proj.Name)
			}
		case "x":
			if m.dockerProjectIdx < len(m.dockerProjects) {
				proj := m.dockerProjects[m.dockerProjectIdx]
				return m.dockerActionCmd("stop", m.current.ID, proj.Name)
			}
		case "r":
			if m.dockerProjectIdx < len(m.dockerProjects) {
				proj := m.dockerProjects[m.dockerProjectIdx]
				return m.dockerActionCmd("restart", m.current.ID, proj.Name)
			}
		case "u":
			if m.dockerProjectIdx < len(m.dockerProjects) {
				proj := m.dockerProjects[m.dockerProjectIdx]
				return m.dockerActionCmd("update", m.current.ID, proj.Name)
			}
		case "D":
			if m.dockerProjectIdx < len(m.dockerProjects) {
				proj := m.dockerProjects[m.dockerProjectIdx]
				return m.dockerActionCmd("down", m.current.ID, proj.Name)
			}
		}
	}
	return nil
}

func (m *Model) updateDockerCreateForm(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc":
			m.dockerCreating = false
			m.dcInputs[m.dcFocus].Blur()
			return nil
		case "tab", "down":
			m.dcInputs[m.dcFocus].Blur()
			m.dcFocus = (m.dcFocus + 1) % len(m.dcInputs)
			m.dcInputs[m.dcFocus].Focus()
			return nil
		case "shift+tab", "up":
			m.dcInputs[m.dcFocus].Blur()
			m.dcFocus = (m.dcFocus - 1 + len(m.dcInputs)) % len(m.dcInputs)
			m.dcInputs[m.dcFocus].Focus()
			return nil
		case "enter":
			name := strings.TrimSpace(m.dcInputs[0].Value())
			path := strings.TrimSpace(m.dcInputs[1].Value())
			env := strings.TrimSpace(m.dcInputs[2].Value())
			if name == "" || path == "" {
				m.lastErr = fmt.Errorf("project name and compose file path are required")
				return nil
			}
			b, err := os.ReadFile(expandTilde(path))
			if err != nil {
				m.lastErr = fmt.Errorf("read compose file: %w", err)
				return nil
			}
			content := string(b)
			m.dockerCreating = false
			m.dcInputs[m.dcFocus].Blur()
			api := m.api
			vmID := m.current.ID
			m.busy = true
			return []tea.Cmd{
				mutateThen(func() tea.Msg {
					ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
					defer cancel()
					act, err := api.CreateDockerProject(ctx, vmID, name, content, env)
					if err != nil {
						return errMsg{err: err}
					}
					return actionDoneMsg{action: "docker-create", vmID: vmID, actionID: act.ID}
				},
					m.loadDockerCmd(vmID)),
			}
		}
	}
	var cmd tea.Cmd
	m.dcInputs[m.dcFocus], cmd = m.dcInputs[m.dcFocus].Update(msg)
	return []tea.Cmd{cmd}
}

func (m *Model) dockerActionCmd(action, vmID, projectName string) []tea.Cmd {
	api := m.api
	m.busy = true
	return []tea.Cmd{func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var err error
		switch action {
		case "start":
			err = api.StartDockerProject(ctx, vmID, projectName)
		case "stop":
			err = api.StopDockerProject(ctx, vmID, projectName)
		case "restart":
			err = api.RestartDockerProject(ctx, vmID, projectName)
		case "update":
			err = api.UpdateDockerProject(ctx, vmID, projectName)
		case "down":
			err = api.DownDockerProject(ctx, vmID, projectName)
		}
		if err != nil {
			return errMsg{err: err}
		}
		return actionDoneMsg{action: "docker-" + action, vmID: vmID}
	}}
}

func (m Model) viewDocker() string {
	w := min(m.width-2, 100)
	title := m.styles.Title.Render("Docker projects — " + m.current.Hostname)

	if m.dockerCreating {
		labels := []string{
			"Project name",
			"Compose file path (~ ok)",
			"Environment  (KEY=val;KEY2=val2, optional)",
		}
		var rows []string
		for i, l := range labels {
			rows = append(rows, m.styles.Label.Render(l)+" "+m.dcInputs[i].View())
		}
		return m.styles.Box.Width(w).Render(
			title + "\n\n" + m.styles.Hint.Render("─── New project (docker compose up) ───") + "\n" +
				strings.Join(rows, "\n"))
	}

	if len(m.dockerProjects) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(none — press 'c' to create, or docker may not be running on this VM)")
	}

	var rows []string
	for i, p := range m.dockerProjects {
		mark := "  "
		if i == m.dockerProjectIdx {
			mark = "→ "
		}
		svcs := fmt.Sprintf("%d svc", p.Services)
		age := ""
		if !p.CreatedAt.IsZero() {
			age = fmtAge(p.CreatedAt)
		}
		rows = append(rows, fmt.Sprintf("%s%-30s  %-8s  %-8s  %s",
			mark, p.Name, m.styles.StyleStatus(p.State), svcs, age))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

func (m *Model) updateDockerContainers(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = screenDocker
		case "j", "down":
			if m.dockerContainerIdx < len(m.dockerContainers)-1 {
				m.dockerContainerIdx++
			}
		case "k", "up":
			if m.dockerContainerIdx > 0 {
				m.dockerContainerIdx--
			}
		case "L":
			m.busy = true
			return []tea.Cmd{m.loadDockerLogsCmd(m.current.ID, m.selDockerProject.Name)}
		}
	}
	return nil
}

func (m Model) viewDockerContainers() string {
	w := min(m.width-2, 110)
	title := m.styles.Title.Render(fmt.Sprintf("Containers — %s (%s)", m.selDockerProject.Name, m.selDockerProject.State))

	if len(m.dockerContainers) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(no containers)")
	}

	var rows []string
	for i, c := range m.dockerContainers {
		mark := "  "
		if i == m.dockerContainerIdx {
			mark = "→ "
		}
		ports := strings.Join(c.Ports, ", ")
		if ports == "" {
			ports = "—"
		}
		rows = append(rows, fmt.Sprintf("%s%-25s  %-30s  %-10s  %s",
			mark, c.Name, truncate(c.Image, 30), m.styles.StyleStatus(c.State), ports))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

func (m *Model) updateDockerLogs(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = screenDockerContainers
			return nil
		}
	}
	var cmd tea.Cmd
	m.dockerLogsVP, cmd = m.dockerLogsVP.Update(msg)
	return []tea.Cmd{cmd}
}

func (m Model) viewDockerLogs() string {
	w := min(m.width-2, 120)
	title := m.styles.Title.Render("Logs — " + m.selDockerProject.Name)
	return m.styles.Box.Width(w).Render(title + "\n\n" + m.dockerLogsVP.View())
}

// fmtAge returns a human-readable duration since t.
func fmtAge(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
