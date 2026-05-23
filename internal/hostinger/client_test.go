package hostinger

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func mustJSON(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("bad fixture json: %v", err)
	}
	return v
}

func TestExtractItems_BareArray(t *testing.T) {
	got := extractItems(mustJSON(t, `[{"id":1},{"id":2}]`))
	if len(got) != 2 {
		t.Fatalf("want 2 items, got %d", len(got))
	}
}

func TestExtractItems_DataWrapped(t *testing.T) {
	got := extractItems(mustJSON(t, `{"data":[{"id":"1"}]}`))
	if len(got) != 1 || got[0]["id"] != "1" {
		t.Fatalf("unexpected: %#v", got)
	}
}

func TestExtractItems_LegacyKeysIgnored(t *testing.T) {
	// The Hostinger API never uses these keys; extractItems must not match them.
	for _, key := range []string{"virtualMachines", "items", "result", "snapshots", "backups"} {
		body := `{"` + key + `":[{"id":"x"}]}`
		got := extractItems(mustJSON(t, body))
		if len(got) != 0 {
			t.Fatalf("key %q: expected 0 items (legacy key must be ignored), got %d", key, len(got))
		}
	}
}

func TestExtractItems_UnknownKey(t *testing.T) {
	if got := extractItems(mustJSON(t, `{"foo":"bar"}`)); len(got) != 0 {
		t.Fatalf("want 0, got %#v", got)
	}
}

