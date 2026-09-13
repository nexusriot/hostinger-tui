package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) updateBilling(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadBillingCmd()}
		case "tab":
			m.billingTab = 1 - m.billingTab // toggle 0↔1
			m.billingIdx = 0
		case "j", "down":
			max := m.billingListLen() - 1
			if m.billingIdx < max {
				m.billingIdx++
			}
		case "k", "up":
			if m.billingIdx > 0 {
				m.billingIdx--
			}
		case "r":
			if m.billingTab == 0 && m.billingIdx < len(m.subscriptions) {
				sub := m.subscriptions[m.billingIdx]
				api := m.api
				m.busy = true
				return []tea.Cmd{mutateThen(func() tea.Msg {
					ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					defer cancel()
					var err error
					if sub.IsAutoRenewed {
						err = api.DisableAutoRenewal(ctx, sub.ID)
					} else {
						err = api.EnableAutoRenewal(ctx, sub.ID)
					}
					if err != nil {
						return errMsg{err: err}
					}
					action := "enabled"
					if sub.IsAutoRenewed {
						action = "disabled"
					}
					return statusMsg("auto-renewal " + action + " for " + sub.Name)
				}, m.loadBillingCmd())}
			}
		case "m":
			if m.billingTab == 1 && m.billingIdx < len(m.paymentMethods) {
				pm := m.paymentMethods[m.billingIdx]
				if !pm.IsDefault {
					m.gotoConfirm(confirmDefaultPayment,
						fmt.Sprintf("Make %q (%s) the default payment method?", pm.Name, pm.Identifier))
				}
			}
		case "D":
			if m.billingTab == 1 && m.billingIdx < len(m.paymentMethods) {
				pm := m.paymentMethods[m.billingIdx]
				m.gotoConfirm(confirmDeletePayment,
					fmt.Sprintf("Delete payment method %q (%s)?", pm.Name, pm.Identifier))
			}
		}
	}
	return nil
}

func (m Model) billingListLen() int {
	if m.billingTab == 0 {
		return len(m.subscriptions)
	}
	return len(m.paymentMethods)
}

func (m Model) viewBilling() string {
	w := min(m.width-2, 110)

	tabSubs := "Subscriptions"
	tabPay := "Payment methods"
	if m.billingTab == 0 {
		tabSubs = "[" + tabSubs + "]"
	} else {
		tabPay = "[" + tabPay + "]"
	}
	title := m.styles.Title.Render("Billing") + "  " +
		m.styles.Hint.Render(tabSubs+"  "+tabPay)

	if m.billingTab == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n" + m.viewSubscriptions())
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + m.viewPaymentMethods())
}

func (m Model) viewSubscriptions() string {
	if len(m.subscriptions) == 0 {
		return "(no subscriptions)"
	}
	header := fmt.Sprintf("  %-30s  %-10s  %-8s  %-12s  %s",
		"NAME", "STATUS", "PRICE", "NEXT BILL", "AUTO-RENEW")
	sep := strings.Repeat("─", 80)
	rows := []string{m.styles.Hint.Render(header), sep}
	for i, s := range m.subscriptions {
		mark := "  "
		if i == m.billingIdx {
			mark = "→ "
		}
		price := formatCents(s.RenewalPrice, s.CurrencyCode)
		nextBill := "-"
		if !s.NextBillingAt.IsZero() {
			nextBill = s.NextBillingAt.Format("2006-01-02")
		}
		autoR := "no"
		if s.IsAutoRenewed {
			autoR = m.styles.StatusRunning.Render("yes")
		}
		status := s.Status
		switch s.Status {
		case "active":
			status = m.styles.StatusRunning.Render(s.Status)
		case "expired", "suspended":
			status = m.styles.StatusStopped.Render(s.Status)
		}
		rows = append(rows, fmt.Sprintf("%s%-30s  %-10s  %-8s  %-12s  %s",
			mark, truncate(s.Name, 30), status, price, nextBill, autoR))
	}
	return strings.Join(rows, "\n")
}

func (m Model) viewPaymentMethods() string {
	if len(m.paymentMethods) == 0 {
		return "(no payment methods)"
	}
	header := fmt.Sprintf("  %-6s  %-20s  %-16s  %-14s  %s",
		"ID", "NAME", "IDENTIFIER", "TYPE", "FLAGS")
	sep := strings.Repeat("─", 80)
	rows := []string{m.styles.Hint.Render(header), sep}
	for i, pm := range m.paymentMethods {
		mark := "  "
		if i == m.billingIdx {
			mark = "→ "
		}
		flags := []string{}
		if pm.IsDefault {
			flags = append(flags, "default")
		}
		if pm.IsExpired {
			flags = append(flags, m.styles.StatusStopped.Render("expired"))
		}
		if pm.IsSuspended {
			flags = append(flags, m.styles.StatusStopped.Render("suspended"))
		}
		rows = append(rows, fmt.Sprintf("%s%-6d  %-20s  %-16s  %-14s  %s",
			mark, pm.ID, truncate(pm.Name, 20), pm.Identifier, pm.PaymentMethod,
			strings.Join(flags, " ")))
	}
	return strings.Join(rows, "\n")
}

// formatCents formats an integer cent value as a currency string.
func formatCents(cents int, currency string) string {
	if cents == 0 {
		return "-"
	}
	dollars := cents / 100
	cent := cents % 100
	if currency == "" {
		currency = "USD"
	}
	return fmt.Sprintf("%s %d.%02d", currency, dollars, cent)
}

// truncate cuts s to at most n runes.
func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}
