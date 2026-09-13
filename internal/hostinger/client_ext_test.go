package hostinger

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormalizeFirewallRule(t *testing.T) {
	cases := []struct {
		inProto, inSrc     string
		wantProto, wantSrc string
	}{
		{"tcp", "anywhere", "TCP", "any"},
		{"udp", "ipv4", "UDP", "custom"},
		{"icmp", "ipv6", "ICMP", "custom"},
		{"https", "custom", "HTTPS", "custom"},
		{"mysql", "any", "MySQL", "any"},
		{"", "", "any", "any"},
		{"TCP", "any", "TCP", "any"},
	}
	for _, c := range cases {
		gotP, gotS := normalizeFirewallRule(c.inProto, c.inSrc)
		if gotP != c.wantProto || gotS != c.wantSrc {
			t.Errorf("normalize(%q,%q) = (%q,%q), want (%q,%q)",
				c.inProto, c.inSrc, gotP, gotS, c.wantProto, c.wantSrc)
		}
	}
}

func TestCreateFirewallRule_NormalizesBody(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"id":1,"action":"allow","protocol":"TCP","port":"22","source":"any"}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	if _, err := c.CreateFirewallRule(context.Background(), 7, "tcp", "22", "anywhere", ""); err != nil {
		t.Fatalf("CreateFirewallRule: %v", err)
	}
	if got["protocol"] != "TCP" {
		t.Errorf("protocol not normalized: %v", got["protocol"])
	}
	if got["source"] != "any" {
		t.Errorf("source not normalized: %v", got["source"])
	}
}

func TestDecodeMetrics_Series(t *testing.T) {
	body := `{
	  "cpu_usage": {"unit":"%","usage":{"1742269600":1.0,"1742269800":3.0,"1742269700":2.0}}
	}`
	m := decodeMetrics(mustJSON(t, body).(map[string]any))
	if len(m.CPUSeries) != 3 {
		t.Fatalf("want 3 cpu points, got %d", len(m.CPUSeries))
	}
	// Series must be time-ordered ascending.
	if !(m.CPUSeries[0].T.Before(m.CPUSeries[1].T) && m.CPUSeries[1].T.Before(m.CPUSeries[2].T)) {
		t.Fatalf("series not sorted: %+v", m.CPUSeries)
	}
	if m.CPUSeries[2].V != 3.0 {
		t.Fatalf("latest cpu value: %v", m.CPUSeries[2].V)
	}
}

func TestDecodeDNSRecord(t *testing.T) {
	body := `{"name":"www","type":"A","ttl":14400,"records":[{"content":"1.2.3.4","is_disabled":false},{"content":"5.6.7.8","is_disabled":true}]}`
	r := decodeDNSRecord(mustJSON(t, body).(map[string]any))
	if r.Name != "www" || r.Type != "A" || r.TTL != 14400 {
		t.Fatalf("record: %+v", r)
	}
	if len(r.Records) != 2 || r.Records[0].Content != "1.2.3.4" || !r.Records[1].IsDisabled {
		t.Fatalf("values: %+v", r.Records)
	}
}

func TestListPaged_WalksPages(t *testing.T) {
	// Page 1 returns a full page of 50; page 2 returns 3 (short → stop).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		w.Header().Set("Content-Type", "application/json")
		switch page {
		case "1":
			w.Write([]byte(pageJSON(50)))
		case "2":
			w.Write([]byte(pageJSON(3)))
		default:
			t.Errorf("unexpected page %q", page)
			w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	items, err := c.listPaged(context.Background(), "/some/list")
	if err != nil {
		t.Fatalf("listPaged: %v", err)
	}
	if len(items) != 53 {
		t.Fatalf("want 53 items across 2 pages, got %d", len(items))
	}
}

func pageJSON(n int) string {
	s := "["
	for i := 0; i < n; i++ {
		if i > 0 {
			s += ","
		}
		s += fmt.Sprintf(`{"id":%d}`, i)
	}
	return s + "]"
}

// A purchase must never be replayed: a retry after the order was already
// accepted behind a 5xx or a dropped connection would bill the user twice.
func TestPurchaseVM_NotRetried(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	if _, err := c.PurchaseVM(context.Background(), "item-1", 0, VMSetup{TemplateID: 1, DataCenterID: 2}); err == nil {
		t.Fatal("expected the 500 to surface as an error")
	}
	if attempts != 1 {
		t.Fatalf("purchase POST was sent %d times, want exactly 1", attempts)
	}
}

// Other calls keep their retry behaviour.
func TestDo_StillRetriesOn5xx(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "tok"})
	var out any
	if err := c.do(context.Background(), http.MethodGet, "/test", nil, &out); err != nil {
		t.Fatalf("expected success after retries: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}
