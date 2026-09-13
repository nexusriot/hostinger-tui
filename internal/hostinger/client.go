package hostinger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Config struct {
	BaseURL string
	Token   string
	Timeout time.Duration
}

type Client struct {
	baseURL string
	token   string
	httpc   *http.Client
}

// ErrNoSnapshot is returned by GetSnapshot when the VM currently has none.
var ErrNoSnapshot = errors.New("no snapshot")

func NewClient(cfg Config) *Client {
	to := cfg.Timeout
	if to <= 0 {
		to = 20 * time.Second
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = "https://developers.hostinger.com"
	}
	return &Client{
		baseURL: base,
		token:   cfg.Token,
		httpc:   &http.Client{Timeout: to},
	}
}

func (c *Client) ListVMs(ctx context.Context) ([]VM, error) {
	items, err := c.listPaged(ctx, "/api/vps/v1/virtual-machines")
	if err != nil {
		return nil, err
	}
	vms := make([]VM, 0, len(items))
	for _, it := range items {
		vms = append(vms, decodeVM(it))
	}
	return vms, nil
}

func (c *Client) GetVM(ctx context.Context, id string) (VM, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet, "/api/vps/v1/virtual-machines/"+id, nil, &anyResp); err != nil {
		return VM{}, err
	}
	if m, ok := anyResp.(map[string]any); ok {
		if data, ok := m["data"].(map[string]any); ok {
			return decodeVM(data), nil
		}
		return decodeVM(m), nil
	}
	return VM{}, fmt.Errorf("unexpected response shape")
}