func TestDo_RetryOn429(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`[{"id":1}]`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	// Shorten HTTP timeout for speed.
	c.httpc.Timeout = 5 * time.Second

	var out any
	err := c.do(context.Background(), http.MethodGet, "/test", nil, &out)
	if err != nil {
		t.Fatalf("expected success after retries, got: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts)
	}
}

func TestDo_NoRetryOn4xx(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	_ = c.do(context.Background(), http.MethodGet, "/test", nil, nil)
	if attempts != 1 {
		t.Fatalf("4xx must not be retried: got %d attempts", attempts)
	}
}

func TestDecodeVM_RealShape(t *testing.T) {
	// Shape mirrors VPS.V1.VirtualMachine.VirtualMachineResource from the
	// real OpenAPI spec.
	body := `{
	  "id": 17923,
	  "firewall_group_id": null,
	  "plan": "KVM 4",
	  "hostname": "srv17923.hstgr.cloud",
	  "state": "running",
	  "cpus": 4,
	  "memory": 8192,
	  "disk": 51200,
	  "bandwidth": 1073741824,
	  "data_center_id": 521,
	  "ns1": "1.1.1.1",
	  "ns2": "8.8.8.8",
	  "ipv4": [{"id": 52347, "address": "1.2.3.4", "ptr": "host.example."}],
	  "ipv6": [{"id": 52348, "address": "2001:db8::1", "ptr": null}],
	  "created_at": "2025-02-27T11:54:22Z"
	}`
	vm := decodeVM(mustJSON(t, body).(map[string]any))
	if vm.ID != "17923" {
		t.Fatalf("id: %q", vm.ID)
	}
	if vm.State != "running" || vm.Status != "running" {
		t.Fatalf("state/status: %q/%q", vm.State, vm.Status)
	}
	if vm.IP != "1.2.3.4" {
		t.Fatalf("primary ip: %q", vm.IP)
	}
	if len(vm.IPv4) != 1 || vm.IPv4[0].ID != 52347 {
		t.Fatalf("ipv4: %+v", vm.IPv4)
	}
	if len(vm.IPv6) != 1 || vm.IPv6[0].Address != "2001:db8::1" {
		t.Fatalf("ipv6: %+v", vm.IPv6)
	}
	if vm.VCPU != 4 || vm.RAMMB != 8192 || vm.DiskMB != 51200 {
		t.Fatalf("specs: %+v", vm)
	}
	if vm.DataCenterID != 521 {
		t.Fatalf("data_center_id: %d", vm.DataCenterID)
	}
	if vm.PrimaryIPv4ID() != 52347 {
		t.Fatalf("primary ipv4 id: %d", vm.PrimaryIPv4ID())
	}
}

func TestDecodeSnapshot_RealShape(t *testing.T) {
	body := `{"id":325,"restore_time":1800,"created_at":"2025-02-27T11:54:22Z","expires_at":"2025-03-19T11:54:22Z"}`
	s := decodeSnapshot(mustJSON(t, body).(map[string]any))
	if s.ID != 325 || s.RestoreSeconds != 1800 {
		t.Fatalf("snapshot: %+v", s)
	}
	if s.CreatedAt.IsZero() || s.ExpiresAt.IsZero() {
		t.Fatalf("times: %+v", s)
	}
}

func TestDecodeBackup_RealShape(t *testing.T) {
	body := `{"id":325,"size":15240192,"restore_time":3600,"location":"nl-srv-nodebackups","created_at":"2025-02-27T11:54:22Z"}`
	b := decodeBackup(mustJSON(t, body).(map[string]any))
	if b.ID != 325 || b.SizeKB != 15240192 || b.Location != "nl-srv-nodebackups" {
		t.Fatalf("backup: %+v", b)
	}
}

func TestDecodeMetrics_LatestSample(t *testing.T) {
	body := `{
	  "cpu_usage":       {"unit":"%",      "usage":{"1742269600":1.0,"1742269800":2.5,"1742269700":1.8}},
	  "ram_usage":       {"unit":"bytes",  "usage":{"1742269800":554176512}},
	  "disk_space":      {"unit":"bytes",  "usage":{"1742269800":2620018688}},
	  "incoming_traffic":{"unit":"bytes",  "usage":{"1742269800":8978400}},
	  "outgoing_traffic":{"unit":"bytes",  "usage":{"1742269800":784800}},
	  "uptime":          {"unit":"ms",     "usage":{"1742269800":455248}}
	}`
	m := decodeMetrics(mustJSON(t, body).(map[string]any))
	if m.CPUPercent != 2.5 {
		t.Fatalf("cpu: %v", m.CPUPercent)
	}
	if m.RAMBytes != 554176512 || m.DiskBytes != 2620018688 {
		t.Fatalf("mem/disk: %+v", m)
	}
	if m.IncomingBytes != 8978400 || m.OutgoingBytes != 784800 {
		t.Fatalf("net: %+v", m)
	}
	if m.LastSampleAt.IsZero() {
		t.Fatalf("sample time missing")
	}
}

func TestDecodeMetrics_Empty(t *testing.T) {
	m := decodeMetrics(map[string]any{})
	if m.CPUPercent != 0 || !m.LastSampleAt.IsZero() {
		t.Fatalf("empty metrics not zero: %+v", m)
	}
}

func TestDecodeActionRecord_RealShape(t *testing.T) {
	body := `{
	  "id": 77,
	  "name": "start",
	  "state": "completed",
	  "created_at": "2025-03-01T10:00:00Z",
	  "updated_at": "2025-03-01T10:00:05Z"
	}`
	rec := decodeActionRecord(mustJSON(t, body).(map[string]any))
	if rec.ID != 77 {
		t.Fatalf("id: %d", rec.ID)
	}
	if rec.Name != "start" {
		t.Fatalf("name: %q", rec.Name)
	}
	if rec.State != "completed" {
		t.Fatalf("state: %q", rec.State)
	}
	if rec.CreatedAt.IsZero() || rec.UpdatedAt.IsZero() {
		t.Fatalf("times: %+v", rec)
	}
}

func TestDecodeActionResponse_DataWrapped(t *testing.T) {
	body := `{"data":{"id":42,"name":"stop","state":"pending","created_at":"2025-03-01T10:00:00Z","updated_at":"2025-03-01T10:00:00Z"}}`
	rec := decodeActionResponse(mustJSON(t, body))
	if rec.ID != 42 || rec.State != "pending" {
		t.Fatalf("wrapped: %+v", rec)
	}
}

func TestDecodeActionResponse_Bare(t *testing.T) {
	body := `{"id":99,"name":"restart","state":"failed","created_at":"2025-03-01T10:00:00Z","updated_at":"2025-03-01T10:00:00Z"}`
	rec := decodeActionResponse(mustJSON(t, body))
	if rec.ID != 99 || rec.Name != "restart" {
		t.Fatalf("bare: %+v", rec)
	}
}

func TestDecodeActionResponse_Nil(t *testing.T) {
	rec := decodeActionResponse(nil)
	if rec.ID != 0 {
		t.Fatalf("nil should yield zero: %+v", rec)
	}
}

func TestGetAction_HTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/vps/v1/virtual-machines/vm1/actions/55" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":{"id":55,"name":"stop","state":"completed","created_at":"2025-03-01T10:00:00Z","updated_at":"2025-03-01T10:00:05Z"}}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	rec, err := c.GetAction(context.Background(), "vm1", 55)
	if err != nil {
		t.Fatalf("GetAction: %v", err)
	}
	if rec.ID != 55 || rec.State != "completed" {
		t.Fatalf("record: %+v", rec)
	}
}

