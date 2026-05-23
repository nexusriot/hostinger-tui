package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/nexusriot/hostinger-tui/internal/config"
	"github.com/nexusriot/hostinger-tui/internal/hostinger"
	"github.com/nexusriot/hostinger-tui/internal/tui"
)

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

	var cfg config.AppConfig
	if _, err := os.Stat(cfgPath); err == nil {
		c, err := config.Load(cfgPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "failed to load config:", err)
			os.Exit(1)
		}
		cfg = c
	}

	// ENV overrides config
	if t := os.Getenv("HAPI_API_TOKEN"); t != "" {
		cfg.API.Token = t
	} else if t := os.Getenv("HOSTINGER_API_KEY"); t != "" {
		cfg.API.Token = t
	}
	if b := os.Getenv("HOSTINGER_API_BASE_URL"); b != "" {
		cfg.API.BaseURL = b
	}
	if cfg.API.BaseURL == "" {
		cfg.API.BaseURL = "https://developers.hostinger.com"
	}
	if u := os.Getenv("HOSTINGER_SSH_USER"); u != "" {
		cfg.SSH.User = u
	}
	if cfg.SSH.User == "" {
		cfg.SSH.User = "root"
	}

	if cfg.API.Token == "" {
		fmt.Fprintln(os.Stderr, "missing API token. Set HAPI_API_TOKEN or put it in ~/.config/hostinger-tui/config.json")
		os.Exit(2)
	}

	api := hostinger.NewClient(hostinger.Config{
		BaseURL: cfg.API.BaseURL,
		Token:   cfg.API.Token,
		Timeout: 20 * time.Second,
	})

	m := tui.NewModel(api, tui.Options{
		Cfg:     cfg,
		CfgPath: cfgPath,
	})

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}
