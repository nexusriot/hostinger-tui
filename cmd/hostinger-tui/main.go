package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nexusriot/hostinger-tui/internal/config"
	"github.com/nexusriot/hostinger-tui/internal/hostinger"
	"github.com/nexusriot/hostinger-tui/internal/tui"
)

type AppConfig struct {
	API struct {
		Token   string `json:"token"`
		BaseURL string `json:"base_url"`
	} `json:"api"`
	SSH struct {
		User string `json:"user"`
	} `json:"ssh"`
}

func loadConfig(path string) (AppConfig, error) {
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

func main() {
	cfgPathFlag := flag.String("config", "", "Path to config.json (default: ~/.config/hostinger-tui/config.json)")
	flag.Parse()

	cfgPath := *cfgPathFlag
	if cfgPath == "" {
		p, err := config.DefaultConfigPath()
		if err != nil {
			fmt.Fprintln(os.Stderr, "config path error:", err)
			os.Exit(1)
		}
		cfgPath = p
	}

	var cfg AppConfig
	if _, err := os.Stat(cfgPath); err == nil {
		c, err := loadConfig(cfgPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "failed to load config:", err)
			os.Exit(1)
		}
		cfg = c
	}

	// ENV overrides config
	token := os.Getenv("HAPI_API_TOKEN")
	if token == "" {
		token = os.Getenv("HOSTINGER_API_KEY")
	}
	if token == "" {
		token = cfg.API.Token
	}

	baseURL := os.Getenv("HOSTINGER_API_BASE_URL")
	if baseURL == "" {
		baseURL = cfg.API.BaseURL
	}
	if baseURL == "" {
		baseURL = "https://api.hostinger.com"
	}

	sshUser := os.Getenv("HOSTINGER_SSH_USER")
	if sshUser == "" {
		sshUser = cfg.SSH.User
	}
	if sshUser == "" {
		sshUser = "root"
	}

	if token == "" {
		fmt.Fprintln(os.Stderr, "missing API token. Set HAPI_API_TOKEN or put it in ~/.config/hostinger-tui/config.json")
		os.Exit(2)
	}

	api := hostinger.NewClient(hostinger.Config{
		BaseURL: baseURL,
		Token:   token,
		Timeout: 20 * time.Second,
	})

	m := tui.NewModel(api, tui.Options{
		SSHUser: sshUser,
	})

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}
