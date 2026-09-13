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
	setToken := flag.String("set-token", "", "Store the given API token in the OS keyring and exit")
	flag.Parse()

	if *setToken != "" {
		if err := config.StoreToken(*setToken); err != nil {
			fmt.Fprintln(os.Stderr, "failed to store token in keyring:", err)
			os.Exit(1)
		}
		fmt.Println("API token stored in OS keyring.")
		return
	}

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
	// Remember what the file itself holds, so that saving settings later never
	// spills an env/keyring token into config.json.
	fileToken := cfg.API.Token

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

	// Last resort: the OS keyring (set with `hostinger-tui -set-token <token>`).
	if cfg.API.Token == "" {
		cfg.API.Token = config.TokenFromKeyring()
	}

	if cfg.API.Token == "" {
		fmt.Fprintln(os.Stderr, "missing API token. Set HAPI_API_TOKEN, store it with `hostinger-tui -set-token <token>`, or put it in ~/.config/hostinger-tui/config.json")
		os.Exit(2)
	}

	api := hostinger.NewClient(hostinger.Config{
		BaseURL: cfg.API.BaseURL,
		Token:   cfg.API.Token,
		Timeout: 20 * time.Second,
	})

	m := tui.NewModel(api, tui.Options{
		Cfg:       cfg,
		CfgPath:   cfgPath,
		FileToken: fileToken,
	})

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}