func TestDecodeFirewallGroup_WithRules(t *testing.T) {
	body := `{
	  "id": 12,
	  "name": "default-fw",
	  "is_synced": true,
	  "created_at": "2025-03-01T10:00:00Z",
	  "updated_at": "2025-03-01T10:00:00Z",
	  "rules": [
	    {"id":1,"action":"allow","protocol":"tcp","port":"22","source":"anywhere","source_detail":""},
	    {"id":2,"action":"deny","protocol":"udp","port":"any","source":"ipv4","source_detail":"10.0.0.0/8"}
	  ]
	}`
	g := decodeFirewallGroup(mustJSON(t, body).(map[string]any))
	if g.ID != 12 || g.Name != "default-fw" {
		t.Fatalf("group: %+v", g)
	}
	if !g.IsSynced {
		t.Fatalf("is_synced should be true")
	}
	if len(g.Rules) != 2 {
		t.Fatalf("expected 2 rules, got %d", len(g.Rules))
	}
	r0 := g.Rules[0]
	if r0.ID != 1 || r0.Action != "allow" || r0.Protocol != "tcp" || r0.Port != "22" {
		t.Fatalf("rule 0: %+v", r0)
	}
	r1 := g.Rules[1]
	if r1.Source != "ipv4" || r1.SourceDetail != "10.0.0.0/8" {
		t.Fatalf("rule 1: %+v", r1)
	}
}

func TestDecodeFirewallGroup_NoRules(t *testing.T) {
	body := `{"id":5,"name":"empty-fw","is_synced":false,"created_at":"2025-03-01T10:00:00Z","updated_at":"2025-03-01T10:00:00Z"}`
	g := decodeFirewallGroup(mustJSON(t, body).(map[string]any))
	if g.ID != 5 || len(g.Rules) != 0 {
		t.Fatalf("group: %+v", g)
	}
}

func TestDecodePublicKey(t *testing.T) {
	body := `{"id":8,"name":"laptop","key":"ssh-ed25519 AAAA… laptop@host"}`
	pk := decodePublicKey(mustJSON(t, body).(map[string]any))
	if pk.ID != 8 || pk.Name != "laptop" {
		t.Fatalf("pubkey: %+v", pk)
	}
	if pk.Key == "" {
		t.Fatal("key content must not be empty")
	}
}

func TestDecodeSubscription_Active(t *testing.T) {
	body := `{
	  "id": "sub-abc",
	  "name": "KVM 4 monthly",
	  "status": "active",
	  "billing_period": 1,
	  "billing_period_unit": "month",
	  "currency_code": "USD",
	  "total_price": 999,
	  "renewal_price": 999,
	  "is_auto_renewed": true,
	  "created_at": "2025-01-01T00:00:00Z",
	  "expires_at": "2025-02-01T00:00:00Z",
	  "next_billing_at": "2025-02-01T00:00:00Z"
	}`
	s := decodeSubscription(mustJSON(t, body).(map[string]any))
	if s.ID != "sub-abc" {
		t.Fatalf("id: %q", s.ID)
	}
	if s.Status != "active" {
		t.Fatalf("status: %q", s.Status)
	}
	if s.TotalPrice != 999 || s.CurrencyCode != "USD" {
		t.Fatalf("price: %+v", s)
	}
	if !s.IsAutoRenewed {
		t.Fatal("is_auto_renewed should be true")
	}
	if s.ExpiresAt.IsZero() || s.NextBillingAt.IsZero() {
		t.Fatalf("times: %+v", s)
	}
}

