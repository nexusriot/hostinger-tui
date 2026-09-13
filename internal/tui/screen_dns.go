package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateDNS(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = screenDomains
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadDNSCmd(m.dnsDomain)}
		case "j", "down":
			if m.dnsIdx < len(m.dnsRecords)-1 {
				m.dnsIdx++
			}
		case "k", "up":
			if m.dnsIdx > 0 {
				m.dnsIdx--
			}
		case "d":
			if m.dnsIdx < len(m.dnsRecords) {
				r := m.dnsRecords[m.dnsIdx]
				m.gotoConfirm(confirmDeleteDNSRecord,
					fmt.Sprintf("Delete all %s records for %q in %s?", r.Type, r.Name, m.dnsDomain))
			}
		case "x":
			m.gotoConfirm(confirmResetDNS,
				"Reset the DNS zone for "+m.dnsDomain+" to Hostinger defaults? Custom records will be lost.")
		case "s":
			m.busy = true
			return []tea.Cmd{m.loadDNSSnapshotsCmd(m.dnsDomain)}
		}
	}
	return nil
}

func (m Model) viewDNS() string {
	w := min(m.width-2, 110)
	title := m.styles.Title.Render("DNS — " + m.dnsDomain)
	if len(m.dnsRecords) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(no records)")
	}
	header := fmt.Sprintf("  %-6s  %-22s  %-7s  %s", "TYPE", "NAME", "TTL", "CONTENT")
	rows := []string{m.styles.Hint.Render(header), strings.Repeat("─", 74)}
	for i, r := range m.dnsRecords {
		mark := "  "
		if i == m.dnsIdx {
			mark = "→ "
		}
		vals := make([]string, 0, len(r.Records))
		for _, v := range r.Records {
			s := v.Content
			if v.IsDisabled {
				s += " (disabled)"
			}
			vals = append(vals, s)
		}
		content := strings.Join(vals, ", ")
		if len(content) > 38 {
			content = content[:38] + "…"
		}
		rows = append(rows, fmt.Sprintf("%s%-6s  %-22s  %-7d  %s",
			mark, r.Type, truncate(r.Name, 22), r.TTL, content))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

func (m *Model) updateDNSSnapshots(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = screenDNS
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadDNSSnapshotsCmd(m.dnsDomain)}
		case "j", "down":
			if m.dnsSnapIdx < len(m.dnsSnaps)-1 {
				m.dnsSnapIdx++
			}
		case "k", "up":
			if m.dnsSnapIdx > 0 {
				m.dnsSnapIdx--
			}
		case "r":
			if m.dnsSnapIdx < len(m.dnsSnaps) {
				s := m.dnsSnaps[m.dnsSnapIdx]
				m.gotoConfirm(confirmRestoreDNSSnapshot,
					fmt.Sprintf("Restore DNS snapshot %d from %s? Current records will be replaced.",
						s.ID, s.CreatedAt.Format("2006-01-02 15:04")))
			}
		}
	}
	return nil
}

func (m Model) viewDNSSnapshots() string {
	w := min(m.width-2, 100)
	title := m.styles.Title.Render("DNS snapshots — " + m.dnsDomain)
	if len(m.dnsSnaps) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(no snapshots)")
	}
	var rows []string
	for i, s := range m.dnsSnaps {
		mark := "  "
		if i == m.dnsSnapIdx {
			mark = "→ "
		}
		ts := "-"
		if !s.CreatedAt.IsZero() {
			ts = s.CreatedAt.Format("2006-01-02 15:04")
		}
		rows = append(rows, fmt.Sprintf("%sid=%-8d  %-18s  %s",
			mark, s.ID, ts, s.Reason))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}
