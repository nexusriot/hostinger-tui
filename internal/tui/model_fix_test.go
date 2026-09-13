package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/nexusriot/hostinger-tui/internal/config"
	"github.com/nexusriot/hostinger-tui/internal/hostinger"
)

func newTestModel(t *testing.T, cfg config.AppConfig) Model {
	t.Helper()
	api := hostinger.NewClient(hostinger.Config{BaseURL: "http://127.0.0.1:1", Token: "x"})
	m := NewModel(api, Options{Cfg: cfg})
	m.width, m.height = 120, 40
	return m
}

func pressKey(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// The list is rendered newest-first; the restore target must be the row the
// user actually highlighted, not the same index into the API's own ordering.
func TestBackups_SelectionMatchesRenderedOrder(t *testing.T) {
	m := newTestModel(t, config.AppConfig{})
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	// Deliberately oldest-first, the opposite of how the screen renders them.
	in := []hostinger.Backup{
		{ID: 1, CreatedAt: base},
		{ID: 2, CreatedAt: base.Add(24 * time.Hour)},
		{ID: 3, CreatedAt: base.Add(48 * time.Hour)},
	}
	mm, _ := m.Update(backupsMsg{vmID: "1", list: in})
	m = mm.(Model)

	if got := m.backups[0].ID; got != 3 {
		t.Fatalf("stored order must be newest-first, got id=%d first", got)
	}
	// Move to the second rendered row and restore it.
	m.screen = screenBackups
	mm, _ = m.Update(pressKey("j"))
	m = mm.(Model)
	mm, _ = m.Update(pressKey("r"))
	m = mm.(Model)

	if m.screen != screenConfirm || m.confirmKind != confirmRestoreBackup {
		t.Fatalf("expected restore confirmation, got screen=%v kind=%v", m.screen, m.confirmKind)
	}
	if got := m.backups[m.backupIdx].ID; got != 2 {
		t.Fatalf("highlighted row is backup 2, but restore targets id=%d", got)
	}
}

// A token that came from the environment or the OS keyring must never be
// written into config.json by an in-app settings save.
func TestSaveCfg_DoesNotPersistNonFileToken(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	var cfg config.AppConfig
	cfg.API.Token = "secret-from-keyring"
	cfg.API.BaseURL = "https://developers.hostinger.com"

	m := newTestModel(t, cfg)
	m.opts.CfgPath = path
	m.opts.FileToken = "" // nothing was in the file
	m.saveCfg()

	loaded, err := config.Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.API.Token != "" {
		t.Fatalf("token leaked to disk: %q", loaded.API.Token)
	}
	if loaded.API.BaseURL != cfg.API.BaseURL {
		t.Fatalf("rest of the config must survive, got base_url=%q", loaded.API.BaseURL)
	}
	if b, err := os.ReadFile(path); err == nil && len(b) == 0 {
		t.Fatal("config file is empty")
	}
}

// A token that genuinely lives in config.json must be preserved on save.
func TestSaveCfg_KeepsFileToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	var cfg config.AppConfig
	cfg.API.Token = "from-file"

	m := newTestModel(t, cfg)
	m.opts.CfgPath = path
	m.opts.FileToken = "from-file"
	m.saveCfg()

	loaded, err := config.Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.API.Token != "from-file" {
		t.Fatalf("file token must be kept, got %q", loaded.API.Token)
	}
}