func TestDecodePaymentMethod_CreditCard(t *testing.T) {
	body := `{
	  "id": 3,
	  "name": "Visa ending in 4242",
	  "identifier": "4242",
	  "payment_method": "credit_card",
	  "is_default": true,
	  "is_expired": false,
	  "is_suspended": false,
	  "created_at": "2024-01-01T00:00:00Z",
	  "expires_at":  "2027-01-01T00:00:00Z"
	}`
	pm := decodePaymentMethod(mustJSON(t, body).(map[string]any))
	if pm.ID != 3 {
		t.Fatalf("id: %d", pm.ID)
	}
	if pm.PaymentMethod != "credit_card" {
		t.Fatalf("method: %q", pm.PaymentMethod)
	}
	if !pm.IsDefault {
		t.Fatal("is_default should be true")
	}
	if pm.IsExpired || pm.IsSuspended {
		t.Fatal("should not be expired or suspended")
	}
	if pm.ExpiresAt.IsZero() {
		t.Fatal("expires_at must be parsed")
	}
}

func TestDecodeDockerProject_Running(t *testing.T) {
	body := `{"name":"myapp","state":"running","services":3,"created_at":"2025-03-01T10:00:00Z"}`
	p := decodeDockerProject(mustJSON(t, body).(map[string]any))
	if p.Name != "myapp" {
		t.Fatalf("name: %q", p.Name)
	}
	if p.State != "running" {
		t.Fatalf("state: %q", p.State)
	}
	if p.Services != 3 {
		t.Fatalf("services: %d", p.Services)
	}
	if p.CreatedAt.IsZero() {
		t.Fatal("created_at must be parsed")
	}
}

func TestDecodeDockerProject_StatusFallback(t *testing.T) {
	// Some API shapes use "status" instead of "state".
	body := `{"name":"svc","status":"stopped","services_count":1,"created_at":"2025-03-01T10:00:00Z"}`
	p := decodeDockerProject(mustJSON(t, body).(map[string]any))
	if p.State != "stopped" {
		t.Fatalf("status fallback: %q", p.State)
	}
	if p.Services != 1 {
		t.Fatalf("services_count fallback: %d", p.Services)
	}
}

func TestDecodeDockerContainer_StringPorts(t *testing.T) {
	body := `{
	  "name": "web",
	  "image": "nginx:latest",
	  "state": "running",
	  "status": "Up 3 hours",
	  "ports": ["0.0.0.0:80->80/tcp","0.0.0.0:443->443/tcp"]
	}`
	c := decodeDockerContainer(mustJSON(t, body).(map[string]any))
	if c.Name != "web" || c.Image != "nginx:latest" {
		t.Fatalf("basics: %+v", c)
	}
	if c.State != "running" {
		t.Fatalf("state: %q", c.State)
	}
	if len(c.Ports) != 2 {
		t.Fatalf("ports: %v", c.Ports)
	}
}

func TestDecodeDockerContainer_ObjectPorts(t *testing.T) {
	// Ports as array of objects with a "binding" field.
	body := `{
	  "name": "db",
	  "image": "postgres:15",
	  "state": "running",
	  "status": "Up 1 hour",
	  "ports": [{"binding":"0.0.0.0:5432->5432/tcp"}]
	}`
	c := decodeDockerContainer(mustJSON(t, body).(map[string]any))
	if len(c.Ports) != 1 || c.Ports[0] != "0.0.0.0:5432->5432/tcp" {
		t.Fatalf("object ports: %v", c.Ports)
	}
}

func TestDecodeDockerContainer_NoPorts(t *testing.T) {
	body := `{"name":"worker","image":"alpine","state":"running","status":"Up 5m"}`
	c := decodeDockerContainer(mustJSON(t, body).(map[string]any))
	if len(c.Ports) != 0 {
		t.Fatalf("expected no ports, got %v", c.Ports)
	}
}

func TestExtractLogLines_RawString(t *testing.T) {
	lines := extractLogLines("line1\nline2\nline3")
	if len(lines) != 3 || lines[1] != "line2" {
		t.Fatalf("raw string: %v", lines)
	}
}

func TestExtractLogLines_OutputField(t *testing.T) {
	lines := extractLogLines(mustJSON(t, `{"output":"alpha\nbeta"}`))
	if len(lines) != 2 || lines[0] != "alpha" {
		t.Fatalf("output field: %v", lines)
	}
}

