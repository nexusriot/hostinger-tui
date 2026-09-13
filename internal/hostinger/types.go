package hostinger

import "time"

// IPAddress mirrors VPS.V1.IPAddress.IPAddressResource.
type IPAddress struct {
	ID      int
	Address string
	PTR     string
}

type VM struct {
	ID       string
	Hostname string
	Status   string // mirror of State for backwards compat
	State    string
	IP       string // primary IPv4 address (string)

	IPv4 []IPAddress
	IPv6 []IPAddress

	Plan         string
	Template     string // OS template name (requires lookup)
	TemplateID   int
	DataCenterID int
	Region       string // resolved data-center label, optional

	VCPU        int
	RAMMB       int
	DiskMB      int
	BandwidthMB int

	NS1 string
	NS2 string

	CreatedAt time.Time

	Raw map[string]any
}

// PrimaryIPv4ID returns the first IPv4 address ID, used by PTR endpoints.
func (v VM) PrimaryIPv4ID() int {
	if len(v.IPv4) > 0 {
		return v.IPv4[0].ID
	}
	return 0
}

type Snapshot struct {
	ID             int
	CreatedAt      time.Time
	ExpiresAt      time.Time
	RestoreSeconds int
	Raw            map[string]any
}

type Backup struct {
	ID             int
	SizeKB         int
	RestoreSeconds int
	Location       string
	CreatedAt      time.Time
	Raw            map[string]any
}

// Metrics aggregates the latest values from the time-bucketed API response.
type Metrics struct {
	CPUPercent    float64 // 0-100
	RAMBytes      int64
	DiskBytes     int64
	IncomingBytes int64 // last bucket
	OutgoingBytes int64
	UptimeMS      int64
	LastSampleAt  time.Time

	// Full time-ordered series for each metric, for sparkline rendering.
	CPUSeries    []MetricPoint
	RAMSeries    []MetricPoint
	DiskSeries   []MetricPoint
	NetInSeries  []MetricPoint
	NetOutSeries []MetricPoint

	Raw map[string]any
}

type Template struct {
	ID            int
	Name          string
	Description   string
	Documentation string
	Raw           map[string]any
}

type DataCenter struct {
	ID        int
	Name      string
	City      string
	Location  string // country code
	Continent string
	Raw       map[string]any
}

// ActionRecord mirrors VPS.V1.Action.ActionResource.
type ActionRecord struct {
	ID        int
	Name      string // e.g. "start", "stop", "recreate"
	State     string // "pending" | "completed" | "failed"
	CreatedAt time.Time
	UpdatedAt time.Time
	Raw       map[string]any
}

// FirewallRule mirrors VPS.V1.Firewall.FirewallRuleResource.
type FirewallRule struct {
	ID           int
	Action       string // "allow" | "deny"
	Protocol     string // "tcp" | "udp" | "icmp"
	Port         string // "22", "80-443", "any"
	Source       string // "ipv4" | "ipv6" | "anywhere"
	SourceDetail string // CIDR / IP when source is not "anywhere"
	Raw          map[string]any
}

// FirewallGroup mirrors VPS.V1.Firewall.FirewallResource.
type FirewallGroup struct {
	ID        int
	Name      string
	IsSynced  bool
	CreatedAt time.Time
	UpdatedAt time.Time
	Rules     []FirewallRule
	Raw       map[string]any
}

// PublicKey mirrors VPS.V1.PublicKey.PublicKeyResource.
type PublicKey struct {
	ID   int
	Name string
	Key  string
	Raw  map[string]any
}

// Subscription mirrors Billing.V1.Subscriptions.SubscriptionResource.
type Subscription struct {
	ID                string
	Name              string
	Status            string // "active" | "expired" | "suspended"
	BillingPeriod     int
	BillingPeriodUnit string // "month" | "year"
	CurrencyCode      string
	TotalPrice        int // cents
	RenewalPrice      int // cents
	IsAutoRenewed     bool
	CreatedAt         time.Time
	ExpiresAt         time.Time
	NextBillingAt     time.Time
	Raw               map[string]any
}

// DockerProject mirrors VPS.V1.Docker.DockerProjectResource.
type DockerProject struct {
	Name      string
	State     string // "running" | "stopped" | "partial"
	Services  int    // number of services defined
	CreatedAt time.Time
	Raw       map[string]any
}

// DockerContainer mirrors VPS.V1.Docker.ContainerResource.
type DockerContainer struct {
	Name   string
	Image  string
	State  string // "running" | "exited" | "paused"
	Status string // human description e.g. "Up 2 hours"
	Ports  []string
	Raw    map[string]any
}

// PaymentMethod mirrors Billing.V1.PaymentMethods.PaymentMethodResource.
type PaymentMethod struct {
	ID            int
	Name          string
	Identifier    string // last-4 digits or similar
	PaymentMethod string // "credit_card" | "paypal" | …
	IsDefault     bool
	IsExpired     bool
	IsSuspended   bool
	CreatedAt     time.Time
	ExpiresAt     time.Time
	Raw           map[string]any
}
