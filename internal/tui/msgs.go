package tui

import "github.com/nexusriot/hostinger-tui/internal/hostinger"

type errMsg struct{ err error }
type vmsMsg struct{ vms []hostinger.VM }

type actionDoneMsg struct {
	action string
	vmID   string
}
