package tui

import (
	"testing"

	"github.com/nexusriot/hostinger-tui/internal/config"
	"github.com/nexusriot/hostinger-tui/internal/hostinger"
)

// TestView_AllScreens renders every screen with an empty model to guard against
// nil-deref / format panics introduced by new screens.
func TestView_AllScreens(t *testing.T) {
	api := hostinger.NewClient(hostinger.Config{BaseURL: "http://localhost", Token: "x"})
	m := NewModel(api, Options{Cfg: config.AppConfig{}})
	m.width, m.height = 120, 40

	for s := screenList; s <= screenDNSSnapshots; s++ {
		m.screen = s
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("View() panicked on screen %d: %v", s, r)
				}
			}()
			_ = m.View()
		}()
	}
}

// TestView_PopulatedScreens renders the data-bearing screens with a row present
// so the table/format paths are exercised.
func TestView_PopulatedScreens(t *testing.T) {
	api := hostinger.NewClient(hostinger.Config{BaseURL: "http://localhost", Token: "x"})
	m := NewModel(api, Options{Cfg: config.AppConfig{}})
	m.width, m.height = 120, 40
	m.current = hostinger.VM{ID: "1", Hostname: "host"}

	m.postInstall = []hostinger.PostInstallScript{{ID: 1, Name: "s", Content: "echo hi"}}
	m.monarx = hostinger.MonarxStatus{Installed: true, ScannedFiles: 10, Malicious: 1}
	m.catalog = []hostinger.CatalogItem{{ID: "i", Name: "KVM 2", Category: "VPS",
		Prices: []hostinger.CatalogPrice{{ID: "p", Price: 499, Currency: "USD"}}}}
	m.domains = []hostinger.Domain{{ID: 1, Domain: "x.tld", Status: "active", Type: "domain"}}
	m.domainDetail = hostinger.DomainDetail{Domain: "x.tld", Status: "active", IsLockable: true}
	m.availability = []hostinger.DomainAvailability{{Domain: "x.com", IsAvailable: true}}
	m.dnsDomain = "x.tld"
	m.dnsRecords = []hostinger.DNSRecord{{Name: "@", Type: "A", TTL: 300,
		Records: []hostinger.DNSRecordValue{{Content: "1.2.3.4"}}}}
	m.dnsSnaps = []hostinger.DNSSnapshot{{ID: 1, Reason: "edit"}}
	m.metrics = hostinger.Metrics{CPUPercent: 42,
		CPUSeries: []hostinger.MetricPoint{{V: 1}, {V: 2}, {V: 3}}}

	screens := []screen{
		screenPostInstall, screenMonarx, screenCatalog, screenDomains,
		screenDomainDetail, screenDNS, screenDNSSnapshots, screenMetrics,
	}
	for _, s := range screens {
		m.screen = s
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("View() panicked on populated screen %d: %v", s, r)
				}
			}()
			_ = m.View()
		}()
	}
}