// 'q' is text while a form or a filter is open — it must not quit the app.
func TestQuitKey_NotWhileTyping(t *testing.T) {
	t.Run("docker create form", func(t *testing.T) {
		m := newTestModel(t, config.AppConfig{})
		m.screen = screenDocker
		m.dockerCreating = true
		m.dcInputs[0].Focus()

		mm, cmd := m.Update(pressKey("q"))
		if isQuit(cmd) {
			t.Fatal("'q' quit the app from the docker create form")
		}
		if got := mm.(Model).dcInputs[0].Value(); got != "q" {
			t.Fatalf("'q' should have been typed into the form, value=%q", got)
		}
	})

	t.Run("template picker filter", func(t *testing.T) {
		m := newTestModel(t, config.AppConfig{})
		m.templates = []hostinger.Template{{ID: 1, Name: "Ubuntu 24.04"}}
		m.populateTemplatePicker()
		m.screen = screenTemplatePicker
		mm, _ := m.Update(pressKey("/")) // enter filter mode
		m = mm.(Model)
		if m.templatePicker.FilterState() != list.Filtering {
			t.Fatalf("expected filtering state, got %v", m.templatePicker.FilterState())
		}
		if _, cmd := m.Update(pressKey("q")); isQuit(cmd) {
			t.Fatal("'q' quit the app while filtering the template picker")
		}
	})

	t.Run("still quits from a read-only screen", func(t *testing.T) {
		m := newTestModel(t, config.AppConfig{})
		m.screen = screenDocker
		if _, cmd := m.Update(pressKey("q")); !isQuit(cmd) {
			t.Fatal("'q' should quit from the docker list")
		}
	})
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

// Toggling auto-refresh off and on must leave exactly one live ticker.
func TestAutoRefresh_TickerDoesNotMultiply(t *testing.T) {
	var cfg config.AppConfig
	cfg.UI.AutoRefresh = true
	cfg.UI.RefreshSeconds = 30
	m := newTestModel(t, cfg)
	m.opts.CfgPath = "" // keep saveCfg a no-op

	gen0 := m.tickGen
	// Toggle off, then on, while gen0's tick is still in flight.
	mm, _ := m.Update(pressKey("A"))
	m = mm.(Model)
	mm, _ = m.Update(pressKey("A"))
	m = mm.(Model)
	if !m.autoRefresh {
		t.Fatal("auto-refresh should be back on")
	}
	if m.tickGen == gen0 {
		t.Fatal("generation must advance when auto-refresh is toggled")
	}

	// The stale tick must be dropped, producing no follow-up command at all.
	if _, cmd := m.Update(tickMsg{t: time.Now(), gen: gen0}); cmd != nil {
		t.Fatal("a tick from a superseded generation must not re-arm the ticker")
	}
	// The current generation still ticks.
	if _, cmd := m.Update(tickMsg{t: time.Now(), gen: m.tickGen}); cmd == nil {
		t.Fatal("the current generation must keep ticking")
	}
}

// Applying a saved view must not silently hide which VMs are selected for a
// bulk power action.
func TestApplySavedFilter_KeepsSelectionMarks(t *testing.T) {
	m := newTestModel(t, config.AppConfig{})
	vms := []hostinger.VM{
		{ID: "1", Hostname: "web-1", State: "running"},
		{ID: "2", Hostname: "web-2", State: "running"},
	}
	m.setVMItems(vms)
	m.selectedVMs["2"] = true

	applySavedFilter(&m.list, m.vms, m.styles, "web", m.selectedVMs)

	items := m.list.Items()
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0].(item).marked {
		t.Error("web-1 is not selected but is marked")
	}
	if !items[1].(item).marked {
		t.Error("web-2 is selected but lost its mark after applying a view")
	}
}

// A poll reply that arrives after its action was resolved must not re-poll
// action id 0.
func TestActionPoll_StaleReplyDoesNotRepoll(t *testing.T) {
	m := newTestModel(t, config.AppConfig{})
	m.pollingActionID = 0 // already resolved
	m.pollingVMID = "1"
	m.pollingActionName = "start"

	_, cmd := m.Update(actionPollMsg{action: hostinger.ActionRecord{ID: 7, State: "pending"}})
	if cmd != nil {
		t.Fatal("a stale poll reply must not schedule another poll")
	}
}

// A confirm that has nothing to dispatch must not leave the spinner running.
func TestConfirm_NoCommandLeavesNoSpinner(t *testing.T) {
	m := newTestModel(t, config.AppConfig{})
	m.screen = screenConfirm
	m.prevScrn = screenBackups
	m.confirmKind = confirmRestoreBackup
	m.backups = nil // nothing to restore

	mm, _ := m.Update(pressKey("y"))
	if mm.(Model).busy {
		t.Fatal("spinner left running by a confirm that dispatched nothing")
	}
}

// sshArgs must honour the per-VM override layered on the global defaults.
func TestSSHArgs_UsesPerVMOverride(t *testing.T) {
	var cfg config.AppConfig
	cfg.SSH = config.SSHOpts{User: "root", Port: 22}
	cfg.SSHByVM = map[string]config.SSHOpts{
		"17923": {User: "deploy", Port: 2222},
	}
	m := newTestModel(t, cfg)

	bin, args, err := m.sshArgs(hostinger.VM{ID: "17923", Hostname: "srv.example", IP: "1.2.3.4"})
	if err != nil {
		t.Fatalf("sshArgs: %v", err)
	}
	if bin != "ssh" {
		t.Fatalf("bin = %q, want ssh", bin)
	}
	want := []string{"-p", "2222", "deploy@1.2.3.4"}
	if len(args) != len(want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("args = %v, want %v", args, want)
		}
	}
}

