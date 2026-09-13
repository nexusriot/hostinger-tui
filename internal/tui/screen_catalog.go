package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nexusriot/hostinger-tui/internal/hostinger"
)

func (m *Model) updateCatalog(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.loadCatalogCmd()}
		case "j", "down":
			if m.catalogIdx < len(m.catalog)-1 {
				m.catalogIdx++
			}
		case "k", "up":
			if m.catalogIdx > 0 {
				m.catalogIdx--
			}
		case "enter":
			return m.startPurchase()
		}
	}
	return nil
}

// startPurchase kicks off the purchase wizard for the highlighted catalog item:
// price → template → data center → password → confirm.
func (m *Model) startPurchase() []tea.Cmd {
	if m.catalogIdx >= len(m.catalog) {
		return nil
	}
	item := m.catalog[m.catalogIdx]
	if len(item.Prices) == 0 {
		m.lastErr = fmt.Errorf("no purchasable price for %s", item.Name)
		return nil
	}
	if !m.templatesLoaded || len(m.dcByID) == 0 {
		m.lastErr = fmt.Errorf("templates / data centers not loaded yet — try again in a moment")
		return nil
	}
	m.purchaseItem = item
	m.setupVMID = "" // purchase, not setup
	m.purchaseSetup = hostinger.VMSetup{}
	m.pickerPurpose = pickPurchasePrice
	m.populatePricePicker(item)
	m.templatePicker.Title = "Select billing period — " + item.Name
	m.templatePicker.ResetSelected()
	m.prevScrn = screenCatalog
	m.screen = screenTemplatePicker
	return nil
}

func (m Model) viewCatalog() string {
	w := min(m.width-2, 110)
	title := m.styles.Title.Render("Catalog — purchasable plans") +
		m.styles.Hint.Render("  (enter to purchase)")
	if len(m.catalog) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(no catalog items)")
	}
	header := fmt.Sprintf("  %-34s  %-10s  %s", "NAME", "CATEGORY", "FROM")
	sep := strings.Repeat("─", 70)
	rows := []string{m.styles.Hint.Render(header), sep}
	for i, c := range m.catalog {
		mark := "  "
		if i == m.catalogIdx {
			mark = "→ "
		}
		from := "-"
		if len(c.Prices) > 0 {
			cheapest := c.Prices[0]
			for _, p := range c.Prices {
				if p.Price < cheapest.Price {
					cheapest = p
				}
			}
			from = formatCents(cheapest.Price, cheapest.Currency)
		}
		rows = append(rows, fmt.Sprintf("%s%-34s  %-10s  %s",
			mark, truncate(c.Name, 34), c.Category, from))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}