func (c *Client) StartVM(ctx context.Context, id string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+id+"/start", nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

func (c *Client) StopVM(ctx context.Context, id string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+id+"/stop", nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

func (c *Client) RestartVM(ctx context.Context, id string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+id+"/restart", nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// StartRecovery — POST /recovery body {root_password}.
func (c *Client) StartRecovery(ctx context.Context, id, rootPassword string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+id+"/recovery",
		map[string]any{"root_password": rootPassword}, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// StopRecovery — DELETE /recovery.
func (c *Client) StopRecovery(ctx context.Context, id string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodDelete, "/api/vps/v1/virtual-machines/"+id+"/recovery", nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// RecreateVM — POST /recreate body {template_id, password?, panel_password?, post_install_script_id?}.
func (c *Client) RecreateVM(ctx context.Context, id string, templateID int, password string) (ActionRecord, error) {
	body := map[string]any{"template_id": templateID}
	if password != "" {
		body["password"] = password
	}
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+id+"/recreate", body, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// SetRootPassword — PUT /root-password body {password}.
func (c *Client) SetRootPassword(ctx context.Context, id, newPassword string) error {
	return c.do(ctx, http.MethodPut, "/api/vps/v1/virtual-machines/"+id+"/root-password",
		map[string]any{"password": newPassword}, nil)
}

// SetHostname — PUT /hostname body {hostname}.
func (c *Client) SetHostname(ctx context.Context, id, hostname string) error {
	return c.do(ctx, http.MethodPut, "/api/vps/v1/virtual-machines/"+id+"/hostname",
		map[string]any{"hostname": hostname}, nil)
}

// ResetHostname — DELETE /hostname.
func (c *Client) ResetHostname(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/vps/v1/virtual-machines/"+id+"/hostname", nil, nil)
}

// SetPTR — POST /ptr/{ipAddressId} body {domain}.
func (c *Client) SetPTR(ctx context.Context, id string, ipAddressID int, domain string) error {
	return c.do(ctx, http.MethodPost,
		fmt.Sprintf("/api/vps/v1/virtual-machines/%s/ptr/%d", id, ipAddressID),
		map[string]any{"domain": domain}, nil)
}

// DeletePTR — DELETE /ptr/{ipAddressId}.
func (c *Client) DeletePTR(ctx context.Context, id string, ipAddressID int) error {
	return c.do(ctx, http.MethodDelete,
		fmt.Sprintf("/api/vps/v1/virtual-machines/%s/ptr/%d", id, ipAddressID), nil, nil)
}

func (c *Client) GetSnapshot(ctx context.Context, vmID string) (Snapshot, error) {
	var anyResp any
	err := c.do(ctx, http.MethodGet, "/api/vps/v1/virtual-machines/"+vmID+"/snapshot", nil, &anyResp)
	if err != nil {
		// 404 = no snapshot exists.
		if isStatus(err, http.StatusNotFound) {
			return Snapshot{}, ErrNoSnapshot
		}
		return Snapshot{}, err
	}
	m, _ := anyResp.(map[string]any)
	if data, ok := m["data"].(map[string]any); ok {
		return decodeSnapshot(data), nil
	}
	if m != nil {
		return decodeSnapshot(m), nil
	}
	return Snapshot{}, ErrNoSnapshot
}

func (c *Client) CreateSnapshot(ctx context.Context, vmID string) error {
	return c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+vmID+"/snapshot", nil, nil)
}

func (c *Client) DeleteSnapshot(ctx context.Context, vmID string) error {
	return c.do(ctx, http.MethodDelete, "/api/vps/v1/virtual-machines/"+vmID+"/snapshot", nil, nil)
}

func (c *Client) RestoreSnapshot(ctx context.Context, vmID string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+vmID+"/snapshot/restore", nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

func (c *Client) ListBackups(ctx context.Context, vmID string) ([]Backup, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet, "/api/vps/v1/virtual-machines/"+vmID+"/backups", nil, &anyResp); err != nil {
		return nil, err
	}
	items := extractItems(anyResp)
	out := make([]Backup, 0, len(items))
	for _, it := range items {
		out = append(out, decodeBackup(it))
	}
	return out, nil
}

func (c *Client) RestoreBackup(ctx context.Context, vmID string, backupID int) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost,
		fmt.Sprintf("/api/vps/v1/virtual-machines/%s/backups/%d/restore", vmID, backupID), nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// GetMetrics fetches the time-bucketed usage between from..to and reduces it
// to the latest sample of each metric.
func (c *Client) GetMetrics(ctx context.Context, vmID string, from, to time.Time) (Metrics, error) {
	q := url.Values{}
	q.Set("date_from", from.UTC().Format(time.RFC3339))
	q.Set("date_to", to.UTC().Format(time.RFC3339))

	var anyResp any
	if err := c.do(ctx, http.MethodGet,
		"/api/vps/v1/virtual-machines/"+vmID+"/metrics?"+q.Encode(), nil, &anyResp); err != nil {
		return Metrics{}, err
	}
	m, _ := anyResp.(map[string]any)
	if d, ok := m["data"].(map[string]any); ok {
		m = d
	}
	return decodeMetrics(m), nil
}

// GetAction fetches a single action by ID for polling async operations.
func (c *Client) GetAction(ctx context.Context, vmID string, actionID int) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet,
		fmt.Sprintf("/api/vps/v1/virtual-machines/%s/actions/%d", vmID, actionID),
		nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

func (c *Client) ListActions(ctx context.Context, vmID string) ([]ActionRecord, error) {
	items, err := c.listPaged(ctx, "/api/vps/v1/virtual-machines/"+vmID+"/actions")
	if err != nil {
		return nil, err
	}
	out := make([]ActionRecord, 0, len(items))
	for _, it := range items {
		out = append(out, decodeActionRecord(it))
	}
	return out, nil
}

func (c *Client) ListFirewalls(ctx context.Context) ([]FirewallGroup, error) {
	items, err := c.listPaged(ctx, "/api/vps/v1/firewall")
	if err != nil {
		return nil, err
	}
	out := make([]FirewallGroup, 0, len(items))
	for _, it := range items {
		out = append(out, decodeFirewallGroup(it))
	}
	return out, nil
}

func (c *Client) GetFirewall(ctx context.Context, id int) (FirewallGroup, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/vps/v1/firewall/%d", id), nil, &anyResp); err != nil {
		return FirewallGroup{}, err
	}
	m, _ := anyResp.(map[string]any)
	if data, ok := m["data"].(map[string]any); ok {
		return decodeFirewallGroup(data), nil
	}
	if m != nil {
		return decodeFirewallGroup(m), nil
	}
	return FirewallGroup{}, fmt.Errorf("unexpected firewall response")
}

func (c *Client) CreateFirewall(ctx context.Context, name string) (FirewallGroup, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/firewall",
		map[string]any{"name": name}, &anyResp); err != nil {
		return FirewallGroup{}, err
	}
	m, _ := anyResp.(map[string]any)
	if data, ok := m["data"].(map[string]any); ok {
		return decodeFirewallGroup(data), nil
	}
	if m != nil {
		return decodeFirewallGroup(m), nil
	}
	return FirewallGroup{}, nil
}

func (c *Client) DeleteFirewall(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/api/vps/v1/firewall/%d", id), nil, nil)
}

func (c *Client) AttachFirewall(ctx context.Context, firewallID int, vmID string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost,
		fmt.Sprintf("/api/vps/v1/firewall/%d/activate/%s", firewallID, vmID), nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

func (c *Client) DetachFirewall(ctx context.Context, firewallID int, vmID string) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost,
		fmt.Sprintf("/api/vps/v1/firewall/%d/deactivate/%s", firewallID, vmID), nil, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

// CreateFirewallRule — POST /firewall/{id}/rules.
// protocol: "tcp"|"udp"|"icmp", port: "22"|"80-443"|"any",
// source: "ipv4"|"ipv6"|"anywhere", sourceDetail: CIDR or "" for anywhere.
func (c *Client) CreateFirewallRule(ctx context.Context, firewallID int, protocol, port, source, sourceDetail string) (FirewallRule, error) {
	protocol, source = normalizeFirewallRule(protocol, source)
	body := map[string]any{"protocol": protocol, "port": port, "source": source}
	if sourceDetail != "" {
		body["source_detail"] = sourceDetail
	}
	var anyResp any
	if err := c.do(ctx, http.MethodPost,
		fmt.Sprintf("/api/vps/v1/firewall/%d/rules", firewallID), body, &anyResp); err != nil {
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

func (c *Client) DeleteFirewallRule(ctx context.Context, firewallID, ruleID int) error {
	return c.do(ctx, http.MethodDelete,
		fmt.Sprintf("/api/vps/v1/firewall/%d/rules/%d", firewallID, ruleID), nil, nil)
}

func (c *Client) ListPublicKeys(ctx context.Context) ([]PublicKey, error) {
	items, err := c.listPaged(ctx, "/api/vps/v1/public-keys")
	if err != nil {
		return nil, err
	}
	out := make([]PublicKey, 0, len(items))
	for _, it := range items {
		out = append(out, decodePublicKey(it))
	}
	return out, nil
}

func (c *Client) CreatePublicKey(ctx context.Context, name, key string) (PublicKey, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/public-keys",
		map[string]any{"name": name, "key": key}, &anyResp); err != nil {
		return PublicKey{}, err
	}
	m, _ := anyResp.(map[string]any)
	if data, ok := m["data"].(map[string]any); ok {
		return decodePublicKey(data), nil
	}
	if m != nil {
		return decodePublicKey(m), nil
	}
	return PublicKey{}, nil
}

func (c *Client) DeletePublicKey(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete,
		fmt.Sprintf("/api/vps/v1/public-keys/%d", id), nil, nil)
}

// AttachPublicKeys attaches one or more stored keys to a VM (runs recreate-like deploy script).
func (c *Client) AttachPublicKeys(ctx context.Context, vmID string, ids []int) (ActionRecord, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodPost, "/api/vps/v1/public-keys/attach/"+vmID,
		map[string]any{"ids": ids}, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

func (c *Client) ListVMPublicKeys(ctx context.Context, vmID string) ([]PublicKey, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet,
		"/api/vps/v1/virtual-machines/"+vmID+"/public-keys", nil, &anyResp); err != nil {
		return nil, err
	}
	items := extractItems(anyResp)
	out := make([]PublicKey, 0, len(items))
	for _, it := range items {
		out = append(out, decodePublicKey(it))
	}
	return out, nil
}

func (c *Client) ListDockerProjects(ctx context.Context, vmID string) ([]DockerProject, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker", nil, &anyResp); err != nil {
		return nil, err
	}
	items := extractItems(anyResp)
	out := make([]DockerProject, 0, len(items))
	for _, it := range items {
		out = append(out, decodeDockerProject(it))
	}
	return out, nil
}

func (c *Client) GetDockerProject(ctx context.Context, vmID, name string) (DockerProject, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker/"+name, nil, &anyResp); err != nil {
		return DockerProject{}, err
	}
	m, _ := anyResp.(map[string]any)
	if data, ok := m["data"].(map[string]any); ok {
		return decodeDockerProject(data), nil
	}
	if m != nil {
		return decodeDockerProject(m), nil
	}
	return DockerProject{}, nil
}

func (c *Client) ListDockerContainers(ctx context.Context, vmID, projectName string) ([]DockerContainer, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker/"+projectName+"/containers",
		nil, &anyResp); err != nil {
		return nil, err
	}
	items := extractItems(anyResp)
	out := make([]DockerContainer, 0, len(items))
	for _, it := range items {
		out = append(out, decodeDockerContainer(it))
	}
	return out, nil
}

func (c *Client) GetDockerLogs(ctx context.Context, vmID, projectName string) ([]string, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker/"+projectName+"/logs",
		nil, &anyResp); err != nil {
		return nil, err
	}
	return extractLogLines(anyResp), nil
}

