package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/nexusriot/hostinger-tui/internal/hostinger"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

type Options struct {
	SSHUser string
}

type screen int

const (
	screenList screen = iota
	screenDetails
)

type item struct {
	vm hostinger.VM
}

func (i item) Title() string {
	if i.vm.Hostname != "" {
		return i.vm.Hostname
	}
	if i.vm.ID != "" {
		return "VM " + i.vm.ID
	}
	return "(unknown VM)"
}

func (i item) Description() string {
	ip := i.vm.IP
	if ip == "" {
		ip = "no-ip"
	}
	st := i.vm.Status
	if st == "" {
		st = "unknown"
	}
	id := i.vm.ID
	if id == "" {
		id = "no-id"
	}
	return fmt.Sprintf("%s  •  %s  •  id=%s", ip, st, id)
}

func (i item) FilterValue() string {
	return i.vm.Hostname + " " + i.vm.ID + " " + i.vm.IP
}

type Model struct {
	api  *hostinger.Client
	opts Options

	keys   keyMap
	styles styles

	spin spinner.Model
	list list.Model

	width  int
	height int

	busy     bool
	statusLn string
	lastErr  error

	screen      screen
	detailsJSON string
}

func NewModel(c *hostinger.Client, opts Options) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot

	ls := list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
	ls.Title = "Hostinger VPS"
	ls.SetShowStatusBar(false)
	ls.SetFilteringEnabled(true)
	ls.SetShowHelp(false)

	return Model{
		api:    c,
		opts:   opts,
		keys:   defaultKeys(),
		styles: defaultStyles(),
		spin:   sp,
		list:   ls,
		screen: screenList,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, m.refreshCmd())
}

func (m Model) refreshCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()

		vms, err := m.api.ListVMs(ctx)
		if err != nil {
			return errMsg{err: err}
		}
		return vmsMsg{vms: vms}
	}
}

func (m Model) vmActionCmd(action, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()

		var err error
		switch action {
		case "start":
			err = m.api.StartVM(ctx, id)
		case "stop":
			err = m.api.StopVM(ctx, id)
		case "restart":
			err = m.api.RestartVM(ctx, id)
		default:
			err = fmt.Errorf("unknown action: %s", action)
		}
		if err != nil {
			return errMsg{err: err}
		}
		return actionDoneMsg{action: action, vmID: id}
	}
}

func (m Model) selected() (hostinger.VM, bool) {
	it := m.list.SelectedItem()
	if it == nil {
		return hostinger.VM{}, false
	}
	ii, ok := it.(item)
	if !ok {
		return hostinger.VM{}, false
	}
	if ii.vm.ID == "" {
		return hostinger.VM{}, false
	}
	return ii.vm, true
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.SetSize(msg.Width, msg.Height-4)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		cmds = append(cmds, cmd)

	case errMsg:
		m.lastErr = msg.err
		m.statusLn = ""
		m.busy = false

	case vmsMsg:
		m.lastErr = nil
		m.busy = false

		items := make([]list.Item, 0, len(msg.vms))
		for _, vm := range msg.vms {
			items = append(items, item{vm: vm})
		}
		m.list.SetItems(items)
		m.statusLn = fmt.Sprintf("loaded %d VM(s)", len(items))

	case actionDoneMsg:
		m.busy = false
		m.lastErr = nil
		m.statusLn = fmt.Sprintf("%s: %s", msg.action, msg.vmID)
		cmds = append(cmds, m.refreshCmd())
	}

	// Key handling
	switch m.screen {
	case screenList:
		if km, ok := msg.(tea.KeyMsg); ok {
			switch {
			case keyMatches(km, m.keys.Quit):
				return m, tea.Quit

			case keyMatches(km, m.keys.Refresh):
				m.busy = true
				m.lastErr = nil
				cmds = append(cmds, m.refreshCmd())

			case keyMatches(km, m.keys.Start):
				if vm, ok := m.selected(); ok {
					m.busy = true
					cmds = append(cmds, m.vmActionCmd("start", vm.ID))
				}

			case keyMatches(km, m.keys.Stop):
				if vm, ok := m.selected(); ok {
					m.busy = true
					cmds = append(cmds, m.vmActionCmd("stop", vm.ID))
				}

			case keyMatches(km, m.keys.Restart):
				if vm, ok := m.selected(); ok {
					m.busy = true
					cmds = append(cmds, m.vmActionCmd("restart", vm.ID))
				}

			case keyMatches(km, m.keys.SSH):
				if vm, ok := m.selected(); ok {
					cmds = append(cmds, m.sshCmd(vm))
				}

			case keyMatches(km, m.keys.Details):
				if vm, ok := m.selected(); ok {
					m.detailsJSON = prettyJSON(vm.Raw)
					m.screen = screenDetails
				}
			}
		}

		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		cmds = append(cmds, cmd)

	case screenDetails:
		if km, ok := msg.(tea.KeyMsg); ok {
			switch {
			case keyMatches(km, m.keys.Back), keyMatches(km, m.keys.Quit):
				m.screen = screenList
			}
		}
	}

	return m, tea.Batch(cmds...)
}

func (m Model) View() string {
	title := m.styles.Title.Render("Hostinger VPS Manager")
	if m.busy {
		title = title + "  " + m.spin.View()
	}

	var body string
	switch m.screen {
	case screenList:
		body = m.list.View()
	case screenDetails:
		body = m.styles.Box.Width(min(m.width-2, 120)).Render(m.detailsJSON)
	}

	footer := ""
	if m.lastErr != nil {
		footer = m.styles.Error.Render("error: " + m.lastErr.Error())
	} else if m.statusLn != "" {
		footer = m.styles.Success.Render(m.statusLn)
	}

	helpLn := m.styles.Help.Render("r refresh • s start • x stop • R restart • e ssh • enter details • q quit")

	return joinLines(title, body, footer, helpLn)
}

func (m Model) sshCmd(vm hostinger.VM) tea.Cmd {
	return func() tea.Msg {
		target := vm.IP
		if target == "" && vm.Hostname != "" {
			target = vm.Hostname
		}
		if target == "" {
			return errMsg{err: fmt.Errorf("no IP/hostname available to ssh")}
		}

		user := m.opts.SSHUser
		if user == "" {
			user = "root"
		}

		cmd := exec.Command("ssh", fmt.Sprintf("%s@%s", user, target))
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Run(); err != nil {
			return errMsg{err: err}
		}
		return actionDoneMsg{action: "ssh-exited", vmID: vm.ID}
	}
}

func keyMatches(k tea.KeyMsg, b interface{ Keys() []string }) bool {
	for _, kk := range b.Keys() {
		if k.String() == kk {
			return true
		}
	}
	return false
}

func prettyJSON(v any) string {
	if v == nil {
		return "(no details)"
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprintf("failed to render json: %v", err)
	}
	return string(b)
}

func joinLines(lines ...string) string {
	out := ""
	first := true
	for _, s := range lines {
		if s == "" {
			continue
		}
		if !first {
			out += "\n"
		}
		out += s
		first = false
	}
	out += "\n"
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
