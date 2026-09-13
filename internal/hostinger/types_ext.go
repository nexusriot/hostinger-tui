package hostinger

import "time"

// PostInstallScript mirrors VPS.V1.PostInstallScript.PostInstallScriptResource.
type PostInstallScript struct {
	ID        int
	Name      string
	Content   string
	CreatedAt time.Time
	UpdatedAt time.Time
	Raw       map[string]any
}

// MonarxStatus mirrors the VPS Monarx malware-scanner metrics response.
// Installed is false when the GET returns 404 (agent not installed).
type MonarxStatus struct {
	Installed     bool
	Records       int
	Malicious     int
	Compromised   int
	ScannedFiles  int
	ScanStartedAt time.Time
	ScanEndedAt   time.Time
	Raw           map[string]any
}

// CatalogPrice is one purchasable period/price for a catalog item.
type CatalogPrice struct {
	ID         string
	Name       string
	Currency   string
	Price      int // cents (renewal / standard)
	FirstPrice int // cents (first-period promo price, if any)
	Period     int
	PeriodUnit string
	Raw        map[string]any
}

// CatalogItem mirrors Billing.V1.Catalog.CatalogItemResource.
type CatalogItem struct {
	ID       string
	Name     string
	Category string
	Prices   []CatalogPrice
	Raw      map[string]any
}

// DNSRecordValue is one content line of a DNS record set.
type DNSRecordValue struct {
	Content    string
	IsDisabled bool
}

// DNSRecord is a grouped zone entry (name+type+ttl with one or more values).
type DNSRecord struct {
	Name    string
	Type    string // A, AAAA, CNAME, ALIAS, MX, TXT, NS, SOA, SRV, CAA
	TTL     int
	Records []DNSRecordValue
	Raw     map[string]any
}

// DNSSnapshot mirrors DNS.V1.Snapshot.SnapshotResource.
type DNSSnapshot struct {
	ID        int
	Reason    string
	CreatedAt time.Time
	Raw       map[string]any
}

// Domain is one entry of the domain portfolio list.
type Domain struct {
	ID        int
	Domain    string
	Type      string // domain | free_domain | domain_transfer | ...
	Status    string // active | pending_setup | expired | ...
	CreatedAt time.Time
	ExpiresAt time.Time
	Raw       map[string]any
}

// DomainDetail mirrors the per-domain portfolio detail response.
type DomainDetail struct {
	Domain             string
	Status             string
	IsPrivacyAllowed   bool
	IsPrivacyProtected bool
	IsLockable         bool
	IsLocked           bool
	NS1                string
	NS2                string
	Raw                map[string]any
}

// DomainAvailability mirrors one entry of the availability-check response.
type DomainAvailability struct {
	Domain        string
	IsAvailable   bool
	IsAlternative bool
	Restriction   string
}

// MetricPoint is one (timestamp, value) sample of a metric series.
type MetricPoint struct {
	T time.Time
	V float64
}