func (c *Client) StartDockerProject(ctx context.Context, vmID, name string) error {
	return c.do(ctx, http.MethodPost,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker/"+name+"/start", nil, nil)
}

func (c *Client) StopDockerProject(ctx context.Context, vmID, name string) error {
	return c.do(ctx, http.MethodPost,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker/"+name+"/stop", nil, nil)
}

func (c *Client) RestartDockerProject(ctx context.Context, vmID, name string) error {
	return c.do(ctx, http.MethodPost,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker/"+name+"/restart", nil, nil)
}

func (c *Client) UpdateDockerProject(ctx context.Context, vmID, name string) error {
	return c.do(ctx, http.MethodPost,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker/"+name+"/update", nil, nil)
}

func (c *Client) DownDockerProject(ctx context.Context, vmID, name string) error {
	return c.do(ctx, http.MethodDelete,
		"/api/vps/v1/virtual-machines/"+vmID+"/docker/"+name+"/down", nil, nil)
}

func (c *Client) ListSubscriptions(ctx context.Context) ([]Subscription, error) {
	items, err := c.listPaged(ctx, "/api/billing/v1/subscriptions")
	if err != nil {
		return nil, err
	}
	out := make([]Subscription, 0, len(items))
	for _, it := range items {
		out = append(out, decodeSubscription(it))
	}
	return out, nil
}

func (c *Client) EnableAutoRenewal(ctx context.Context, subID string) error {
	return c.do(ctx, http.MethodPatch,
		"/api/billing/v1/subscriptions/"+subID+"/auto-renewal/enable", nil, nil)
}

func (c *Client) DisableAutoRenewal(ctx context.Context, subID string) error {
	return c.do(ctx, http.MethodDelete,
		"/api/billing/v1/subscriptions/"+subID+"/auto-renewal/disable", nil, nil)
}

func (c *Client) ListPaymentMethods(ctx context.Context) ([]PaymentMethod, error) {
	items, err := c.listPaged(ctx, "/api/billing/v1/payment-methods")
	if err != nil {
		return nil, err
	}
	out := make([]PaymentMethod, 0, len(items))
	for _, it := range items {
		out = append(out, decodePaymentMethod(it))
	}
	return out, nil
}

// UpdateNameservers — PUT /virtual-machines/{id}/nameservers.
// ns3 is optional; pass "" to omit.
func (c *Client) UpdateNameservers(ctx context.Context, vmID, ns1, ns2, ns3 string) (ActionRecord, error) {
	body := map[string]any{"ns1": ns1, "ns2": ns2}
	if ns3 != "" {
		body["ns3"] = ns3
	}
	var anyResp any
	if err := c.do(ctx, http.MethodPut,
		"/api/vps/v1/virtual-machines/"+vmID+"/nameservers", body, &anyResp); err != nil {
		return ActionRecord{}, err
	}
	return decodeActionResponse(anyResp), nil
}

func (c *Client) ListTemplates(ctx context.Context) ([]Template, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet, "/api/vps/v1/templates", nil, &anyResp); err != nil {
		return nil, err
	}
	items := extractItems(anyResp)
	out := make([]Template, 0, len(items))
	for _, it := range items {
		out = append(out, Template{
			ID:            mapInt(it, "id"),
			Name:          mapStr(it, "name"),
			Description:   mapStr(it, "description"),
			Documentation: mapStr(it, "documentation"),
			Raw:           it,
		})
	}
	return out, nil
}

func (c *Client) ListDataCenters(ctx context.Context) ([]DataCenter, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet, "/api/vps/v1/data-centers", nil, &anyResp); err != nil {
		return nil, err
	}
	items := extractItems(anyResp)
	out := make([]DataCenter, 0, len(items))
	for _, it := range items {
		out = append(out, DataCenter{
			ID:        mapInt(it, "id"),
			Name:      mapStr(it, "name"),
			City:      mapStr(it, "city"),
			Location:  mapStr(it, "location"),
			Continent: mapStr(it, "continent"),
			Raw:       it,
		})
	}
	return out, nil
}

// httpError carries the status code so callers (e.g. GetSnapshot) can branch
// on 404.
type httpError struct {
	Status int
	Method string
	Path   string
	Body   string
}

func (e *httpError) Error() string {
	return fmt.Sprintf("api %s %s failed: status=%d body=%s", e.Method, e.Path, e.Status, e.Body)
}

func isStatus(err error, code int) bool {
	var he *httpError
	if errors.As(err, &he) {
		return he.Status == code
	}
	return false
}

// do executes an HTTP request with up to maxRetries attempts on transient
// errors (HTTP 429 and 5xx). It uses truncated exponential back-off and
// honours context cancellation between attempts.
func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	return c.doWithRetries(ctx, method, path, body, out, 3)
}

// doOnce executes a request without any retry. Use it for operations that are
// not safe to repeat — a retried purchase can create (and bill for) a second
// order when the first one actually succeeded behind a 5xx or a dropped
// connection.
func (c *Client) doOnce(ctx context.Context, method, path string, body any, out any) error {
	return c.doWithRetries(ctx, method, path, body, out, 1)
}

func (c *Client) doWithRetries(ctx context.Context, method, path string, body any, out any, maxRetries int) error {
	const baseDelay = 500 * time.Millisecond
	if maxRetries < 1 {
		maxRetries = 1
	}

	// Marshal body once; re-use the bytes on every attempt.
	var bodyBytes []byte
	if body != nil {
		var err error
		bodyBytes, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
	}

	var lastErr error
	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			delay := baseDelay * time.Duration(1<<uint(attempt-1)) // 500ms, 1s
			select {
			case <-ctx.Done():
				return fmt.Errorf("request cancelled during retry: %w", ctx.Err())
			case <-time.After(delay):
			}
		}

		var reqBody io.Reader
		if bodyBytes != nil {
			reqBody = bytes.NewReader(bodyBytes)
		}

		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
		if err != nil {
			return fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Accept", "application/json")
		if bodyBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.httpc.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("http request failed: %w", err)
			// Network errors are retryable.
			continue
		}

		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			he := &httpError{Status: resp.StatusCode, Method: method, Path: path, Body: strings.TrimSpace(string(data))}
			// Retry on rate-limit and server errors; bail immediately on client errors.
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				lastErr = he
				continue
			}
			return he
		}

		if out == nil || len(data) == 0 {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode response: %w (body=%s)", err, string(data))
		}
		return nil
	}
	return lastErr
}

