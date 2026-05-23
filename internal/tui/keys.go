package tui

import "github.com/charmbracelet/bubbles/key"

type keyMap struct {
	Quit        key.Binding
	Refresh     key.Binding
	Start       key.Binding
	Stop        key.Binding
	Restart     key.Binding
	SSH         key.Binding
	Details     key.Binding
	Back        key.Binding
	Actions     key.Binding // open action menu
	Snapshots   key.Binding
	Backups     key.Binding
	Metrics     key.Binding
	ToggleAuto  key.Binding // toggle auto-refresh
	ToggleRaw   key.Binding // toggle raw JSON in details
	YankIP      key.Binding
	YankID      key.Binding
	SSHOpts     key.Binding // edit per-VM ssh override
	Views       key.Binding // saved views menu
	SaveView    key.Binding // save current filter as a view
	Confirm     key.Binding
	Cancel      key.Binding
	Up          key.Binding
	Down        key.Binding
}

func defaultKeys() keyMap {
	return keyMap{
		Quit:       key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Refresh:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Start:      key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "start")),
		Stop:       key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "stop")),
		Restart:    key.NewBinding(key.WithKeys("R"), key.WithHelp("R", "restart")),
		SSH:        key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "ssh")),
		Details:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "details")),
		Back:       key.NewBinding(key.WithKeys("esc", "backspace"), key.WithHelp("esc", "back")),
		Actions:    key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "actions")),
		Snapshots:  key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "snapshots")),
		Backups:    key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "backups")),
		Metrics:    key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "metrics")),
		ToggleAuto: key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "auto-refresh")),
		ToggleRaw:  key.NewBinding(key.WithKeys("J"), key.WithHelp("J", "raw json")),
		YankIP:     key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy ip")),
		YankID:     key.NewBinding(key.WithKeys("Y"), key.WithHelp("Y", "copy id")),
		SSHOpts:    key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "ssh opts")),
		Views:      key.NewBinding(key.WithKeys("V"), key.WithHelp("V", "views")),
		SaveView:   key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "save view")),
		Confirm:    key.NewBinding(key.WithKeys("enter", "y"), key.WithHelp("enter/y", "confirm")),
		Cancel:     key.NewBinding(key.WithKeys("esc", "n"), key.WithHelp("esc/n", "cancel")),
		Up:         key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:       key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
	}
}
