package hostinger

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// normalizeFirewallRule maps the loose protocol/source values accepted by the
// TUI onto the enums the API actually requires:
//
//	protocol → TCP|UDP|ICMP|GRE|ESP|AH|ICMPv6|SSH|HTTP|HTTPS|MySQL|PostgreSQL|any
//	source   → any|custom
func normalizeFirewallRule(protocol, source string) (string, string) {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "tcp":
		protocol = "TCP"
	case "udp":
		protocol = "UDP"
	case "icmp":
		protocol = "ICMP"
	case "icmpv6":
		protocol = "ICMPv6"
	case "gre":
		protocol = "GRE"
	case "esp":
		protocol = "ESP"
	case "ah":
		protocol = "AH"
	case "ssh":
		protocol = "SSH"
	case "http":
		protocol = "HTTP"
	case "https":
		protocol = "HTTPS"
	case "mysql":
		protocol = "MySQL"
	case "postgresql", "postgres":
		protocol = "PostgreSQL"
	case "any", "":
		protocol = "any"
	default:
		protocol = strings.ToUpper(protocol)
	}

	switch strings.ToLower(strings.TrimSpace(source)) {
	case "any", "anywhere", "":
		source = "any"
	default:
		// ipv4 / ipv6 / custom all mean "restricted to source_detail".
		source = "custom"
	}
	return protocol, source
}

// UpdateFirewallRule — PUT /firewall/{id}/rules/{ruleId}.
func (c *Client) UpdateFirewallRule(ctx context.Context, firewallID, ruleID int, protocol, port, source, sourceDetail string) (FirewallRule, error) {
	protocol, source = normalizeFirewallRule(protocol, source)
	body := map[string]any{"protocol": protocol, "port": port, "source": source}
	if sourceDetail != "" {
		body["source_detail"] = sourceDetail
	}
	var anyResp any
	if err := c.do(ctx, http.MethodPut,
		fmt.Sprintf("/api/vps/v1/firewall/%d/rules/%d", firewallID, ruleID), body, &anyResp); err != nil {
		return FirewallRule{}, err
	}
	m, _ := anyResp.(map[string]any)
	if data, ok := m["data"].(map[string]any); ok {
		return decodeFirewallRule(data), nil
	}
	if m != nil {
		return decodeFirewallRule(m), nil
	}
	return FirewallRule{}, nil
}

// SyncFirewall — POST /firewall/{id}/sync/{vmId}. Re-pushes a group whose
// is_synced flag is false to the VM's live firewall.
func (c *Client) SyncFirewall(ctx context.Context, firewallID int, vmID string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost,
		fmt.Sprintf("/api/vps/v1/firewall/%d/sync/%s", firewallID, vmID), nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// ---------- Post-install scripts ----------

func (c *Client) ListPostInstallScripts(ctx context.Context) ([]PostInstallScript, error) {
	items, err := c.listPaged(ctx, "/api/vps/v1/post-install-scripts")
	if err != nil {
		return nil, err
	}
	out := make([]PostInstallScript, 0, len(items))
	for _, it := range items {
		out = append(out, decodePostInstallScript(it))
	}
	return out, nil
}

func (c *Client) GetPostInstallScript(ctx context.Context, id int) (PostInstallScript, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet,
		fmt.Sprintf("/api/vps/v1/post-install-scripts/%d", id), nil, &anyResp); err != nil {
		return PostInstallScript{}, err
	}
	return decodePostInstallScript(unwrap(anyResp)), nil
}

func (c *Client) CreatePostInstallScript(ctx context.Context, name, content string) (PostInstallScript, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/post-install-scripts",
		map[string]any{"name": name, "content": content}, &anyResp); err != nil {
		return PostInstallScript{}, err
	}
	return decodePostInstallScript(unwrap(anyResp)), nil
}

func (c *Client) UpdatePostInstallScript(ctx context.Context, id int, name, content string) (PostInstallScript, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPut,
		fmt.Sprintf("/api/vps/v1/post-install-scripts/%d", id),
		map[string]any{"name": name, "content": content}, &anyResp); err != nil {
		return PostInstallScript{}, err
	}
	return decodePostInstallScript(unwrap(anyResp)), nil
}

func (c *Client) DeletePostInstallScript(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete,
		fmt.Sprintf("/api/vps/v1/post-install-scripts/%d", id), nil, nil)
}

func decodePostInstallScript(m map[string]any) PostInstallScript {
	return PostInstallScript{
		ID:        mapInt(m, "id"),
		Name:      mapStr(m, "name"),
		Content:   mapStr(m, "content"),
		CreatedAt: mapTime(m, "created_at"),
		UpdatedAt: mapTime(m, "updated_at"),
		Raw:       m,
	}
}

// ---------- Malware scanner (Monarx) ----------