// extractItems handles the two shapes the Hostinger API actually returns for
// collections: a bare JSON array, or an object with a "data" array field.
// Legacy fallback keys (virtualMachines, items, etc.) have been removed — they
// don't appear in the real OpenAPI spec.
func extractItems(anyResp any) []map[string]any {
	if arr, ok := anyResp.([]any); ok {
		return toObjects(arr)
	}
	if m, ok := anyResp.(map[string]any); ok {
		if data, ok := m["data"].([]any); ok {
			return toObjects(data)
		}
	}
	return nil
}

func toObjects(arr []any) []map[string]any {
	out := make([]map[string]any, 0, len(arr))
	for _, v := range arr {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func mapStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch x := v.(type) {
			case string:
				if x != "" {
					return x
				}
			case float64:
				if x != 0 {
					return fmt.Sprintf("%.0f", x)
				}
			case bool:
				return fmt.Sprintf("%t", x)
			}
		}
	}
	return ""
}

func mapInt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch x := v.(type) {
			case float64:
				return int(x)
			case string:
				var n int
				fmt.Sscanf(x, "%d", &n)
				if n != 0 {
					return n
				}
			}
		}
	}
	return 0
}

func mapInt64(m map[string]any, keys ...string) int64 {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch x := v.(type) {
			case float64:
				return int64(x)
			case string:
				var n int64
				fmt.Sscanf(x, "%d", &n)
				if n != 0 {
					return n
				}
			}
		}
	}
	return 0
}

