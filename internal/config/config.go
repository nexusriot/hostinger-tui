package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const AppName = "hostinger-tui"

// SSHOpts is shared between the global SSH section and per-VM overrides.
type SSHOpts struct {
	User       string `json:"user,omitempty"`
	Port       int    `json:"port,omitempty"`
	IdentityFile string `json:"identity_file,omitempty"`
	JumpHost   string `json:"jump_host,omitempty"`  // -J value
	UseMosh    bool   `json:"use_mosh,omitempty"`
	ExtraArgs  []string `json:"extra_args,omitempty"`
}

// SavedView is a named filter the user can recall in the list screen.
type SavedView struct {
	Name   string `json:"name"`
	Filter string `json:"filter"`
	Sort   string `json:"sort,omitempty"`   // name|status|ip
}

type AppConfig struct {
	API struct {
		Token   string `json:"token"`
		BaseURL string `json:"base_url"`
	} `json:"api"`

	SSH SSHOpts `json:"ssh"`

	// Per-VM SSH overrides, keyed by VM id OR hostname.
	SSHByVM map[string]SSHOpts `json:"ssh_by_vm,omitempty"`

	UI struct {
		RefreshSeconds int  `json:"refresh_seconds,omitempty"` // 0 = disabled
		AutoRefresh    bool `json:"auto_refresh,omitempty"`
	} `json:"ui"`

	SavedViews []SavedView `json:"saved_views,omitempty"`
}

func Dir() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, AppName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", AppName), nil
}

func EnsureDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func DefaultConfigPath() (string, error) {
	dir, err := EnsureDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func Load(path string) (AppConfig, error) {
	var cfg AppConfig
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func Save(path string, cfg AppConfig) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// SSHFor returns the merged SSH options for a VM (per-VM override layered on
// top of the global defaults). Keys tried in order: vm id, then hostname.
func (c AppConfig) SSHFor(vmID, hostname string) SSHOpts {
	out := c.SSH
	for _, k := range []string{vmID, hostname} {
		if k == "" {
			continue
		}
		if ov, ok := c.SSHByVM[k]; ok {
			if ov.User != "" {
				out.User = ov.User
			}
			if ov.Port != 0 {
				out.Port = ov.Port
			}
			if ov.IdentityFile != "" {
				out.IdentityFile = ov.IdentityFile
			}
			if ov.JumpHost != "" {
				out.JumpHost = ov.JumpHost
			}
			if ov.UseMosh {
				out.UseMosh = true
			}
			if len(ov.ExtraArgs) > 0 {
				out.ExtraArgs = append(out.ExtraArgs, ov.ExtraArgs...)
			}
			break
		}
	}
	return out
}
