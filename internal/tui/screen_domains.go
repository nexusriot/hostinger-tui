package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateDomains(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.availability = nil
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			m.availability = nil
			return []tea.Cmd{m.loadDomainsCmd()}
		case "j", "down":
			if m.domainIdx < len(m.domains)-1 {
				m.domainIdx++
			}
		case "k", "up":
			if m.domainIdx > 0 {
				m.domainIdx--
			}
		case "enter":
			if m.domainIdx < len(m.domains) {
				m.busy = true
				return []tea.Cmd{m.loadDomainDetailCmd(m.domains[m.domainIdx].Domain)}
			}
		case "z":
			if m.domainIdx < len(m.domains) {
				m.busy = true
				return []tea.Cmd{m.loadDNSCmd(m.domains[m.domainIdx].Domain)}
			}
		case "c":
			m.gotoInput(inpDomainAvailability, "Domain to check (name only, no TLD)", "mydomain", false)
		}
	}
	return nil
}

func (m Model) viewDomains() string {
	w := min(m.width-2, 110)
	title := m.styles.Title.Render("Domains")
	if len(m.domains) == 0 && len(m.availability) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(no domains)")
	}
	var rows []string
	if len(m.domains) > 0 {
		header := fmt.Sprintf("  %-30s  %-18s  %-12s  %s", "DOMAIN", "STATUS", "TYPE", "EXPIRES")
		rows = append(rows, m.styles.Hint.Render(header), strings.Repeat("─", 76))
		for i, d := range m.domains {
			mark := "  "
			if i == m.domainIdx {
				mark = "→ "
			}
			exp := "-"
			if !d.ExpiresAt.IsZero() {
				exp = d.ExpiresAt.Format("2006-01-02")
			}
			rows = append(rows, fmt.Sprintf("%s%-30s  %-18s  %-12s  %s",
				mark, truncate(d.Domain, 30), m.styles.StyleStatus(d.Status), d.Type, exp))
		}
	}
	if len(m.availability) > 0 {
		rows = append(rows, "", m.styles.Hint.Render("─── availability ───"))
		for _, a := range m.availability {
			state := m.styles.StatusStopped.Render("taken")
			if a.IsAvailable {
				state = m.styles.StatusRunning.Render("available")
			}
			alt := ""
			if a.IsAlternative {
				alt = m.styles.Hint.Render("  (alt)")
			}
			rows = append(rows, fmt.Sprintf("  %-30s  %s%s", a.Domain, state, alt))
		}
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

func (m *Model) updateDomainDetail(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		d := m.domainDetail
		switch km.String() {
		case "esc", "backspace":
			m.screen = screenDomains
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadDomainDetailCmd(d.Domain)}
		case "z":
			m.busy = true
			return []tea.Cmd{m.loadDNSCmd(d.Domain)}
		case "l":
			if !d.IsLockable {
				m.lastErr = fmt.Errorf("domain is not lockable")
				return nil
			}
			api := m.api
			lock := !d.IsLocked
			m.busy = true
			return []tea.Cmd{mutateThen(func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				var err error
				if lock {
					err = api.EnableDomainLock(ctx, d.Domain)
				} else {
					err = api.DisableDomainLock(ctx, d.Domain)
				}
				if err != nil {
					return errMsg{err: err}
				}
				return statusMsg("domain lock updated")
			}, m.loadDomainDetailCmd(d.Domain))}
		case "p":
			if !d.IsPrivacyAllowed {
				m.lastErr = fmt.Errorf("privacy protection not available for this domain")
				return nil
			}
			api := m.api
			enable := !d.IsPrivacyProtected
			m.busy = true
			return []tea.Cmd{mutateThen(func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				var err error
				if enable {
					err = api.EnableDomainPrivacy(ctx, d.Domain)
				} else {
					err = api.DisableDomainPrivacy(ctx, d.Domain)
				}
				if err != nil {
					return errMsg{err: err}
				}
				return statusMsg("privacy protection updated")
			}, m.loadDomainDetailCmd(d.Domain))}
		}
	}
	return nil
}

func (m Model) viewDomainDetail() string {
	w := min(m.width-2, 100)
	d := m.domainDetail
	yn := func(b bool) string {
		if b {
			return m.styles.StatusRunning.Render("yes")
		}
		return m.styles.StatusStopped.Render("no")
	}
	rows := []string{
		m.styles.Label.Render("Domain") + " " + m.styles.Value.Render(d.Domain),
		m.styles.Label.Render("Status") + " " + m.styles.StyleStatus(d.Status),
		m.styles.Label.Render("Locked") + " " + yn(d.IsLocked) + m.styles.Hint.Render(lockableHint(d.IsLockable)),
		m.styles.Label.Render("Privacy") + " " + yn(d.IsPrivacyProtected) + m.styles.Hint.Render(lockableHintP(d.IsPrivacyAllowed)),
		m.styles.Label.Render("NS1") + " " + m.styles.Value.Render(orDash(d.NS1)),
		m.styles.Label.Render("NS2") + " " + m.styles.Value.Render(orDash(d.NS2)),
	}
	title := m.styles.Title.Render("Domain: " + d.Domain)
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

func lockableHint(lockable bool) string {
	if !lockable {
		return "  (not lockable)"
	}
	return "  (l to toggle)"
}

func lockableHintP(allowed bool) string {
	if !allowed {
		return "  (not available)"
	}
	return "  (p to toggle)"
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