func mapFloat(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch x := v.(type) {
			case float64:
				return x
			case string:
				var n float64
				fmt.Sscanf(x, "%f", &n)
				if n != 0 {
					return n
				}
			}
		}
	}
	return 0
}

func mapTime(m map[string]any, keys ...string) time.Time {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
					if t, err := time.Parse(layout, s); err == nil {
						return t
					}
				}
			}
			if f, ok := v.(float64); ok && f > 0 {
				return time.Unix(int64(f), 0)
			}
		}
	}
	return time.Time{}
}

func decodeIPArray(m map[string]any, key string) []IPAddress {
	v, ok := m[key]
	if !ok {
		return nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]IPAddress, 0, len(arr))
	for _, e := range arr {
		o, ok := e.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, IPAddress{
			ID:      mapInt(o, "id"),
			Address: mapStr(o, "address"),
			PTR:     mapStr(o, "ptr"),
		})
	}
	return out
}

func decodeVM(m map[string]any) VM {
	state := strings.ToLower(mapStr(m, "state", "status", "powerState"))
	v := VM{
		ID:           mapStr(m, "id", "virtualMachineId", "vmId"),
		Hostname:     mapStr(m, "hostname", "name", "label"),
		State:        state,
		Status:       state, // alias
		Plan:         mapStr(m, "plan"),
		VCPU:         mapInt(m, "cpus", "vcpu"),
		RAMMB:        mapInt(m, "memory", "ram"),
		DiskMB:       mapInt(m, "disk"),
		BandwidthMB:  mapInt(m, "bandwidth"),
		TemplateID:   mapInt(m, "template_id"),
		DataCenterID: mapInt(m, "data_center_id"),
		NS1:          mapStr(m, "ns1"),
		NS2:          mapStr(m, "ns2"),
		CreatedAt:    mapTime(m, "created_at", "createdAt"),
		Raw:          m,
	}
	v.IPv4 = decodeIPArray(m, "ipv4")
	v.IPv6 = decodeIPArray(m, "ipv6")
	if len(v.IPv4) > 0 {
		v.IP = v.IPv4[0].Address
	} else {
		// Backwards-compat fallbacks for older / different shapes.
		v.IP = mapStr(m, "ip", "ipAddress", "publicIp")
		if v.IP == "" {
			if arr, ok := m["ipAddresses"].([]any); ok && len(arr) > 0 {
				if o, ok := arr[0].(map[string]any); ok {
					v.IP = mapStr(o, "address", "ip")
				}
			}
		}
	}
	// Nested template/region shapes (rare but harmless).
	if t, ok := m["template"].(map[string]any); ok {
		v.Template = mapStr(t, "name")
		if id := mapInt(t, "id"); id != 0 {
			v.TemplateID = id
		}
	}
	if d, ok := m["data_center"].(map[string]any); ok {
		v.Region = mapStr(d, "city", "name")
	}
	return v
}

