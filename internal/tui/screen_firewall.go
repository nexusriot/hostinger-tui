package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateFirewall(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadFirewallsCmd()}
		case "j", "down":
			if m.firewallIdx < len(m.firewalls)-1 {
				m.firewallIdx++
			}
		case "k", "up":
			if m.firewallIdx > 0 {
				m.firewallIdx--
			}
		case "enter":
			if m.firewallIdx < len(m.firewalls) {
				m.selFirewall = m.firewalls[m.firewallIdx]
				m.firewallRuleIdx = 0
				m.addingFWRule = false
				m.prevScrn = m.screen
				m.screen = screenFirewallRules
				m.busy = true
				return []tea.Cmd{m.loadFirewallDetailCmd(m.selFirewall.ID)}
			}
		case "n":
			m.gotoInput(inpFirewallName, "New firewall group name", "e.g. web-servers", false)
		case "D":
			if m.firewallIdx < len(m.firewalls) {
				m.selFirewall = m.firewalls[m.firewallIdx]
				m.gotoConfirm(confirmDeleteFirewall,
					fmt.Sprintf("Delete firewall group %q (id=%d)?", m.selFirewall.Name, m.selFirewall.ID))
			}
		}
	}
	return nil
}

func (m Model) viewFirewall() string {
	w := min(m.width-2, 100)
	title := m.styles.Title.Render("Firewall groups")
	if len(m.firewalls) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(none — press 'n' to create)")
	}
	var rows []string
	for i, g := range m.firewalls {
		mark := "  "
		if i == m.firewallIdx {
			mark = "→ "
		}
		synced := "not synced"
		if g.IsSynced {
			synced = m.styles.StatusRunning.Render("synced")
		}
		rows = append(rows, fmt.Sprintf("%s%-30s  %d rules  %s",
			mark, g.Name, len(g.Rules), synced))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

func (m *Model) updateFirewallRules(msg tea.Msg) []tea.Cmd {
	if m.addingFWRule {
		return m.updateFWRuleForm(msg)
	}
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = screenFirewall
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadFirewallDetailCmd(m.selFirewall.ID)}
		case "j", "down":
			if m.firewallRuleIdx < len(m.selFirewall.Rules)-1 {
				m.firewallRuleIdx++
			}
		case "k", "up":
			if m.firewallRuleIdx > 0 {
				m.firewallRuleIdx--
			}
		case "n":
			m.addingFWRule = true
			m.fwRuleFocus = 0
			for i := range m.fwRuleInputs {
				m.fwRuleInputs[i].SetValue("")
				m.fwRuleInputs[i].Blur()
			}
			m.fwRuleInputs[0].Focus()
		case "d":
			if m.firewallRuleIdx < len(m.selFirewall.Rules) {
				r := m.selFirewall.Rules[m.firewallRuleIdx]
				m.gotoConfirm(confirmDeleteFirewallRule,
					fmt.Sprintf("Delete rule: %s %s from %s?", r.Protocol, r.Port, r.Source))
			}
		case "a":
			m.gotoConfirm(confirmAttachFirewall,
				fmt.Sprintf("Attach firewall %q to %s?", m.selFirewall.Name, m.current.Hostname))
		case "x":
			m.gotoConfirm(confirmDetachFirewall,
				fmt.Sprintf("Detach firewall %q from %s?", m.selFirewall.Name, m.current.Hostname))
		case "D":
			m.gotoConfirm(confirmDeleteFirewall,
				fmt.Sprintf("Delete entire firewall group %q?", m.selFirewall.Name))
		}
	}
	return nil
}

func (m *Model) updateFWRuleForm(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc":
			m.addingFWRule = false
			m.fwRuleInputs[m.fwRuleFocus].Blur()
			return nil
		case "tab", "down":
			m.fwRuleInputs[m.fwRuleFocus].Blur()
			m.fwRuleFocus = (m.fwRuleFocus + 1) % len(m.fwRuleInputs)
			m.fwRuleInputs[m.fwRuleFocus].Focus()
			return nil
		case "shift+tab", "up":
			m.fwRuleInputs[m.fwRuleFocus].Blur()
			m.fwRuleFocus = (m.fwRuleFocus - 1 + len(m.fwRuleInputs)) % len(m.fwRuleInputs)
			m.fwRuleInputs[m.fwRuleFocus].Focus()
			return nil
		case "enter":
			protocol := orDefault(strings.TrimSpace(m.fwRuleInputs[0].Value()), "tcp")
			port := orDefault(strings.TrimSpace(m.fwRuleInputs[1].Value()), "any")
			source := orDefault(strings.TrimSpace(m.fwRuleInputs[2].Value()), "anywhere")
			detail := strings.TrimSpace(m.fwRuleInputs[3].Value())
			m.addingFWRule = false
			m.fwRuleInputs[m.fwRuleFocus].Blur()
			fwID := m.selFirewall.ID
			api := m.api
			m.busy = true
			return []tea.Cmd{
				func() tea.Msg {
					ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					defer cancel()
					if _, err := api.CreateFirewallRule(ctx, fwID, protocol, port, source, detail); err != nil {
						return errMsg{err: err}
					}
					return statusMsg("rule added")
				},
				m.loadFirewallDetailCmd(fwID),
			}
		}
	}
	var cmd tea.Cmd
	m.fwRuleInputs[m.fwRuleFocus], cmd = m.fwRuleInputs[m.fwRuleFocus].Update(msg)
	return []tea.Cmd{cmd}
}

func (m Model) viewFirewallRules() string {
	w := min(m.width-2, 110)
	title := m.styles.Title.Render(
		fmt.Sprintf("Firewall: %s (id=%d)", m.selFirewall.Name, m.selFirewall.ID))

	if m.addingFWRule {
		labels := []string{
			"Protocol  (tcp / udp / icmp)",
			"Port      (22 / 80-443 / any)",
			"Source    (anywhere / ipv4 / ipv6)",
			"Source detail  (CIDR, leave blank for anywhere)",
		}
		var rows []string
		for i, l := range labels {
			rows = append(rows, m.styles.Label.Render(l)+" "+m.fwRuleInputs[i].View())
		}
		return m.styles.Box.Width(w).Render(
			title + "\n\n" + m.styles.Hint.Render("─── Add rule ───") + "\n" +
				strings.Join(rows, "\n"))
	}

	if len(m.selFirewall.Rules) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(no rules — press 'n' to add)")
	}
	header := fmt.Sprintf("  %-6s  %-8s  %-10s  %-12s  %s",
		"ACTION", "PROTO", "PORT", "SOURCE", "DETAIL")
	sep := strings.Repeat("─", 62)
	rows := []string{m.styles.Hint.Render(header), sep}
	for i, r := range m.selFirewall.Rules {
		mark := "  "
		if i == m.firewallRuleIdx {
			mark = "→ "
		}
		rows = append(rows, fmt.Sprintf("%s%-6s  %-8s  %-10s  %-12s  %s",
			mark, r.Action, r.Protocol, r.Port, r.Source, r.SourceDetail))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
