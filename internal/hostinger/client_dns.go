package hostinger

import (
	"context"
	"fmt"
	"net/http"
)

// ---------- DNS zone ----------

func (c *Client) GetDNSRecords(ctx context.Context, domain string) ([]DNSRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet, "/api/dns/v1/zones/"+domain, nil, &anyResp); err != nil {
		return nil, err
	}
	items := extractItems(anyResp)
	out := make([]DNSRecord, 0, len(items))
	for _, it := range items {
		out = append(out, decodeDNSRecord(it))
	}
	return out, nil
}

// UpdateDNSRecords — PUT /zones/{domain}. When overwrite is true the supplied
// zone replaces the whole zone; otherwise entries are merged.
func (c *Client) UpdateDNSRecords(ctx context.Context, domain string, zone []DNSRecord, overwrite bool) error {
	return c.do(ctx, http.MethodPut, "/api/dns/v1/zones/"+domain,
		map[string]any{"overwrite": overwrite, "zone": encodeZone(zone)}, nil)
}

// DeleteDNSRecords — DELETE /zones/{domain} with name+type filters.
func (c *Client) DeleteDNSRecords(ctx context.Context, domain string, filters []DNSRecord) error {
	f := make([]map[string]any, 0, len(filters))
	for _, r := range filters {
		f = append(f, map[string]any{"name": r.Name, "type": r.Type})
	}
	return c.do(ctx, http.MethodDelete, "/api/dns/v1/zones/"+domain,
		map[string]any{"filters": f}, nil)
}

// ResetDNS — POST /zones/{domain}/reset (restore default records).
func (c *Client) ResetDNS(ctx context.Context, domain string) error {
	return c.do(ctx, http.MethodPost, "/api/dns/v1/zones/"+domain+"/reset", nil, nil)
}

// ValidateDNSRecords — POST /zones/{domain}/validate. Non-error return = valid.
func (c *Client) ValidateDNSRecords(ctx context.Context, domain string, zone []DNSRecord, overwrite bool) error {
	return c.do(ctx, http.MethodPost, "/api/dns/v1/zones/"+domain+"/validate",
		map[string]any{"overwrite": overwrite, "zone": encodeZone(zone)}, nil)
}

func encodeZone(zone []DNSRecord) []map[string]any {
	out := make([]map[string]any, 0, len(zone))
	for _, r := range zone {
		vals := make([]map[string]any, 0, len(r.Records))
		for _, v := range r.Records {
			vals = append(vals, map[string]any{"content": v.Content, "is_disabled": v.IsDisabled})
		}
		entry := map[string]any{"name": r.Name, "type": r.Type, "records": vals}
		if r.TTL > 0 {
			entry["ttl"] = r.TTL
		}
		out = append(out, entry)
	}
	return out
}

func decodeDNSRecord(m map[string]any) DNSRecord {
	r := DNSRecord{
		Name: mapStr(m, "name"),
		Type: mapStr(m, "type"),
		TTL:  mapInt(m, "ttl"),
		Raw:  m,
	}
	if arr, ok := m["records"].([]any); ok {
		for _, e := range arr {
			if o, ok := e.(map[string]any); ok {
				r.Records = append(r.Records, DNSRecordValue{
					Content:    mapStr(o, "content"),
					IsDisabled: mapBool(o, "is_disabled"),
				})
			}
		}
	}
	return r
}

// ---------- DNS snapshots ----------

func (c *Client) ListDNSSnapshots(ctx context.Context, domain string) ([]DNSSnapshot, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet, "/api/dns/v1/snapshots/"+domain, nil, &anyResp); err != nil {
		return nil, err
	}
	items := extractItems(anyResp)
	out := make([]DNSSnapshot, 0, len(items))
	for _, it := range items {
		out = append(out, DNSSnapshot{
			ID:        mapInt(it, "id"),
			Reason:    mapStr(it, "reason"),
			CreatedAt: mapTime(it, "created_at"),
			Raw:       it,
		})
	}
	return out, nil
}