func decodeSnapshot(m map[string]any) Snapshot {
	return Snapshot{
		ID:             mapInt(m, "id"),
		RestoreSeconds: mapInt(m, "restore_time"),
		CreatedAt:      mapTime(m, "created_at"),
		ExpiresAt:      mapTime(m, "expires_at"),
		Raw:            m,
	}
}

func decodeBackup(m map[string]any) Backup {
	return Backup{
		ID:             mapInt(m, "id"),
		SizeKB:         mapInt(m, "size"),
		RestoreSeconds: mapInt(m, "restore_time"),
		Location:       mapStr(m, "location"),
		CreatedAt:      mapTime(m, "created_at"),
		Raw:            m,
	}
}

// decodeMetrics reduces the time-bucketed response to the latest sample for
// each series. Response shape:
//
//	{ cpu_usage: {unit, usage: {"<ts>": value}}, ram_usage: {...}, ... }
func decodeMetrics(m map[string]any) Metrics {
	out := Metrics{Raw: m}
	cpuTS, cpuVal := latestSample(m, "cpu_usage")
	_, ramVal := latestSample(m, "ram_usage")
	_, diskVal := latestSample(m, "disk_space")
	_, inVal := latestSample(m, "incoming_traffic")
	_, outVal := latestSample(m, "outgoing_traffic")
	_, upVal := latestSample(m, "uptime")
	out.CPUPercent = cpuVal
	out.RAMBytes = int64(ramVal)
	out.DiskBytes = int64(diskVal)
	out.IncomingBytes = int64(inVal)
	out.OutgoingBytes = int64(outVal)
	out.UptimeMS = int64(upVal)
	if cpuTS > 0 {
		out.LastSampleAt = time.Unix(cpuTS, 0)
	}
	out.CPUSeries = allSamples(m, "cpu_usage")
	out.RAMSeries = allSamples(m, "ram_usage")
	out.DiskSeries = allSamples(m, "disk_space")
	out.NetInSeries = allSamples(m, "incoming_traffic")
	out.NetOutSeries = allSamples(m, "outgoing_traffic")
	return out
}

