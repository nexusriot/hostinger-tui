package hostinger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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

func NewClient(cfg Config) *Client {
	to := cfg.Timeout
	if to <= 0 {
		to = 20 * time.Second
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = "https://api.hostinger.com"
	}
	return &Client{
		baseURL: base,
		token:   cfg.Token,
		httpc:   &http.Client{Timeout: to},
	}
}

func (c *Client) ListVMs(ctx context.Context) ([]VM, error) {
	var anyResp any
	if err := c.do(ctx, http.MethodGet, "/api/vps/v1/virtual-machines", nil, &anyResp); err != nil {
		return nil, err
	}

	items := extractItems(anyResp)
	vms := make([]VM, 0, len(items))
	for _, it := range items {
		vms = append(vms, decodeVM(it))
	}
	return vms, nil
}

func (c *Client) StartVM(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+id+"/start", nil, nil)
}

func (c *Client) StopVM(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+id+"/stop", nil, nil)
}

func (c *Client) RestartVM(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/api/vps/v1/virtual-machines/"+id+"/restart", nil, nil)
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpc.Do(req)
	if err != nil {
		return fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("api %s %s failed: status=%d body=%s", method, path, resp.StatusCode, strings.TrimSpace(string(data)))
	}

	if out == nil || len(data) == 0 {
		return nil
	}

	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode response: %w (body=%s)", err, string(data))
	}

	return nil
}

func extractItems(anyResp any) []map[string]any {
	if arr, ok := anyResp.([]any); ok {
		return toObjects(arr)
	}
	if m, ok := anyResp.(map[string]any); ok {
		if data, ok := m["data"].([]any); ok {
			return toObjects(data)
		}
		for _, k := range []string{"virtualMachines", "items", "result"} {
			if data, ok := m[k].([]any); ok {
				return toObjects(data)
			}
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

func decodeVM(m map[string]any) VM {
	getStr := func(keys ...string) string {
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
				}
			}
		}
		return ""
	}

	id := getStr("id", "virtualMachineId", "vmId")
	hostname := getStr("hostname", "name", "label", "serverName")
	status := strings.ToLower(getStr("status", "state", "powerState"))

	ip := ""
	for _, k := range []string{"ip", "ipAddress", "publicIp", "ipv4"} {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				ip = s
				break
			}
		}
	}
	if ip == "" {
		// nested: { ipAddresses: [{address:"1.2.3.4"}] }
		if v, ok := m["ipAddresses"]; ok {
			if arr, ok := v.([]any); ok && len(arr) > 0 {
				if o, ok := arr[0].(map[string]any); ok {
					if s, ok := o["address"].(string); ok {
						ip = s
					}
				}
			}
		}
	}

	return VM{
		ID:       id,
		Hostname: hostname,
		Status:   status,
		IP:       ip,
		Raw:      m,
	}
}