func TestExtractLogLines_LogsArrayOfStrings(t *testing.T) {
	lines := extractLogLines(mustJSON(t, `{"logs":["a","b","c"]}`))
	if len(lines) != 3 || lines[2] != "c" {
		t.Fatalf("logs array of strings: %v", lines)
	}
}

func TestExtractLogLines_ArrayOfLineObjects(t *testing.T) {
	lines := extractLogLines(mustJSON(t, `[{"line":"x"},{"message":"y"}]`))
	if len(lines) != 2 || lines[0] != "x" || lines[1] != "y" {
		t.Fatalf("array of objects: %v", lines)
	}
}

func TestExtractLogLines_Nil(t *testing.T) {
	if lines := extractLogLines(nil); lines != nil {
		t.Fatalf("nil should return nil, got %v", lines)
	}
}

func TestMapBool_True(t *testing.T) {
	m := map[string]any{"flag": true}
	if !mapBool(m, "flag") {
		t.Fatal("should be true")
	}
}

func TestMapBool_Missing(t *testing.T) {
	if mapBool(map[string]any{}, "flag") {
		t.Fatal("missing key should return false")
	}
}

func TestListActions_HTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/vps/v1/virtual-machines/vm99/actions" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[
		  {"id":1,"name":"start","state":"completed","created_at":"2025-03-01T10:00:00Z","updated_at":"2025-03-01T10:00:05Z"},
		  {"id":2,"name":"stop","state":"completed","created_at":"2025-03-02T10:00:00Z","updated_at":"2025-03-02T10:00:05Z"}
		]}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	list, err := c.ListActions(context.Background(), "vm99")
	if err != nil {
		t.Fatalf("ListActions: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(list))
	}
	if list[0].Name != "start" || list[1].Name != "stop" {
		t.Fatalf("names: %v %v", list[0].Name, list[1].Name)
	}
}

func TestListFirewalls_HTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":1,"name":"fw1","is_synced":true,"created_at":"2025-03-01T10:00:00Z","updated_at":"2025-03-01T10:00:00Z"}]}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	list, err := c.ListFirewalls(context.Background())
	if err != nil {
		t.Fatalf("ListFirewalls: %v", err)
	}
	if len(list) != 1 || list[0].Name != "fw1" {
		t.Fatalf("firewalls: %+v", list)
	}
}

func TestListPublicKeys_HTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":5,"name":"work-key","key":"ssh-ed25519 AAAA..."}]}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	list, err := c.ListPublicKeys(context.Background())
	if err != nil {
		t.Fatalf("ListPublicKeys: %v", err)
	}
	if len(list) != 1 || list[0].ID != 5 {
		t.Fatalf("pubkeys: %+v", list)
	}
}

func TestListDockerProjects_HTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/vps/v1/virtual-machines/vm1/docker" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[
		  {"name":"webapp","state":"running","services":2,"created_at":"2025-03-01T10:00:00Z"},
		  {"name":"worker","state":"stopped","services":1,"created_at":"2025-03-01T10:00:00Z"}
		]}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	list, err := c.ListDockerProjects(context.Background(), "vm1")
	if err != nil {
		t.Fatalf("ListDockerProjects: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 projects, got %d", len(list))
	}
	if list[0].Name != "webapp" || list[0].State != "running" {
		t.Fatalf("project 0: %+v", list[0])
	}
}

func TestListSubscriptions_HTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{
		  "id":"sub-1","name":"KVM 2","status":"active",
		  "billing_period":1,"billing_period_unit":"month",
		  "currency_code":"EUR","total_price":499,"renewal_price":499,
		  "is_auto_renewed":true,
		  "created_at":"2025-01-01T00:00:00Z",
		  "expires_at":"2025-02-01T00:00:00Z",
		  "next_billing_at":"2025-02-01T00:00:00Z"
		}]}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	list, err := c.ListSubscriptions(context.Background())
	if err != nil {
		t.Fatalf("ListSubscriptions: %v", err)
	}
	if len(list) != 1 || list[0].ID != "sub-1" {
		t.Fatalf("subs: %+v", list)
	}
	if list[0].TotalPrice != 499 || !list[0].IsAutoRenewed {
		t.Fatalf("details: %+v", list[0])
	}
}