// allSamples returns the full time-ordered (timestamp, value) series for
// m[key].usage. Returns nil if the metric is missing.
func allSamples(m map[string]any, key string) []MetricPoint {
	sub, ok := m[key].(map[string]any)
	if !ok {
		return nil
	}
	usage, ok := sub["usage"].(map[string]any)
	if !ok {
		return nil
	}
	pts := make([]MetricPoint, 0, len(usage))
	for kts, v := range usage {
		var ts int64
		fmt.Sscanf(kts, "%d", &ts)
		f, _ := v.(float64)
		pts = append(pts, MetricPoint{T: time.Unix(ts, 0), V: f})
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].T.Before(pts[j].T) })
	return pts
}

// decodeActionResponse unwraps a data-envelope or bare-object response into an ActionRecord.
// Returns zero-value ActionRecord (ID=0) if the body is empty or non-action shaped.
func decodeActionResponse(anyResp any) ActionRecord {
	if anyResp == nil {
		return ActionRecord{}
	}
	m, ok := anyResp.(map[string]any)
	if !ok {
		return ActionRecord{}
	}
	if data, ok := m["data"].(map[string]any); ok {
		return decodeActionRecord(data)
	}
	return decodeActionRecord(m)
}

func decodeActionRecord(m map[string]any) ActionRecord {
	return ActionRecord{
		ID:        mapInt(m, "id"),
		Name:      mapStr(m, "name"),
		State:     mapStr(m, "state"),
		CreatedAt: mapTime(m, "created_at"),
		UpdatedAt: mapTime(m, "updated_at"),
		Raw:       m,
	}
}

func decodeFirewallGroup(m map[string]any) FirewallGroup {
	g := FirewallGroup{
		ID:        mapInt(m, "id"),
		Name:      mapStr(m, "name"),
		IsSynced:  mapBool(m, "is_synced"),
		CreatedAt: mapTime(m, "created_at"),
		UpdatedAt: mapTime(m, "updated_at"),
		Raw:       m,
	}
	if rules, ok := m["rules"].([]any); ok {
		for _, r := range rules {
			if rm, ok := r.(map[string]any); ok {
				g.Rules = append(g.Rules, decodeFirewallRule(rm))
			}
		}
	}
	return g
}

func decodeFirewallRule(m map[string]any) FirewallRule {
	return FirewallRule{
		ID:           mapInt(m, "id"),
		Action:       mapStr(m, "action"),
		Protocol:     mapStr(m, "protocol"),
		Port:         mapStr(m, "port"),
		Source:       mapStr(m, "source"),
		SourceDetail: mapStr(m, "source_detail"),
		Raw:          m,
	}
}

func decodePublicKey(m map[string]any) PublicKey {
	return PublicKey{
		ID:   mapInt(m, "id"),
		Name: mapStr(m, "name"),
		Key:  mapStr(m, "key"),
		Raw:  m,
	}
}