func (c *Client) RestoreDNSSnapshot(ctx context.Context, domain string, snapshotID int) error {
	return c.do(ctx, http.MethodPost,
		fmt.Sprintf("/api/dns/v1/snapshots/%s/%d/restore", domain, snapshotID), nil, nil)
}

// ---------- Domains: portfolio ----------

func (c *Client) ListDomains(ctx context.Context) ([]Domain, error) {
	items, err := c.listPaged(ctx, "/api/domains/v1/portfolio")
	if err != nil {
		return nil, err
	}
	out := make([]Domain, 0, len(items))
	for _, it := range items {
		out = append(out, Domain{
			ID:        mapInt(it, "id"),
			Domain:    mapStr(it, "domain"),
			Type:      mapStr(it, "type"),
			Status:    mapStr(it, "status"),
			CreatedAt: mapTime(it, "created_at"),
			ExpiresAt: mapTime(it, "expires_at"),
			Raw:       it,
		})
	}
	return out, nil
}

func (c *Client) GetDomain(ctx context.Context, domain string) (DomainDetail, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet, "/api/domains/v1/portfolio/"+domain, nil, &anyResp); err != nil {
		return DomainDetail{}, err
	}
	m := unwrap(anyResp)
	d := DomainDetail{
		Domain:             mapStr(m, "domain"),
		Status:             mapStr(m, "status"),
		IsPrivacyAllowed:   mapBool(m, "is_privacy_protection_allowed"),
		IsPrivacyProtected: mapBool(m, "is_privacy_protected"),
		IsLockable:         mapBool(m, "is_lockable"),
		IsLocked:           mapBool(m, "is_locked"),
		Raw:                m,
	}
	if ns, ok := m["name_servers"].(map[string]any); ok {
		d.NS1 = mapStr(ns, "ns1")
		d.NS2 = mapStr(ns, "ns2")
	}
	return d, nil
}

func (c *Client) EnableDomainLock(ctx context.Context, domain string) error {
	return c.do(ctx, http.MethodPut, "/api/domains/v1/portfolio/"+domain+"/domain-lock", nil, nil)
}

func (c *Client) DisableDomainLock(ctx context.Context, domain string) error {
	return c.do(ctx, http.MethodDelete, "/api/domains/v1/portfolio/"+domain+"/domain-lock", nil, nil)
}

func (c *Client) EnableDomainPrivacy(ctx context.Context, domain string) error {
	return c.do(ctx, http.MethodPut, "/api/domains/v1/portfolio/"+domain+"/privacy-protection", nil, nil)
}

func (c *Client) DisableDomainPrivacy(ctx context.Context, domain string) error {
	return c.do(ctx, http.MethodDelete, "/api/domains/v1/portfolio/"+domain+"/privacy-protection", nil, nil)
}

// UpdateDomainNameservers — PUT /portfolio/{domain}/nameservers. ns3/ns4 optional.
func (c *Client) UpdateDomainNameservers(ctx context.Context, domain, ns1, ns2, ns3, ns4 string) error {
	body := map[string]any{"ns1": ns1, "ns2": ns2}
	if ns3 != "" {
		body["ns3"] = ns3
	}
	if ns4 != "" {
		body["ns4"] = ns4
	}
	return c.do(ctx, http.MethodPut, "/api/domains/v1/portfolio/"+domain+"/nameservers", body, nil)
}

// CheckDomainAvailability — POST /availability.
func (c *Client) CheckDomainAvailability(ctx context.Context, name string, tlds []string, withAlternatives bool) ([]DomainAvailability, error) {
	body := map[string]any{"domain": name, "tlds": tlds, "with_alternatives": withAlternatives}
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/domains/v1/availability", body, &anyResp); err != nil {
		return nil, err
	}
	items := extractItems(anyResp)
	out := make([]DomainAvailability, 0, len(items))
	for _, it := range items {
		out = append(out, DomainAvailability{
			Domain:        mapStr(it, "domain"),
			IsAvailable:   mapBool(it, "is_available"),
			IsAlternative: mapBool(it, "is_alternative"),
			Restriction:   mapStr(it, "restriction"),
		})
	}
	return out, nil
}
