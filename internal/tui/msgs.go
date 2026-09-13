package tui

import (
	"time"

	"github.com/nexusriot/hostinger-tui/internal/hostinger"
)

type errMsg struct{ err error }

type vmsMsg struct{ vms []hostinger.VM }

type vmDetailMsg struct{ vm hostinger.VM }

type snapshotMsg struct {
	vmID    string
	snap    hostinger.Snapshot
	missing bool // true when no snapshot exists
}

type backupsMsg struct {
	vmID string
	list []hostinger.Backup
}

type metricsMsg struct {
	vmID string
	m    hostinger.Metrics
}

type actionDoneMsg struct {
	action   string
	vmID     string
	actionID int // >0 → start polling this action
}

type actionPollMsg struct {
	action hostinger.ActionRecord
	err    error
}

type dockerProjectsMsg struct {
	vmID string
	list []hostinger.DockerProject
}

type dockerDetailMsg struct {
	project    hostinger.DockerProject
	containers []hostinger.DockerContainer
}

type dockerLogsMsg struct {
	project string
	lines   []string
}

// tickMsg carries the generation of the ticker that produced it. Ticks from a
// superseded generation are dropped, so toggling auto-refresh off and on can
// never leave two self-rearming tickers running.
type tickMsg struct {
	t   time.Time
	gen int
}

type statusMsg string

type templatesMsg struct{ list []hostinger.Template }

type dataCentersMsg struct{ list []hostinger.DataCenter }

type actionsMsg struct {
	vmID string
	list []hostinger.ActionRecord
}

type firewallsMsg struct{ list []hostinger.FirewallGroup }

type firewallDetailMsg struct{ fw hostinger.FirewallGroup }

type pubKeysMsg struct{ list []hostinger.PublicKey }

type billingMsg struct {
	subs    []hostinger.Subscription
	methods []hostinger.PaymentMethod
}

type postInstallMsg struct{ list []hostinger.PostInstallScript }

type monarxMsg struct {
	vmID   string
	status hostinger.MonarxStatus
}

type catalogMsg struct{ list []hostinger.CatalogItem }

type domainsMsg struct{ list []hostinger.Domain }

type domainDetailMsg struct{ detail hostinger.DomainDetail }

type availabilityMsg struct {
	list []hostinger.DomainAvailability
}

type dnsMsg struct {
	domain string
	list   []hostinger.DNSRecord
}

type dnsSnapsMsg struct {
	domain string
	list   []hostinger.DNSSnapshot
}