func decodeSubscription(m map[string]any) Subscription {
	return Subscription{
		ID:                mapStr(m, "id"),
		Name:              mapStr(m, "name"),
		Status:            mapStr(m, "status"),
		BillingPeriod:     mapInt(m, "billing_period"),
		BillingPeriodUnit: mapStr(m, "billing_period_unit"),
		CurrencyCode:      mapStr(m, "currency_code"),
		TotalPrice:        mapInt(m, "total_price"),
		RenewalPrice:      mapInt(m, "renewal_price"),
		IsAutoRenewed:     mapBool(m, "is_auto_renewed"),
		CreatedAt:         mapTime(m, "created_at"),
		ExpiresAt:         mapTime(m, "expires_at"),
		NextBillingAt:     mapTime(m, "next_billing_at"),
		Raw:               m,
	}
}

func decodePaymentMethod(m map[string]any) PaymentMethod {
	return PaymentMethod{
		ID:            mapInt(m, "id"),
		Name:          mapStr(m, "name"),
		Identifier:    mapStr(m, "identifier"),
		PaymentMethod: mapStr(m, "payment_method"),
		IsDefault:     mapBool(m, "is_default"),
		IsExpired:     mapBool(m, "is_expired"),
		IsSuspended:   mapBool(m, "is_suspended"),
		CreatedAt:     mapTime(m, "created_at"),
		ExpiresAt:     mapTime(m, "expires_at"),
		Raw:           m,
	}
}

func decodeDockerProject(m map[string]any) DockerProject {
	return DockerProject{
		Name:      mapStr(m, "name"),
		State:     mapStr(m, "state", "status"),
		Services:  mapInt(m, "services", "services_count"),
		CreatedAt: mapTime(m, "created_at"),
		Raw:       m,
	}
}

func decodeDockerContainer(m map[string]any) DockerContainer {
	c := DockerContainer{
		Name:   mapStr(m, "name"),
		Image:  mapStr(m, "image"),
		State:  mapStr(m, "state"),
		Status: mapStr(m, "status"),
		Raw:    m,
	}
	// ports may come as []any of strings or objects
	if ports, ok := m["ports"].([]any); ok {
		for _, p := range ports {
			switch v := p.(type) {
			case string:
				c.Ports = append(c.Ports, v)
			case map[string]any:
				if s := mapStr(v, "binding", "port", "value"); s != "" {
					c.Ports = append(c.Ports, s)
				}
			}
		}
	}
	return c
}

// extractLogLines normalises the logs response, which may be a raw string,
// an object with an "output"/"logs" field, or an array of line objects.
func extractLogLines(anyResp any) []string {
	if anyResp == nil {
		return nil
	}
	switch v := anyResp.(type) {
	case string:
		return strings.Split(v, "\n")
	case map[string]any:
		for _, key := range []string{"output", "logs", "data", "content"} {
			if raw, ok := v[key]; ok {
				switch s := raw.(type) {
				case string:
					return strings.Split(s, "\n")
				case []any:
					var lines []string
					for _, l := range s {
						if ls, ok := l.(string); ok {
							lines = append(lines, ls)
						} else if lm, ok := l.(map[string]any); ok {
							lines = append(lines, mapStr(lm, "line", "message", "output"))
						}
					}
					return lines
				}
			}
		}
	case []any:
		var lines []string
		for _, item := range v {
			switch s := item.(type) {
			case string:
				lines = append(lines, s)
			case map[string]any:
				lines = append(lines, mapStr(s, "line", "message", "output"))
			}
		}
		return lines
	}
	return nil
}

func mapBool(m map[string]any, key string) bool {
	if v, ok := m[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

// latestSample returns (unix_ts, value) for the largest timestamp key in
// m[key].usage. Missing keys yield (0, 0).
func latestSample(m map[string]any, key string) (int64, float64) {
	sub, ok := m[key].(map[string]any)
	if !ok {
		return 0, 0
	}
	usage, ok := sub["usage"].(map[string]any)
	if !ok {
		return 0, 0
	}
	var bestTS int64
	var bestVal float64
	for kts, v := range usage {
		var ts int64
		fmt.Sscanf(kts, "%d", &ts)
		if ts < bestTS {
			continue
		}
		f, _ := v.(float64)
		bestTS, bestVal = ts, f
	}
	return bestTS, bestVal
}