func TestSSHArgs_NoTarget(t *testing.T) {
	m := newTestModel(t, config.AppConfig{})
	if _, _, err := m.sshArgs(hostinger.VM{ID: "1"}); err == nil {
		t.Fatal("expected an error when there is no IP or hostname")
	}
}

// A destructive action and the reload that follows it must be dispatched as one
// ordered command, not as two batched ones — batched, the refetch races the
// mutation and redisplays the row that was just deleted.
func TestConfirm_MutationAndReloadAreOrdered(t *testing.T) {
	cases := []struct {
		name  string
		setup func(m *Model)
	}{
		{"delete firewall", func(m *Model) {
			m.prevScrn = screenFirewall
			m.confirmKind = confirmDeleteFirewall
			m.selFirewall = hostinger.FirewallGroup{ID: 3, Name: "web"}
		}},
		{"delete firewall rule", func(m *Model) {
			m.prevScrn = screenFirewallRules
			m.confirmKind = confirmDeleteFirewallRule
			m.selFirewall = hostinger.FirewallGroup{ID: 3, Rules: []hostinger.FirewallRule{{ID: 9}}}
		}},
		{"delete public key", func(m *Model) {
			m.prevScrn = screenPubKeys
			m.confirmKind = confirmDeletePubKey
			m.pubKeys = []hostinger.PublicKey{{ID: 1, Name: "laptop"}}
		}},
		{"delete post-install script", func(m *Model) {
			m.prevScrn = screenPostInstall
			m.confirmKind = confirmDeletePostInstall
			m.postInstall = []hostinger.PostInstallScript{{ID: 1, Name: "setup"}}
		}},
		{"delete payment method", func(m *Model) {
			m.prevScrn = screenBilling
			m.confirmKind = confirmDeletePayment
			m.paymentMethods = []hostinger.PaymentMethod{{ID: 1}}
		}},
		{"delete dns record", func(m *Model) {
			m.prevScrn = screenDNS
			m.confirmKind = confirmDeleteDNSRecord
			m.dnsDomain = "example.com"
			m.dnsRecords = []hostinger.DNSRecord{{Name: "@", Type: "A"}}
		}},
		{"reset dns zone", func(m *Model) {
			m.prevScrn = screenDNS
			m.confirmKind = confirmResetDNS
			m.dnsDomain = "example.com"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestModel(t, config.AppConfig{})
			m.screen = screenConfirm
			m.current = hostinger.VM{ID: "1", Hostname: "web"}
			tc.setup(&m)

			cmds := m.confirmCmds(m.current.ID)
			if len(cmds) != 1 {
				t.Fatalf("mutation and reload must be one ordered command, got %d", len(cmds))
			}
		})
	}
}

// msgTypeName reports the concrete type name of the message a command yields.
// tea.Sequence and tea.Batch are distinguished by sequenceMsg vs BatchMsg.
func msgTypeName(cmd tea.Cmd) string {
	if cmd == nil {
		return "<nil>"
	}
	return reflect.TypeOf(cmd()).Name()
}

// mutateThen must run the reload after the mutation, never alongside it.
func TestMutateThen_ReloadsAfterSuccess(t *testing.T) {
	mutate := func() tea.Msg { return statusMsg("deleted") }
	reloaded := false
	reload := func() tea.Msg { reloaded = true; return firewallsMsg{} }

	if name := msgTypeName(mutateThen(mutate, reload)); name != "sequenceMsg" {
		t.Fatalf("expected an ordered sequence, got %s", name)
	}
	if reloaded {
		t.Fatal("the reload ran before the sequence was handed to the runtime")
	}
}

// A failed mutation must not be followed by a reload: the reload's success
// message would clear the error the user needs to see.
func TestMutateThen_ShortCircuitsOnError(t *testing.T) {
	wantErr := fmt.Errorf("boom")
	mutate := func() tea.Msg { return errMsg{err: wantErr} }
	reload := func() tea.Msg {
		t.Fatal("reload must not run after a failed mutation")
		return nil
	}

	msg := mutateThen(mutate, reload)()
	em, ok := msg.(errMsg)
	if !ok {
		t.Fatalf("expected the error to surface, got %T", msg)
	}
	if em.err != wantErr {
		t.Fatalf("wrong error surfaced: %v", em.err)
	}
}