// GetMonarx returns scan metrics. A 404 means the agent is not installed; in
// that case Installed is false and err is nil.
func (c *Client) GetMonarx(ctx context.Context, vmID string) (MonarxStatus, error) {
	var anyResp any
	err := c.do(ctx, http.MethodGet,
		"/api/vps/v1/virtual-machines/"+vmID+"/monarx", nil, &anyResp)
	if err != nil {
		if isStatus(err, http.StatusNotFound) {
			return MonarxStatus{Installed: false}, nil
		}
		return MonarxStatus{}, err
	}
	m := unwrap(anyResp)
	return MonarxStatus{
		Installed:     true,
		Records:       mapInt(m, "records"),
		Malicious:     mapInt(m, "malicious"),
		Compromised:   mapInt(m, "compromised"),
		ScannedFiles:  mapInt(m, "scanned_files"),
		ScanStartedAt: mapTime(m, "scan_started_at"),
		ScanEndedAt:   mapTime(m, "scan_ended_at"),
		Raw:           m,
	}, nil
}

func (c *Client) InstallMonarx(ctx context.Context, vmID string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost,
		"/api/vps/v1/virtual-machines/"+vmID+"/monarx", nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

func (c *Client) UninstallMonarx(ctx context.Context, vmID string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodDelete,
		"/api/vps/v1/virtual-machines/"+vmID+"/monarx", nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// ---------- Docker create ----------

// CreateDockerProject — POST /docker body {project_name, content (compose YAML), environment}.
func (c *Client) CreateDockerProject(ctx context.Context, vmID, name, content, environment string) (ActionRecord, error) {
	body := map[string]any{"project_name": name, "content": content}
	if environment != "" {
		body["environment"] = environment
	}
	var anyResp any
	if err := c.do(ctx, http.MethodPost,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker", body, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// ---------- Virtual machine extras ----------

// SetPanelPassword — PUT /panel-password body {password}.
func (c *Client) SetPanelPassword(ctx context.Context, id, password string) error {
	return c.do(ctx, http.MethodPut, "/api/vps/v1/virtual-machines/"+id+"/panel-password",
		map[string]any{"password": password}, nil)
}

func (c *Client) GetTemplate(ctx context.Context, id int) (Template, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet,
		fmt.Sprintf("/api/vps/v1/templates/%d", id), nil, &anyResp); err != nil {
		return Template{}, err
	}
	m := unwrap(anyResp)
	return Template{
		ID:            mapInt(m, "id"),
		Name:          mapStr(m, "name"),
		Description:   mapStr(m, "description"),
		Documentation: mapStr(m, "documentation"),
		Raw:           m,
	}, nil
}

// VMSetup carries the optional body fields for purchase/setup.
type VMSetup struct {
	TemplateID          int
	DataCenterID        int
	PostInstallScriptID int
	Password            string
	Hostname            string
	InstallMonarx       bool
	EnableBackups       bool
	NS1                 string
	NS2                 string
}

func (s VMSetup) body() map[string]any {
	b := map[string]any{"template_id": s.TemplateID, "data_center_id": s.DataCenterID}
	if s.PostInstallScriptID != 0 {
		b["post_install_script_id"] = s.PostInstallScriptID
	}
	if s.Password != "" {
		b["password"] = s.Password
	}
	if s.Hostname != "" {
		b["hostname"] = s.Hostname
	}
	if s.InstallMonarx {
		b["install_monarx"] = true
	}
	if s.EnableBackups {
		b["enable_backups"] = true
	}
	if s.NS1 != "" {
		b["ns1"] = s.NS1
	}
	if s.NS2 != "" {
		b["ns2"] = s.NS2
	}
	return b
}

// PurchaseVM — POST /virtual-machines. Spends real money. Returns the raw order
// response (shape varies; surfaced as JSON to the user).
func (c *Client) PurchaseVM(ctx context.Context, itemID string, paymentMethodID int, setup VMSetup) (map[string]any, error) {
	body := map[string]any{"item_id": itemID, "setup": setup.body()}
	if paymentMethodID != 0 {
		body["payment_method_id"] = paymentMethodID
	}
	var anyResp any
	// Deliberately not retried: a repeated POST here can place a second order.
	if err := c.doOnce(ctx, http.MethodPost, "/api/vps/v1/virtual-machines", body, &anyResp); err != nil {
		return nil, err
	}
	return unwrap(anyResp), nil
}

// SetupVM — POST /{id}/setup. Provisions an already-purchased (unconfigured) VM.
func (c *Client) SetupVM(ctx context.Context, id string, setup VMSetup) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost,
		"/api/vps/v1/virtual-machines/"+id+"/setup", setup.body(), &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// ---------- helpers ----------

// unwrap returns the inner object of a {"data": {...}} envelope, or the object
// itself if there is no envelope.
func unwrap(anyResp any) map[string]any {
	m, _ := anyResp.(map[string]any)
	if m == nil {
		return nil
	}
	if data, ok := m["data"].(map[string]any); ok {
		return data
	}
	return m
}

// listPaged fetches every page of a paginated collection endpoint by walking
// ?page=N until a short/empty page is returned. Capped at 100 pages as a
// runaway guard.
func (c *Client) listPaged(ctx context.Context, path string) ([]map[string]any, error) {
	const pageSize = 50
	const maxPages = 100
	var all []map[string]any
	for page := 1; page <= maxPages; page++ {
		var anyResp any
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s%spage=%d", path, sep, page), nil, &anyResp); err != nil {
			return nil, err
		}
		items := extractItems(anyResp)
		all = append(all, items...)
		if len(items) < pageSize {
			break
		}
	}
	return all, nil
}
