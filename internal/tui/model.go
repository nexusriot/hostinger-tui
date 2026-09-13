package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nexusriot/hostinger-tui/internal/config"
	"github.com/nexusriot/hostinger-tui/internal/hostinger"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Options struct {
	Cfg     config.AppConfig
	CfgPath string

	// FileToken is the token as it is stored in config.json (empty when the
	// token came from the environment or the OS keyring). saveCfg writes this
	// value back so that a token held outside the config file is never
	// persisted to disk behind the user's back.
	FileToken string
}

type screen int

const (
	screenList screen = iota
	screenDetails
	screenConfirm
	screenActionMenu
	screenSnapshot
	screenBackups
	screenMetrics
	screenInput
	screenSSHOpts
	screenViews
	screenTemplatePicker
	screenActions
	screenFirewall
	screenFirewallRules
	screenPubKeys
	screenBilling
	screenNameservers
	screenDocker
	screenDockerContainers
	screenDockerLogs
	screenPostInstall
	screenMonarx
	screenCatalog
	screenDomains
	screenDomainDetail
	screenDNS
	screenDNSSnapshots
)

type inputPurpose int

const (
	inpNone inputPurpose = iota
	inpHostname
	inpRootPassword
	inpPTR
	inpRecreatePassword // password after template is selected from picker
	inpRecoveryPassword
	inpSaveViewName
	inpFirewallName // new firewall group name
	inpPubKeyName   // first step of two-step pub-key add
	inpPanelPassword
	inpDomainAvailability // domain name (no tld) to check
	inpPurchasePassword   // root password during purchase/setup wizard
)

// pickPurpose tells the shared template picker what a selection means.
type pickPurpose int

const (
	pickRecreateTemplate pickPurpose = iota
	pickPurchasePrice
	pickPurchaseTemplate
	pickPurchaseDC
)

type confirmAction string

const (
	confirmStop               confirmAction = "stop"
	confirmRestart            confirmAction = "restart"
	confirmCreateSnapshot     confirmAction = "create-snapshot"
	confirmDeleteSnapshot     confirmAction = "delete-snapshot"
	confirmRestoreSnapshot    confirmAction = "restore-snapshot"
	confirmRestoreBackup      confirmAction = "restore-backup"
	confirmRecreate           confirmAction = "recreate"
	confirmRecoveryStop       confirmAction = "recovery-off"
	confirmDeleteFirewall     confirmAction = "delete-firewall"
	confirmDeleteFirewallRule confirmAction = "delete-firewall-rule"
	confirmAttachFirewall     confirmAction = "attach-firewall"
	confirmDetachFirewall     confirmAction = "detach-firewall"
	confirmSyncFirewall       confirmAction = "sync-firewall"
	confirmDeletePubKey       confirmAction = "delete-pubkey"
	confirmDeletePostInstall  confirmAction = "delete-postinstall"
	confirmInstallMonarx      confirmAction = "install-monarx"
	confirmUninstallMonarx    confirmAction = "uninstall-monarx"
	confirmDeletePayment      confirmAction = "delete-payment"
	confirmDefaultPayment     confirmAction = "default-payment"
	confirmDeleteDNSRecord    confirmAction = "delete-dns-record"
	confirmResetDNS           confirmAction = "reset-dns"
	confirmRestoreDNSSnapshot confirmAction = "restore-dns-snapshot"
	confirmPurchaseVM         confirmAction = "purchase-vm"
)

type item struct {
	vm     hostinger.VM
	styles styles
	marked bool
}

func (i item) Title() string {
	name := "(unknown VM)"
	if i.vm.Hostname != "" {
		name = i.vm.Hostname
	} else if i.vm.ID != "" {
		name = "VM " + i.vm.ID
	}
	if i.marked {
		return "✓ " + name
	}
	return name
}

func (i item) Description() string {
	ip := i.vm.IP
	if ip == "" {
		ip = "no-ip"
	}
	id := i.vm.ID
	if id == "" {
		id = "no-id"
	}
	state := i.styles.StyleStatus(i.vm.State)
	parts := []string{ip, state, "id=" + id}
	if i.vm.Region != "" {
		parts = append(parts, i.vm.Region)
	} else if i.vm.DataCenterID != 0 {
		parts = append(parts, fmt.Sprintf("dc=%d", i.vm.DataCenterID))
	}
	if i.vm.Plan != "" {
		parts = append(parts, i.vm.Plan)
	}
	return strings.Join(parts, "  •  ")
}

func (i item) FilterValue() string {
	return i.vm.Hostname + " " + i.vm.ID + " " + i.vm.IP + " " + i.vm.Region + " " + i.vm.Plan + " " + i.vm.State
}

type menuItem struct {
	label string
	key   string
}

func (m menuItem) Title() string       { return m.label }
func (m menuItem) Description() string { return "" }
func (m menuItem) FilterValue() string { return m.label }

type Model struct {
	api  *hostinger.Client
	opts Options
	cfg  config.AppConfig

	keys   keyMap
	styles styles

	spin spinner.Model
	list list.Model

	width, height int

	busy     bool
	statusLn string
	lastErr  error

	screen   screen
	prevScrn screen

	vms     []hostinger.VM
	current hostinger.VM

	// multi-select for bulk power actions on the list screen
	selectedVMs map[string]bool
	bulkIDs     []string // VMs targeted by the pending bulk confirm

	// details
	showRawJSON bool
	detailsVP   viewport.Model

	// confirm
	confirmKind   confirmAction
	confirmDetail string

	// action menu
	menu list.Model

	// snapshot (one per VM)
	snapshot    hostinger.Snapshot
	hasSnapshot bool

	// backups
	backups   []hostinger.Backup
	backupIdx int

	// metrics
	metrics       hostinger.Metrics
	metricsPeriod time.Duration // 1h / 6h / 24h / 7d

	// generic text input
	input    textinput.Model
	inputFor inputPurpose

	// stash for two-step recreate flow (template picker → password → confirm)
	pendingTemplateID   int
	pendingTemplateName string

	// ssh opts editor
	sshInputs    [5]textinput.Model
	sshFocus     int
	sshTargetKey string

	// saved views
	views list.Model

	// template picker
	templatePicker    list.Model
	templates         []hostinger.Template
	templatesLoaded   bool
	pendingOpenPicker bool // set by recreate flow; open picker when templates arrive

	// data-center lookup cache (id → DataCenter)
	dcByID            map[int]hostinger.DataCenter
	dataCentersLoaded bool

	// auto-refresh
	autoRefresh     bool
	refreshEverySec int
	tickGen         int // only ticks from this generation are honoured

	// action log (per-VM)
	vmActions  []hostinger.ActionRecord
	actionsIdx int

	// firewall
	firewalls       []hostinger.FirewallGroup
	firewallIdx     int
	selFirewall     hostinger.FirewallGroup // currently viewed group (rules screen)
	firewallRuleIdx int
	addingFWRule    bool
	fwRuleInputs    [4]textinput.Model // protocol, port, source, source_detail
	fwRuleFocus     int

	// public keys
	pubKeys       []hostinger.PublicKey
	pubKeyIdx     int
	pendingPKName string // carries name between two-step input
	addingPK      bool
	pkInputs      [2]textinput.Model // name, key content
	pkFocus       int

	// billing
	subscriptions  []hostinger.Subscription
	paymentMethods []hostinger.PaymentMethod
	billingTab     int // 0=subscriptions, 1=payment methods
	billingIdx     int

	// nameservers editor
	nsInputs [3]textinput.Model
	nsFocus  int

	// async action polling
	pollingActionID   int
	pollingVMID       string
	pollingActionName string

	// docker
	dockerProjects     []hostinger.DockerProject
	dockerProjectIdx   int
	selDockerProject   hostinger.DockerProject
	dockerContainers   []hostinger.DockerContainer
	dockerContainerIdx int
	dockerLogs         []string
	dockerLogsVP       viewport.Model

	// docker create form
	dockerCreating bool
	dcInputs       [3]textinput.Model // project name, compose file path, environment
	dcFocus        int

	// firewall rule edit (reuses fwRuleInputs); 0 = adding, >0 = editing rule id
	editingFWRuleID int

	// post-install scripts
	postInstall    []hostinger.PostInstallScript
	postInstallIdx int
	piEditing      bool
	piEditID       int                // 0 = creating, >0 = editing
	piInputs       [2]textinput.Model // name, content
	piFocus        int

	// malware scanner (monarx)
	monarx hostinger.MonarxStatus

	// catalog / purchase
	catalog    []hostinger.CatalogItem
	catalogIdx int

	// purchase / setup wizard state (drives the shared template picker)
	pickerPurpose   pickPurpose
	purchaseItem    hostinger.CatalogItem
	purchasePriceID string
	purchaseSetup   hostinger.VMSetup
	setupVMID       string // non-empty → flow provisions an existing VM via SetupVM

	// payment method selection in billing screen (reuses billingIdx)

	// domains
	domains      []hostinger.Domain
	domainIdx    int
	domainDetail hostinger.DomainDetail
	availability []hostinger.DomainAvailability

	// dns
	dnsDomain  string
	dnsRecords []hostinger.DNSRecord
	dnsIdx     int
	dnsSnaps   []hostinger.DNSSnapshot
	dnsSnapIdx int
}

func NewModel(c *hostinger.Client, opts Options) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot

	st := defaultStyles()

	ls := list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
	ls.Title = "Hostinger VPS"
	ls.SetShowStatusBar(false)
	ls.SetFilteringEnabled(true)
	ls.SetShowHelp(false)

	menu := list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
	menu.Title = "Actions"
	menu.SetShowStatusBar(false)
	menu.SetFilteringEnabled(false)
	menu.SetShowHelp(false)

	views := list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
	views.Title = "Saved views"
	views.SetShowStatusBar(false)
	views.SetFilteringEnabled(false)
	views.SetShowHelp(false)

	tplPicker := list.New([]list.Item{}, list.NewDefaultDelegate(), 0, 0)
	tplPicker.Title = "Select OS template"
	tplPicker.SetShowStatusBar(false)
	tplPicker.SetFilteringEnabled(true)
	tplPicker.SetShowHelp(false)

	in := textinput.New()
	in.CharLimit = 256
	in.Width = 40

	var sshIns [5]textinput.Model
	for i := range sshIns {
		ti := textinput.New()
		ti.CharLimit = 256
		ti.Width = 40
		sshIns[i] = ti
	}

	var fwRuleIns [4]textinput.Model
	fwRulePlaceholders := []string{"tcp", "22", "anywhere", "0.0.0.0/0 (optional)"}
	for i := range fwRuleIns {
		ti := textinput.New()
		ti.CharLimit = 256
		ti.Width = 40
		ti.Placeholder = fwRulePlaceholders[i]
		fwRuleIns[i] = ti
	}

	var pkIns [2]textinput.Model
	pkPlaceholders := []string{"key label (e.g. laptop)", "ssh-ed25519 AAAA…"}
	for i := range pkIns {
		ti := textinput.New()
		ti.CharLimit = 4096
		ti.Width = 60
		ti.Placeholder = pkPlaceholders[i]
		pkIns[i] = ti
	}

	var nsIns [3]textinput.Model
	nsPlaceholders := []string{"NS1 (required)", "NS2 (required)", "NS3 (optional)"}
	for i := range nsIns {
		ti := textinput.New()
		ti.CharLimit = 256
		ti.Width = 40
		ti.Placeholder = nsPlaceholders[i]
		nsIns[i] = ti
	}

	var dcIns [3]textinput.Model
	dcPlaceholders := []string{"project name (e.g. my-stack)", "compose file path (e.g. ~/docker-compose.yml)", "ENV=value;ENV2=value2 (optional)"}
	for i := range dcIns {
		ti := textinput.New()
		ti.CharLimit = 1024
		ti.Width = 60
		ti.Placeholder = dcPlaceholders[i]
		dcIns[i] = ti
	}

	var piIns [2]textinput.Model
	piPlaceholders := []string{"script name", "script path (e.g. ~/setup.sh)"}
	for i := range piIns {
		ti := textinput.New()
		ti.CharLimit = 4096
		ti.Width = 60
		ti.Placeholder = piPlaceholders[i]
		piIns[i] = ti
	}

	refresh := opts.Cfg.UI.RefreshSeconds
	if refresh <= 0 {
		refresh = 30
	}

	return Model{
		api:             c,
		opts:            opts,
		cfg:             opts.Cfg,
		keys:            defaultKeys(),
		styles:          st,
		spin:            sp,
		list:            ls,
		menu:            menu,
		views:           views,
		templatePicker:  tplPicker,
		input:           in,
		sshInputs:       sshIns,
		fwRuleInputs:    fwRuleIns,
		pkInputs:        pkIns,
		nsInputs:        nsIns,
		dcInputs:        dcIns,
		piInputs:        piIns,
		screen:          screenList,
		autoRefresh:     opts.Cfg.UI.AutoRefresh,
		refreshEverySec: refresh,
		detailsVP:       viewport.New(0, 0),
		metricsPeriod:   time.Hour,
		dcByID:          map[int]hostinger.DataCenter{},
		selectedVMs:     map[string]bool{},
	}
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spin.Tick, m.refreshCmd(), m.loadTemplatesCmd(), m.loadDataCentersCmd()}
	if m.autoRefresh {
		cmds = append(cmds, m.tickCmd())
	}
	return tea.Batch(cmds...)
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

func (m Model) pollActionCmd(vmID string, actionID int) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		time.Sleep(2 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		rec, err := api.GetAction(ctx, vmID, actionID)
		return actionPollMsg{action: rec, err: err}
	}
}

func (m Model) tickCmd() tea.Cmd {
	d := time.Duration(m.refreshEverySec) * time.Second
	if d <= 0 {
		d = 30 * time.Second
	}
	gen := m.tickGen
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg{t: t, gen: gen} })
}

func (m Model) vmActionCmd(action, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		var (
			act hostinger.ActionRecord
			err error
		)
		switch action {
		case "start":
			act, err = m.api.StartVM(ctx, id)
		case "stop":
			act, err = m.api.StopVM(ctx, id)
		case "restart":
			act, err = m.api.RestartVM(ctx, id)
		default:
			err = fmt.Errorf("unknown action: %s", action)
		}
		if err != nil {
			return errMsg{err: err}
		}
		return actionDoneMsg{action: action, vmID: id, actionID: act.ID}
	}
}

// bulkActionCmd applies a power action to several VMs sequentially and reports a
// single summary, then triggers a refresh. Per-action polling is skipped for
// bulk operations.
func (m Model) bulkActionCmd(action string, ids []string) tea.Cmd {
	api := m.api
	return tea.Sequence(
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(len(ids)+1)*40*time.Second)
			defer cancel()
			var ok, fail int
			for _, id := range ids {
				var err error
				switch action {
				case "start":
					_, err = api.StartVM(ctx, id)
				case "stop":
					_, err = api.StopVM(ctx, id)
				case "restart":
					_, err = api.RestartVM(ctx, id)
				}
				if err != nil {
					fail++
				} else {
					ok++
				}
			}
			if fail > 0 {
				return statusMsg(fmt.Sprintf("%s: %d ok, %d failed", action, ok, fail))
			}
			return statusMsg(fmt.Sprintf("%s: %d VM(s)", action, ok))
		},
		m.refreshCmd(),
	)
}

func (m Model) getVMDetailCmd(id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		vm, err := m.api.GetVM(ctx, id)
		if err != nil {
			return errMsg{err: err}
		}
		return vmDetailMsg{vm: vm}
	}
}

func (m Model) getSnapshotCmd(id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		s, err := m.api.GetSnapshot(ctx, id)
		if err != nil {
			if errors.Is(err, hostinger.ErrNoSnapshot) {
				return snapshotMsg{vmID: id, missing: true}
			}
			return errMsg{err: err}
		}
		return snapshotMsg{vmID: id, snap: s}
	}
}

func (m Model) listBackupsCmd(id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		bs, err := m.api.ListBackups(ctx, id)
		if err != nil {
			return errMsg{err: err}
		}
		return backupsMsg{vmID: id, list: bs}
	}
}

func (m Model) getMetricsCmd(id string) tea.Cmd {
	to := time.Now().UTC()
	from := to.Add(-m.metricsPeriod)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		mm, err := m.api.GetMetrics(ctx, id, from, to)
		if err != nil {
			return errMsg{err: err}
		}
		return metricsMsg{vmID: id, m: mm}
	}
}

func (m Model) loadTemplatesCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := m.api.ListTemplates(ctx)
		if err != nil {
			return errMsg{err: err}
		}
		return templatesMsg{list: list}
	}
}

func (m Model) loadDataCentersCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := m.api.ListDataCenters(ctx)
		if err != nil {
			return errMsg{err: err}
		}
		return dataCentersMsg{list: list}
	}
}

func (m Model) loadActionsCmd(vmID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := m.api.ListActions(ctx, vmID)
		if err != nil {
			return errMsg{err: err}
		}
		return actionsMsg{vmID: vmID, list: list}
	}
}

func (m Model) loadFirewallsCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := m.api.ListFirewalls(ctx)
		if err != nil {
			return errMsg{err: err}
		}
		return firewallsMsg{list: list}
	}
}

func (m Model) loadFirewallDetailCmd(id int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		fw, err := m.api.GetFirewall(ctx, id)
		if err != nil {
			return errMsg{err: err}
		}
		return firewallDetailMsg{fw: fw}
	}
}

func (m Model) loadPubKeysCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := m.api.ListPublicKeys(ctx)
		if err != nil {
			return errMsg{err: err}
		}
		return pubKeysMsg{list: list}
	}
}

func (m Model) loadBillingCmd() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		subs, err := m.api.ListSubscriptions(ctx)
		if err != nil {
			return errMsg{err: err}
		}
		methods, err := m.api.ListPaymentMethods(ctx)
		if err != nil {
			// non-fatal — show subs without payment methods
			methods = nil
		}
		return billingMsg{subs: subs, methods: methods}
	}
}

func (m Model) loadDockerCmd(vmID string) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := api.ListDockerProjects(ctx, vmID)
		if err != nil {
			return errMsg{err: err}
		}
		return dockerProjectsMsg{vmID: vmID, list: list}
	}
}

func (m Model) loadDockerDetailCmd(vmID, projectName string) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		proj, err := api.GetDockerProject(ctx, vmID, projectName)
		if err != nil {
			return errMsg{err: err}
		}
		containers, err := api.ListDockerContainers(ctx, vmID, projectName)
		if err != nil {
			containers = nil
		}
		return dockerDetailMsg{project: proj, containers: containers}
	}
}

func (m Model) loadDockerLogsCmd(vmID, projectName string) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		lines, err := api.GetDockerLogs(ctx, vmID, projectName)
		if err != nil {
			return errMsg{err: err}
		}
		return dockerLogsMsg{project: projectName, lines: lines}
	}
}

func (m Model) loadPostInstallCmd() tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		list, err := api.ListPostInstallScripts(ctx)
		if err != nil {
			return errMsg{err: err}
		}
		return postInstallMsg{list: list}
	}
}

func (m Model) loadMonarxCmd(vmID string) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		st, err := api.GetMonarx(ctx, vmID)
		if err != nil {
			return errMsg{err: err}
		}
		return monarxMsg{vmID: vmID, status: st}
	}
}

func (m Model) loadCatalogCmd() tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		list, err := api.ListCatalog(ctx)
		if err != nil {
			return errMsg{err: err}
		}
		// VPS plans only — that's all this TUI can provision.
		out := list[:0]
		for _, c := range list {
			if strings.EqualFold(c.Category, "VPS") {
				out = append(out, c)
			}
		}
		if len(out) == 0 {
			out = list
		}
		return catalogMsg{list: out}
	}
}

func (m Model) loadDomainsCmd() tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		list, err := api.ListDomains(ctx)
		if err != nil {
			return errMsg{err: err}
		}
		return domainsMsg{list: list}
	}
}

func (m Model) loadDomainDetailCmd(domain string) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		d, err := api.GetDomain(ctx, domain)
		if err != nil {
			return errMsg{err: err}
		}
		return domainDetailMsg{detail: d}
	}
}

func (m Model) loadDNSCmd(domain string) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		list, err := api.GetDNSRecords(ctx, domain)
		if err != nil {
			return errMsg{err: err}
		}
		return dnsMsg{domain: domain, list: list}
	}
}

func (m Model) loadDNSSnapshotsCmd(domain string) tea.Cmd {
	api := m.api
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		list, err := api.ListDNSSnapshots(ctx, domain)
		if err != nil {
			return errMsg{err: err}
		}
		return dnsSnapsMsg{domain: domain, list: list}
	}
}

func (m Model) selected() (hostinger.VM, bool) {
	it := m.list.SelectedItem()
	if it == nil {
		return hostinger.VM{}, false
	}
	ii, ok := it.(item)
	if !ok || ii.vm.ID == "" {
		return hostinger.VM{}, false
	}
	return ii.vm, true
}

func (m *Model) setVMItems(vms []hostinger.VM) {
	m.vms = vms
	items := make([]list.Item, 0, len(vms))
	for _, vm := range vms {
		items = append(items, item{vm: vm, styles: m.styles, marked: m.selectedVMs[vm.ID]})
	}
	m.list.SetItems(items)
}

// rebuildItems refreshes the list items in place (e.g. after a selection change)
// without re-fetching from the API.
func (m *Model) rebuildItems() {
	cur := m.list.Index()
	m.setVMItems(m.vms)
	m.list.Select(cur)
}

// selectedIDs returns the marked VM ids in list order.
func (m Model) selectedIDs() []string {
	var ids []string
	for _, vm := range m.vms {
		if m.selectedVMs[vm.ID] {
			ids = append(ids, vm.ID)
		}
	}
	return ids
}

func (m *Model) gotoConfirm(kind confirmAction, detail string) {
	m.prevScrn = m.screen
	m.confirmKind = kind
	m.confirmDetail = detail
	m.screen = screenConfirm
}

func (m *Model) gotoInput(p inputPurpose, prompt, placeholder string, secret bool) {
	m.prevScrn = m.screen
	m.input.Reset()
	m.input.Prompt = prompt + ": "
	m.input.Placeholder = placeholder
	if secret {
		m.input.EchoMode = textinput.EchoPassword
	} else {
		m.input.EchoMode = textinput.EchoNormal
	}
	m.input.Focus()
	m.inputFor = p
	m.screen = screenInput
}

func (m *Model) openActionMenu() {
	items := []list.Item{
		menuItem{label: "Recreate (reinstall OS)", key: "recreate"},
		menuItem{label: "Setup / provision VM", key: "setup"},
		menuItem{label: "Set root password", key: "set-password"},
		menuItem{label: "Set panel password", key: "set-panel-password"},
		menuItem{label: "Set hostname", key: "set-hostname"},
		menuItem{label: "Set PTR (reverse DNS)", key: "set-ptr"},
		menuItem{label: "Nameservers", key: "nameservers"},
		menuItem{label: "Start recovery mode", key: "recovery-on"},
		menuItem{label: "Stop recovery mode", key: "recovery-off"},
		menuItem{label: "Snapshot", key: "snapshot"},
		menuItem{label: "Backups", key: "backups"},
		menuItem{label: "Metrics", key: "metrics"},
		menuItem{label: "Action log", key: "actions"},
		menuItem{label: "Firewall groups", key: "firewall"},
		menuItem{label: "Public keys", key: "pubkeys"},
		menuItem{label: "Docker projects", key: "docker"},
		menuItem{label: "Malware scanner (Monarx)", key: "monarx"},
		menuItem{label: "Post-install scripts", key: "postinstall"},
		menuItem{label: "Edit SSH options", key: "ssh-opts"},
	}
	m.menu.SetItems(items)
	m.prevScrn = m.screen
	m.screen = screenActionMenu
}

func (m *Model) openSSHOpts(vm hostinger.VM) {
	key := vm.ID
	if key == "" {
		key = vm.Hostname
	}
	m.sshTargetKey = key
	cur := m.cfg.SSHFor(vm.ID, vm.Hostname)
	m.sshInputs[0].Placeholder = "user (e.g. root)"
	m.sshInputs[0].SetValue(cur.User)
	m.sshInputs[1].Placeholder = "port (e.g. 22)"
	if cur.Port > 0 {
		m.sshInputs[1].SetValue(strconv.Itoa(cur.Port))
	} else {
		m.sshInputs[1].SetValue("")
	}
	m.sshInputs[2].Placeholder = "identity file (~/.ssh/id_ed25519)"
	m.sshInputs[2].SetValue(cur.IdentityFile)
	m.sshInputs[3].Placeholder = "jump host (user@bastion)"
	m.sshInputs[3].SetValue(cur.JumpHost)
	m.sshInputs[4].Placeholder = "extra args (space-separated)"
	m.sshInputs[4].SetValue(strings.Join(cur.ExtraArgs, " "))
	m.sshFocus = 0
	for i := range m.sshInputs {
		m.sshInputs[i].Blur()
	}
	m.sshInputs[0].Focus()
	m.prevScrn = m.screen
	m.screen = screenSSHOpts
}

func (m *Model) openNameservers(vm hostinger.VM) {
	m.nsInputs[0].SetValue(vm.NS1)
	m.nsInputs[1].SetValue(vm.NS2)
	m.nsInputs[2].SetValue("")
	m.nsFocus = 0
	for i := range m.nsInputs {
		m.nsInputs[i].Blur()
	}
	m.nsInputs[0].Focus()
	m.prevScrn = m.screen
	m.screen = screenNameservers
}

func (m *Model) populateTemplatePicker() {
	items := make([]list.Item, 0, len(m.templates))
	for _, t := range m.templates {
		label := t.Name
		if t.Description != "" && t.Description != t.Name {
			label = t.Name + "  —  " + t.Description
		}
		items = append(items, menuItem{
			label: label,
			key:   strconv.Itoa(t.ID),
		})
	}
	m.templatePicker.SetItems(items)
}

func labelHead(label string) string {
	if idx := strings.Index(label, "  —  "); idx >= 0 {
		return label[:idx]
	}
	return label
}

// pickerSelect handles a chosen item in the shared template picker, dispatching
// on m.pickerPurpose to drive either the recreate or the purchase/setup wizard.
func (m *Model) pickerSelect(mi menuItem) []tea.Cmd {
	switch m.pickerPurpose {
	case pickRecreateTemplate:
		tplID, _ := strconv.Atoi(mi.key)
		m.pendingTemplateID = tplID
		m.pendingTemplateName = labelHead(mi.label)
		m.gotoInput(inpRecreatePassword, "Root password (min 12, blank = random)", "", true)
		return nil
	case pickPurchasePrice:
		m.purchasePriceID = mi.key
		m.pickerPurpose = pickPurchaseTemplate
		m.populateTemplatePicker()
		m.templatePicker.Title = "Select OS template"
		m.templatePicker.ResetSelected()
		return nil
	case pickPurchaseTemplate:
		m.purchaseSetup.TemplateID, _ = strconv.Atoi(mi.key)
		m.pendingTemplateName = labelHead(mi.label)
		m.pickerPurpose = pickPurchaseDC
		m.populateDCPicker()
		m.templatePicker.Title = "Select data center"
		m.templatePicker.ResetSelected()
		return nil
	case pickPurchaseDC:
		m.purchaseSetup.DataCenterID, _ = strconv.Atoi(mi.key)
		m.gotoInput(inpPurchasePassword, "Root password (min 12, blank = random)", "", true)
		return nil
	}
	return nil
}

func (m *Model) populatePricePicker(item hostinger.CatalogItem) {
	items := make([]list.Item, 0, len(item.Prices))
	for _, p := range item.Prices {
		label := p.Name
		if label == "" {
			label = p.ID
		}
		price := formatCents(p.Price, p.Currency)
		label = fmt.Sprintf("%s  —  %s", label, price)
		items = append(items, menuItem{label: label, key: p.ID})
	}
	m.templatePicker.SetItems(items)
}

func (m *Model) populateDCPicker() {
	dcs := make([]hostinger.DataCenter, 0, len(m.dcByID))
	for _, dc := range m.dcByID {
		dcs = append(dcs, dc)
	}
	sort.Slice(dcs, func(i, j int) bool { return dcs[i].ID < dcs[j].ID })
	items := make([]list.Item, 0, len(dcs))
	for _, dc := range dcs {
		label := dc.City
		if label == "" {
			label = dc.Name
		}
		if dc.Location != "" {
			label += "  —  " + dc.Location
		}
		items = append(items, menuItem{label: label, key: strconv.Itoa(dc.ID)})
	}
	m.templatePicker.SetItems(items)
}

func (m *Model) updateTemplatePicker(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		if m.templatePicker.FilterState() == list.Filtering {
			var cmd tea.Cmd
			m.templatePicker, cmd = m.templatePicker.Update(msg)
			return []tea.Cmd{cmd}
		}
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
			return nil
		case "enter":
			if mi, ok := m.templatePicker.SelectedItem().(menuItem); ok {
				return m.pickerSelect(mi)
			}
		}
	}
	var cmd tea.Cmd
	m.templatePicker, cmd = m.templatePicker.Update(msg)
	return []tea.Cmd{cmd}
}

func (m *Model) openViews() {
	items := make([]list.Item, 0, len(m.cfg.SavedViews))
	for _, v := range m.cfg.SavedViews {
		items = append(items, menuItem{label: v.Name + "  (" + v.Filter + ")", key: v.Name})
	}
	m.views.SetItems(items)
	m.prevScrn = m.screen
	m.screen = screenViews
}

func (m *Model) yank(s string) string {
	if s == "" {
		return "nothing to copy"
	}
	if err := clipboard.WriteAll(s); err != nil {
		return "clipboard: " + err.Error()
	}
	return "copied: " + s
}

func (m Model) saveCfg() {
	if m.opts.CfgPath == "" {
		return
	}
	// Never write back a token that wasn't in the file to begin with: it may
	// have come from the environment or the OS keyring.
	out := m.cfg
	out.API.Token = m.opts.FileToken
	_ = config.Save(m.opts.CfgPath, out)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.SetSize(msg.Width, msg.Height-4)
		m.menu.SetSize(msg.Width, msg.Height-4)
		m.views.SetSize(msg.Width, msg.Height-4)
		m.templatePicker.SetSize(msg.Width, msg.Height-4)
		m.detailsVP.Width = msg.Width - 4
		m.detailsVP.Height = msg.Height - 6
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		cmds = append(cmds, cmd)
	case tickMsg:
		// Drop ticks left over from a previous auto-refresh generation.
		if msg.gen == m.tickGen && m.autoRefresh {
			if m.screen == screenList {
				cmds = append(cmds, m.refreshCmd())
			}
			cmds = append(cmds, m.tickCmd())
		}
	case errMsg:
		m.lastErr = msg.err
		m.statusLn = ""
		m.busy = false
	case statusMsg:
		m.statusLn = string(msg)
		m.busy = false
		m.lastErr = nil
	case vmsMsg:
		m.lastErr = nil
		m.busy = false
		m.setVMItems(msg.vms)
		m.statusLn = fmt.Sprintf("loaded %d VM(s)", len(msg.vms))
	case vmDetailMsg:
		m.lastErr = nil
		m.busy = false
		m.current = msg.vm
		m.renderDetails()
	case snapshotMsg:
		m.lastErr = nil
		m.busy = false
		m.hasSnapshot = !msg.missing
		m.snapshot = msg.snap
	case backupsMsg:
		m.lastErr = nil
		m.busy = false
		// Sort once, here, so the rendered order and m.backupIdx always agree —
		// the restore target must be the row the user actually highlighted.
		m.backups = sortBackups(msg.list)
		if m.backupIdx >= len(m.backups) {
			m.backupIdx = 0
		}
	case metricsMsg:
		m.lastErr = nil
		m.busy = false
		m.metrics = msg.m
	case actionDoneMsg:
		m.busy = false
		m.lastErr = nil
		if msg.actionID > 0 {
			// Start async polling — don't refresh yet.
			m.pollingActionID = msg.actionID
			m.pollingVMID = msg.vmID
			m.pollingActionName = msg.action
			m.statusLn = fmt.Sprintf("⏳ polling %s …", msg.action)
			cmds = append(cmds, m.pollActionCmd(msg.vmID, msg.actionID))
		} else {
			m.statusLn = fmt.Sprintf("%s: %s", msg.action, msg.vmID)
			cmds = append(cmds, m.refreshCmd())
		}
	case actionPollMsg:
		if msg.err != nil {
			m.pollingActionID = 0
			m.lastErr = msg.err
			m.statusLn = ""
		} else {
			rec := msg.action
			switch rec.State {
			case "completed":
				m.pollingActionID = 0
				m.statusLn = fmt.Sprintf("✓ %s completed", m.pollingActionName)
				cmds = append(cmds, m.refreshCmd())
			case "failed":
				m.pollingActionID = 0
				m.lastErr = fmt.Errorf("action %s failed (id=%d)", m.pollingActionName, rec.ID)
				m.statusLn = ""
			default:
				// Still pending — poll again, unless this is a leftover reply
				// for an action that has already been resolved.
				if m.pollingActionID > 0 {
					m.statusLn = fmt.Sprintf("⏳ %s: %s …", m.pollingActionName, rec.State)
					cmds = append(cmds, m.pollActionCmd(m.pollingVMID, m.pollingActionID))
				}
			}
		}
	case templatesMsg:
		m.templatesLoaded = true
		m.templates = msg.list
		m.busy = false
		m.populateTemplatePicker()
		// Only open the picker if the recreate flow explicitly requested it.
		if m.pendingOpenPicker {
			m.pendingOpenPicker = false
			m.prevScrn = m.screen
			m.screen = screenTemplatePicker
		}
	case dataCentersMsg:
		m.dataCentersLoaded = true
		m.dcByID = make(map[int]hostinger.DataCenter, len(msg.list))
		for _, dc := range msg.list {
			m.dcByID[dc.ID] = dc
		}
		m.busy = false
		if m.screen == screenDetails {
			m.renderDetails()
		}
	case actionsMsg:
		m.busy = false
		m.vmActions = msg.list
		m.actionsIdx = 0
	case firewallsMsg:
		m.busy = false
		m.firewalls = msg.list
		m.firewallIdx = 0
	case firewallDetailMsg:
		m.busy = false
		m.selFirewall = msg.fw
		m.firewallRuleIdx = 0
		m.addingFWRule = false
	case pubKeysMsg:
		m.busy = false
		m.pubKeys = msg.list
		m.pubKeyIdx = 0
	case billingMsg:
		m.busy = false
		m.subscriptions = msg.subs
		m.paymentMethods = msg.methods
		m.billingIdx = 0
	case dockerProjectsMsg:
		m.busy = false
		m.dockerProjects = msg.list
		m.dockerProjectIdx = 0
	case dockerDetailMsg:
		m.busy = false
		m.selDockerProject = msg.project
		m.dockerContainers = msg.containers
		m.dockerContainerIdx = 0
		m.screen = screenDockerContainers
	case dockerLogsMsg:
		m.busy = false
		m.dockerLogs = msg.lines
		m.dockerLogsVP = viewport.New(m.width-4, m.height-6)
		m.dockerLogsVP.SetContent(strings.Join(msg.lines, "\n"))
		m.screen = screenDockerLogs
	case postInstallMsg:
		m.busy = false
		m.postInstall = msg.list
		if m.postInstallIdx >= len(m.postInstall) {
			m.postInstallIdx = 0
		}
	case monarxMsg:
		m.busy = false
		m.monarx = msg.status
	case catalogMsg:
		m.busy = false
		m.catalog = msg.list
		m.catalogIdx = 0
	case domainsMsg:
		m.busy = false
		m.domains = msg.list
		m.domainIdx = 0
	case domainDetailMsg:
		m.busy = false
		m.domainDetail = msg.detail
		m.screen = screenDomainDetail
	case availabilityMsg:
		m.busy = false
		m.availability = msg.list
	case dnsMsg:
		m.busy = false
		m.dnsDomain = msg.domain
		m.dnsRecords = msg.list
		m.dnsIdx = 0
		m.screen = screenDNS
	case dnsSnapsMsg:
		m.busy = false
		m.dnsSnaps = msg.list
		m.dnsSnapIdx = 0
		m.screen = screenDNSSnapshots
	}

	// ── Global key handlers ──────────────────────────────────────────────────
	// ctrl+c quits from every screen (emergency exit).
	// 'q' quits from any read-only display screen; it is intentionally blocked
	// on confirm (must respond explicitly) and on input/form screens (q is text).
	if km, ok := msg.(tea.KeyMsg); ok {
		key := km.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		isReadOnly := func() bool {
			switch m.screen {
			case screenActionMenu, screenSnapshot, screenBackups, screenMetrics,
				screenViews,
				screenActions, screenFirewall, screenBilling,
				screenDockerContainers,
				screenMonarx, screenCatalog, screenDomains, screenDomainDetail,
				screenDNS, screenDNSSnapshots:
				return true
			case screenTemplatePicker:
				// 'q' is filter text while the filter is being typed.
				return m.templatePicker.FilterState() != list.Filtering
			case screenDocker:
				return !m.dockerCreating
			case screenFirewallRules:
				return !m.addingFWRule
			case screenPubKeys:
				return !m.addingPK
			case screenPostInstall:
				return !m.piEditing
			case screenDockerLogs:
				return true
			}
			return false
		}
		if key == "q" && isReadOnly() {
			return m, tea.Quit
		}
	}

	switch m.screen {
	case screenList:
		cmds = append(cmds, m.updateList(msg)...)
	case screenDetails:
		cmds = append(cmds, m.updateDetails(msg)...)
	case screenConfirm:
		cmds = append(cmds, m.updateConfirm(msg)...)
	case screenActionMenu:
		cmds = append(cmds, m.updateActionMenu(msg)...)
	case screenSnapshot:
		cmds = append(cmds, m.updateSnapshot(msg)...)
	case screenBackups:
		cmds = append(cmds, m.updateBackups(msg)...)
	case screenMetrics:
		cmds = append(cmds, m.updateMetrics(msg)...)
	case screenInput:
		cmds = append(cmds, m.updateInput(msg)...)
	case screenSSHOpts:
		cmds = append(cmds, m.updateSSHOpts(msg)...)
	case screenViews:
		cmds = append(cmds, m.updateViews(msg)...)
	case screenTemplatePicker:
		cmds = append(cmds, m.updateTemplatePicker(msg)...)
	case screenActions:
		cmds = append(cmds, m.updateActions(msg)...)
	case screenFirewall:
		cmds = append(cmds, m.updateFirewall(msg)...)
	case screenFirewallRules:
		cmds = append(cmds, m.updateFirewallRules(msg)...)
	case screenPubKeys:
		cmds = append(cmds, m.updatePubKeys(msg)...)
	case screenBilling:
		cmds = append(cmds, m.updateBilling(msg)...)
	case screenNameservers:
		cmds = append(cmds, m.updateNameservers(msg)...)
	case screenDocker:
		cmds = append(cmds, m.updateDocker(msg)...)
	case screenDockerContainers:
		cmds = append(cmds, m.updateDockerContainers(msg)...)
	case screenDockerLogs:
		cmds = append(cmds, m.updateDockerLogs(msg)...)
	case screenPostInstall:
		cmds = append(cmds, m.updatePostInstall(msg)...)
	case screenMonarx:
		cmds = append(cmds, m.updateMonarx(msg)...)
	case screenCatalog:
		cmds = append(cmds, m.updateCatalog(msg)...)
	case screenDomains:
		cmds = append(cmds, m.updateDomains(msg)...)
	case screenDomainDetail:
		cmds = append(cmds, m.updateDomainDetail(msg)...)
	case screenDNS:
		cmds = append(cmds, m.updateDNS(msg)...)
	case screenDNSSnapshots:
		cmds = append(cmds, m.updateDNSSnapshots(msg)...)
	}

	return m, tea.Batch(cmds...)
}

func (m Model) View() string {
	title := m.styles.Title.Render("Hostinger VPS Manager")
	if m.busy {
		title = title + "  " + m.spin.View()
	} else if m.pollingActionID > 0 {
		title = title + "  " + m.spin.View() + m.styles.Hint.Render(fmt.Sprintf(" polling %s…", m.pollingActionName))
	}
	if m.autoRefresh && m.screen == screenList {
		title += m.styles.Hint.Render(fmt.Sprintf("  [auto-refresh %ds]", m.refreshEverySec))
	}

	var body, help string
	switch m.screen {
	case screenList:
		body = m.list.View()
		help = "r refresh • s start • x stop • R restart • e ssh • enter details • a actions • n snap • b backups • m metrics • space select • A auto • V views • $ billing • D domains • C catalog • y/Y copy • q quit"
	case screenDetails:
		body = m.viewDetails()
		help = "J raw json • n snap • b backups • m metrics • a actions • esc back"
	case screenConfirm:
		body = m.viewConfirm()
		help = "enter/y confirm • esc/n cancel"
	case screenActionMenu:
		body = m.menu.View()
		help = "enter pick • esc back"
	case screenSnapshot:
		body = m.viewSnapshot()
		help = "c create • r restore • d delete • R refresh • esc back"
	case screenBackups:
		body = m.viewBackups()
		help = "r restore • R refresh • ↑/↓ select • esc back"
	case screenMetrics:
		body = m.viewMetrics()
		help = "R refresh • [ shorter • ] longer period • esc back"
	case screenInput:
		body = m.viewInput()
		help = "enter confirm • esc cancel"
	case screenSSHOpts:
		body = m.viewSSHOpts()
		help = "tab next • enter save • esc cancel"
	case screenViews:
		body = m.views.View()
		help = "enter apply • d delete • esc back"
	case screenTemplatePicker:
		body = m.templatePicker.View()
		help = "enter select • / filter • esc back"
	case screenActions:
		body = m.viewActions()
		help = "R refresh • ↑/↓ scroll • esc back"
	case screenFirewall:
		body = m.viewFirewall()
		help = "enter rules • n new group • D delete group • esc back"
	case screenFirewallRules:
		body = m.viewFirewallRules()
		if m.addingFWRule {
			help = "tab next • enter save rule • esc cancel"
		} else {
			help = "n add • e edit • d delete • a attach • x detach • S sync • R refresh • esc back"
		}
	case screenPubKeys:
		body = m.viewPubKeys()
		if m.addingPK {
			help = "tab next • enter save • esc cancel"
		} else {
			help = "n add key • d delete • A attach to VM • R refresh • esc back"
		}
	case screenBilling:
		body = m.viewBilling()
		help = "tab subs/methods • r auto-renewal • m make default • D delete method • R refresh • esc back"
	case screenNameservers:
		body = m.viewNameservers()
		help = "tab next • enter save • esc cancel"
	case screenDocker:
		body = m.viewDocker()
		if m.dockerCreating {
			help = "tab next • enter create • esc cancel"
		} else {
			help = "enter containers • c create • s start • x stop • r restart • u update • D down • R refresh • esc back"
		}
	case screenDockerContainers:
		body = m.viewDockerContainers()
		help = "L logs • esc back"
	case screenDockerLogs:
		body = m.viewDockerLogs()
		help = "↑/↓ scroll • esc back"
	case screenPostInstall:
		body = m.viewPostInstall()
		if m.piEditing {
			help = "tab next • enter save • esc cancel"
		} else {
			help = "n new • e edit • d delete • R refresh • esc back"
		}
	case screenMonarx:
		body = m.viewMonarx()
		help = "i install • u uninstall • R refresh • esc back"
	case screenCatalog:
		body = m.viewCatalog()
		help = "↑/↓ select • enter purchase • R refresh • esc back"
	case screenDomains:
		body = m.viewDomains()
		help = "enter details • z dns • c check availability • R refresh • esc back"
	case screenDomainDetail:
		body = m.viewDomainDetail()
		help = "l toggle lock • p toggle privacy • z dns • R refresh • esc back"
	case screenDNS:
		body = m.viewDNS()
		help = "d delete record • x reset zone • s snapshots • R refresh • esc back"
	case screenDNSSnapshots:
		body = m.viewDNSSnapshots()
		help = "r restore • R refresh • ↑/↓ select • esc back"
	}

	footer := ""
	if m.lastErr != nil {
		footer = m.styles.Error.Render("error: " + m.lastErr.Error())
	} else if m.statusLn != "" {
		footer = m.styles.Success.Render(m.statusLn)
	}

	return joinLines(title, body, footer, m.styles.Help.Render(help))
}

func (m *Model) updateList(msg tea.Msg) []tea.Cmd {
	var cmds []tea.Cmd
	if km, ok := msg.(tea.KeyMsg); ok {
		if m.list.FilterState() == list.Filtering {
			var cmd tea.Cmd
			m.list, cmd = m.list.Update(msg)
			return append(cmds, cmd)
		}
		switch {
		case keyMatches(km, m.keys.Quit):
			return []tea.Cmd{tea.Quit}
		case keyMatches(km, m.keys.Refresh):
			m.busy = true
			m.lastErr = nil
			cmds = append(cmds, m.refreshCmd())
		case km.String() == " ":
			if vm, ok := m.selected(); ok {
				if m.selectedVMs[vm.ID] {
					delete(m.selectedVMs, vm.ID)
				} else {
					m.selectedVMs[vm.ID] = true
				}
				m.rebuildItems()
				m.statusLn = fmt.Sprintf("%d selected", len(m.selectedVMs))
			}
		case km.String() == "ctrl+a":
			for _, vm := range m.vms {
				m.selectedVMs[vm.ID] = true
			}
			m.rebuildItems()
			m.statusLn = fmt.Sprintf("%d selected", len(m.selectedVMs))
		case keyMatches(km, m.keys.Start):
			if ids := m.selectedIDs(); len(ids) > 0 {
				m.busy = true
				m.selectedVMs = map[string]bool{}
				cmds = append(cmds, m.bulkActionCmd("start", ids))
			} else if vm, ok := m.selected(); ok {
				m.busy = true
				cmds = append(cmds, m.vmActionCmd("start", vm.ID))
			}
		case keyMatches(km, m.keys.Stop):
			if ids := m.selectedIDs(); len(ids) > 0 {
				m.bulkIDs = ids
				m.gotoConfirm(confirmStop, fmt.Sprintf("Stop %d selected VM(s)?", len(ids)))
			} else if vm, ok := m.selected(); ok {
				m.current = vm
				m.bulkIDs = nil
				m.gotoConfirm(confirmStop, "Stop "+vm.Hostname+" ("+vm.ID+")?")
			}
		case keyMatches(km, m.keys.Restart):
			if ids := m.selectedIDs(); len(ids) > 0 {
				m.bulkIDs = ids
				m.gotoConfirm(confirmRestart, fmt.Sprintf("Restart %d selected VM(s)?", len(ids)))
			} else if vm, ok := m.selected(); ok {
				m.current = vm
				m.bulkIDs = nil
				m.gotoConfirm(confirmRestart, "Restart "+vm.Hostname+" ("+vm.ID+")?")
			}
		case keyMatches(km, m.keys.SSH):
			if vm, ok := m.selected(); ok {
				cmds = append(cmds, m.sshCmd(vm))
			}
		case keyMatches(km, m.keys.Details):
			if vm, ok := m.selected(); ok {
				m.current = vm
				m.showRawJSON = false
				m.renderDetails()
				m.screen = screenDetails
				m.busy = true
				cmds = append(cmds, m.getVMDetailCmd(vm.ID))
			}
		case keyMatches(km, m.keys.Actions):
			if vm, ok := m.selected(); ok {
				m.current = vm
				m.openActionMenu()
			}
		case keyMatches(km, m.keys.Snapshots):
			if vm, ok := m.selected(); ok {
				m.current = vm
				m.busy = true
				m.screen = screenSnapshot
				cmds = append(cmds, m.getSnapshotCmd(vm.ID))
			}
		case keyMatches(km, m.keys.Backups):
			if vm, ok := m.selected(); ok {
				m.current = vm
				m.busy = true
				m.screen = screenBackups
				cmds = append(cmds, m.listBackupsCmd(vm.ID))
			}
		case keyMatches(km, m.keys.Metrics):
			if vm, ok := m.selected(); ok {
				m.current = vm
				m.busy = true
				m.screen = screenMetrics
				cmds = append(cmds, m.getMetricsCmd(vm.ID))
			}
		case keyMatches(km, m.keys.ToggleAuto):
			m.autoRefresh = !m.autoRefresh
			m.cfg.UI.AutoRefresh = m.autoRefresh
			m.saveCfg()
			// Bump the generation so any tick still in flight is ignored.
			m.tickGen++
			if m.autoRefresh {
				m.statusLn = "auto-refresh on"
				cmds = append(cmds, m.tickCmd())
			} else {
				m.statusLn = "auto-refresh off"
			}
		case keyMatches(km, m.keys.YankIP):
			if vm, ok := m.selected(); ok {
				m.statusLn = m.yank(vm.IP)
			}
		case keyMatches(km, m.keys.YankID):
			if vm, ok := m.selected(); ok {
				m.statusLn = m.yank(vm.ID)
			}
		case keyMatches(km, m.keys.SSHOpts):
			if vm, ok := m.selected(); ok {
				m.openSSHOpts(vm)
			}
		case keyMatches(km, m.keys.Views):
			m.openViews()
		case keyMatches(km, m.keys.SaveView):
			m.gotoInput(inpSaveViewName, "View name", "e.g. running-only", false)
		case km.String() == "$":
			m.prevScrn = m.screen
			m.screen = screenBilling
			m.busy = true
			cmds = append(cmds, m.loadBillingCmd())
		case km.String() == "D":
			m.prevScrn = m.screen
			m.screen = screenDomains
			m.busy = true
			cmds = append(cmds, m.loadDomainsCmd())
		case km.String() == "C":
			m.prevScrn = m.screen
			m.screen = screenCatalog
			m.busy = true
			cmds = append(cmds, m.loadCatalogCmd())
		}
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	cmds = append(cmds, cmd)
	return cmds
}

func (m *Model) renderDetails() {
	vm := m.current
	if m.showRawJSON {
		m.detailsVP.SetContent(prettyJSON(vm.Raw))
		return
	}
	rows := [][2]string{
		{"Hostname", vm.Hostname},
		{"ID", vm.ID},
		{"State", m.styles.StyleStatus(vm.State)},
		{"IPv4", vm.IP},
	}
	for i := 1; i < len(vm.IPv4); i++ {
		rows = append(rows, [2]string{"", vm.IPv4[i].Address})
	}
	if len(vm.IPv6) > 0 {
		rows = append(rows, [2]string{"IPv6", vm.IPv6[0].Address})
		for i := 1; i < len(vm.IPv6); i++ {
			rows = append(rows, [2]string{"", vm.IPv6[i].Address})
		}
	}
	rows = append(rows,
		[2]string{"Plan", vm.Plan},
		[2]string{"Template", m.templateName(vm.TemplateID)},
		[2]string{"Data center", m.dcName(vm.DataCenterID)},
		[2]string{"vCPU", itoa(vm.VCPU)},
		[2]string{"RAM", mbStr(vm.RAMMB)},
		[2]string{"Disk", mbStr(vm.DiskMB)},
		[2]string{"Bandwidth", mbStr(vm.BandwidthMB)},
		[2]string{"NS1", vm.NS1},
		[2]string{"NS2", vm.NS2},
	)
	if !vm.CreatedAt.IsZero() {
		rows = append(rows, [2]string{"Created", vm.CreatedAt.Format(time.RFC3339)})
	}
	var b strings.Builder
	for _, r := range rows {
		v := r[1]
		if v == "" {
			v = "-"
		}
		b.WriteString(m.styles.Label.Render(r[0]) + " " + m.styles.Value.Render(v) + "\n")
	}
	m.detailsVP.SetContent(b.String())
}

func (m *Model) updateDetails(msg tea.Msg) []tea.Cmd {
	var cmds []tea.Cmd
	if km, ok := msg.(tea.KeyMsg); ok {
		switch {
		case keyMatches(km, m.keys.Back):
			m.screen = screenList
		case keyMatches(km, m.keys.Quit):
			return []tea.Cmd{tea.Quit}
		case keyMatches(km, m.keys.ToggleRaw):
			m.showRawJSON = !m.showRawJSON
			m.renderDetails()
		case keyMatches(km, m.keys.Snapshots):
			m.busy = true
			m.screen = screenSnapshot
			cmds = append(cmds, m.getSnapshotCmd(m.current.ID))
		case keyMatches(km, m.keys.Backups):
			m.busy = true
			m.screen = screenBackups
			cmds = append(cmds, m.listBackupsCmd(m.current.ID))
		case keyMatches(km, m.keys.Metrics):
			m.busy = true
			m.screen = screenMetrics
			cmds = append(cmds, m.getMetricsCmd(m.current.ID))
		case keyMatches(km, m.keys.Actions):
			m.openActionMenu()
		}
	}
	var cmd tea.Cmd
	m.detailsVP, cmd = m.detailsVP.Update(msg)
	cmds = append(cmds, cmd)
	return cmds
}

func (m Model) viewDetails() string {
	header := m.styles.Title.Render("Details: " + m.current.Hostname)
	if m.showRawJSON {
		header += m.styles.Hint.Render("  [raw json]")
	}
	w := m.width - 2
	if w > 120 {
		w = 120
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, m.styles.Box.Width(w).Render(m.detailsVP.View()))
}

func (m *Model) updateConfirm(msg tea.Msg) []tea.Cmd {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}
	if keyMatches(km, m.keys.Cancel) {
		m.screen = m.prevScrn
		return nil
	}
	if !keyMatches(km, m.keys.Confirm) {
		return nil
	}
	id := m.current.ID
	m.screen = m.prevScrn
	cmds := m.confirmCmds(id)
	// Only spin when work was actually dispatched, otherwise the spinner has
	// nothing to switch it off again.
	m.busy = len(cmds) > 0
	return cmds
}

func (m *Model) confirmCmds(id string) []tea.Cmd {
	switch m.confirmKind {
	case confirmStop:
		if len(m.bulkIDs) > 0 {
			ids := m.bulkIDs
			m.bulkIDs = nil
			m.selectedVMs = map[string]bool{}
			return []tea.Cmd{m.bulkActionCmd("stop", ids)}
		}
		return []tea.Cmd{m.vmActionCmd("stop", id)}
	case confirmRestart:
		if len(m.bulkIDs) > 0 {
			ids := m.bulkIDs
			m.bulkIDs = nil
			m.selectedVMs = map[string]bool{}
			return []tea.Cmd{m.bulkActionCmd("restart", ids)}
		}
		return []tea.Cmd{m.vmActionCmd("restart", id)}
	case confirmCreateSnapshot:
		return []tea.Cmd{m.snapshotActionCmd("create", func(ctx context.Context) (hostinger.ActionRecord, error) {
			return hostinger.ActionRecord{}, m.api.CreateSnapshot(ctx, id)
		})}
	case confirmDeleteSnapshot:
		return []tea.Cmd{m.snapshotActionCmd("delete", func(ctx context.Context) (hostinger.ActionRecord, error) {
			return hostinger.ActionRecord{}, m.api.DeleteSnapshot(ctx, id)
		})}
	case confirmRestoreSnapshot:
		return []tea.Cmd{m.snapshotActionCmd("restore", func(ctx context.Context) (hostinger.ActionRecord, error) {
			return m.api.RestoreSnapshot(ctx, id)
		})}
	case confirmRestoreBackup:
		if m.backupIdx < len(m.backups) {
			bid := m.backups[m.backupIdx].ID
			return []tea.Cmd{mutateThen(func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
				defer cancel()
				act, err := m.api.RestoreBackup(ctx, id, bid)
				if err != nil {
					return errMsg{err: err}
				}
				return actionDoneMsg{action: "restore-backup", vmID: id, actionID: act.ID}
			}, m.listBackupsCmd(id))}
		}
	case confirmRecreate:
		tplID := m.pendingTemplateID
		pwd := strings.TrimSpace(m.input.Value())
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			act, err := m.api.RecreateVM(ctx, id, tplID, pwd)
			if err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "recreate", vmID: id, actionID: act.ID}
		}}
	case confirmRecoveryStop:
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			act, err := m.api.StopRecovery(ctx, id)
			if err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "recovery-off", vmID: id, actionID: act.ID}
		}}
	case confirmDeleteFirewall:
		fwID := m.selFirewall.ID
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := m.api.DeleteFirewall(ctx, fwID); err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "delete-firewall", vmID: id}
		}, m.loadFirewallsCmd())}
	case confirmDeleteFirewallRule:
		fwID := m.selFirewall.ID
		ruleID := 0
		if m.firewallRuleIdx < len(m.selFirewall.Rules) {
			ruleID = m.selFirewall.Rules[m.firewallRuleIdx].ID
		}
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := m.api.DeleteFirewallRule(ctx, fwID, ruleID); err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "delete-firewall-rule", vmID: id}
		}, m.loadFirewallDetailCmd(fwID))}
	case confirmAttachFirewall:
		fwID := m.selFirewall.ID
		vmID := m.current.ID
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			act, err := m.api.AttachFirewall(ctx, fwID, vmID)
			if err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "attach-firewall", vmID: vmID, actionID: act.ID}
		}}
	case confirmDetachFirewall:
		fwID := m.selFirewall.ID
		vmID := m.current.ID
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			act, err := m.api.DetachFirewall(ctx, fwID, vmID)
			if err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "detach-firewall", vmID: vmID, actionID: act.ID}
		}}
	case confirmDeletePubKey:
		keyID := 0
		if m.pubKeyIdx < len(m.pubKeys) {
			keyID = m.pubKeys[m.pubKeyIdx].ID
		}
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := m.api.DeletePublicKey(ctx, keyID); err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "delete-pubkey", vmID: id}
		}, m.loadPubKeysCmd())}
	case confirmSyncFirewall:
		fwID := m.selFirewall.ID
		vmID := m.current.ID
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			act, err := m.api.SyncFirewall(ctx, fwID, vmID)
			if err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "sync-firewall", vmID: vmID, actionID: act.ID}
		}}
	case confirmDeletePostInstall:
		pid := 0
		if m.postInstallIdx < len(m.postInstall) {
			pid = m.postInstall[m.postInstallIdx].ID
		}
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := m.api.DeletePostInstallScript(ctx, pid); err != nil {
				return errMsg{err: err}
			}
			return statusMsg("post-install script deleted")
		}, m.loadPostInstallCmd())}
	case confirmInstallMonarx:
		vmID := m.current.ID
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			act, err := m.api.InstallMonarx(ctx, vmID)
			if err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "install-monarx", vmID: vmID, actionID: act.ID}
		}}
	case confirmUninstallMonarx:
		vmID := m.current.ID
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			act, err := m.api.UninstallMonarx(ctx, vmID)
			if err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "uninstall-monarx", vmID: vmID, actionID: act.ID}
		}}
	case confirmDefaultPayment:
		pmID := 0
		if m.billingIdx < len(m.paymentMethods) {
			pmID = m.paymentMethods[m.billingIdx].ID
		}
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := m.api.SetDefaultPaymentMethod(ctx, pmID); err != nil {
				return errMsg{err: err}
			}
			return statusMsg("default payment method updated")
		}, m.loadBillingCmd())}
	case confirmDeletePayment:
		pmID := 0
		if m.billingIdx < len(m.paymentMethods) {
			pmID = m.paymentMethods[m.billingIdx].ID
		}
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := m.api.DeletePaymentMethod(ctx, pmID); err != nil {
				return errMsg{err: err}
			}
			return statusMsg("payment method deleted")
		}, m.loadBillingCmd())}
	case confirmDeleteDNSRecord:
		domain := m.dnsDomain
		var rec hostinger.DNSRecord
		if m.dnsIdx < len(m.dnsRecords) {
			rec = m.dnsRecords[m.dnsIdx]
		}
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			if err := m.api.DeleteDNSRecords(ctx, domain, []hostinger.DNSRecord{rec}); err != nil {
				return errMsg{err: err}
			}
			return statusMsg("dns record deleted")
		}, m.loadDNSCmd(domain))}
	case confirmResetDNS:
		domain := m.dnsDomain
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			if err := m.api.ResetDNS(ctx, domain); err != nil {
				return errMsg{err: err}
			}
			return statusMsg("dns zone reset to defaults")
		}, m.loadDNSCmd(domain))}
	case confirmRestoreDNSSnapshot:
		domain := m.dnsDomain
		sid := 0
		if m.dnsSnapIdx < len(m.dnsSnaps) {
			sid = m.dnsSnaps[m.dnsSnapIdx].ID
		}
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := m.api.RestoreDNSSnapshot(ctx, domain, sid); err != nil {
				return errMsg{err: err}
			}
			return statusMsg("dns snapshot restored")
		}, m.loadDNSCmd(domain))}
	case confirmPurchaseVM:
		m.screen = screenList // land on the list, not the blurred password input
		itemID := m.purchasePriceID
		setup := m.purchaseSetup
		setupVMID := m.setupVMID
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			if setupVMID != "" {
				act, err := m.api.SetupVM(ctx, setupVMID, setup)
				if err != nil {
					return errMsg{err: err}
				}
				return actionDoneMsg{action: "setup-vm", vmID: setupVMID, actionID: act.ID}
			}
			if _, err := m.api.PurchaseVM(ctx, itemID, 0, setup); err != nil {
				return errMsg{err: err}
			}
			return statusMsg("VM purchased — provisioning started")
		}, m.refreshCmd())}
	}
	return nil
}

func (m Model) viewConfirm() string {
	return m.styles.Box.Width(min(m.width-2, 80)).Render(
		m.styles.Title.Render("Confirm") + "\n\n" +
			m.confirmDetail + "\n\n" +
			m.styles.Hint.Render("enter/y = yes   esc/n = no"))
}

func (m *Model) snapshotActionCmd(action string, do func(ctx context.Context) (hostinger.ActionRecord, error)) tea.Cmd {
	id := m.current.ID
	return mutateThen(
		func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			act, err := do(ctx)
			if err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "snapshot-" + action, vmID: id, actionID: act.ID}
		},
		m.getSnapshotCmd(id),
	)
}

// mutateThen runs a mutating command and, only when it succeeded, follows it
// with a reload. The ordering matters: run concurrently (tea.Batch), the reload
// races the mutation and redisplays the row that was just deleted. The
// short-circuit matters too — a reload that lands after a failure would clear
// the error banner the mutation just set.
func mutateThen(mutate, reload tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		msg := mutate()
		if _, failed := msg.(errMsg); failed {
			return msg
		}
		return tea.Sequence(func() tea.Msg { return msg }, reload)()
	}
}

func (m *Model) updateActionMenu(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch {
		case keyMatches(km, m.keys.Back):
			m.screen = m.prevScrn
			return nil
		case keyMatches(km, m.keys.Details):
			if mi, ok := m.menu.SelectedItem().(menuItem); ok {
				return m.runMenuItem(mi.key)
			}
		}
	}
	var cmd tea.Cmd
	m.menu, cmd = m.menu.Update(msg)
	return []tea.Cmd{cmd}
}

func (m *Model) runMenuItem(key string) []tea.Cmd {
	switch key {
	case "recreate":
		m.pickerPurpose = pickRecreateTemplate
		if m.templatesLoaded {
			m.populateTemplatePicker()
			m.templatePicker.Title = "Select OS template"
			m.templatePicker.ResetSelected()
			m.prevScrn = m.screen
			m.screen = screenTemplatePicker
			return nil
		}
		// Templates not yet loaded — fetch them; Update() will open the
		// picker once templatesMsg arrives (via pendingOpenPicker flag).
		m.pendingOpenPicker = true
		m.busy = true
		return []tea.Cmd{m.loadTemplatesCmd()}
	case "setup":
		if !m.templatesLoaded || len(m.dcByID) == 0 {
			m.lastErr = fmt.Errorf("templates / data centers not loaded yet — try again in a moment")
			return nil
		}
		// Provision an already-purchased VM: template → data center → password.
		m.setupVMID = m.current.ID
		m.purchaseItem = hostinger.CatalogItem{}
		m.purchasePriceID = ""
		m.purchaseSetup = hostinger.VMSetup{}
		m.pickerPurpose = pickPurchaseTemplate
		m.populateTemplatePicker()
		m.templatePicker.Title = "Select OS template"
		m.templatePicker.ResetSelected()
		m.prevScrn = m.screen
		m.screen = screenTemplatePicker
		return nil
	case "set-password":
		m.gotoInput(inpRootPassword, "New root password (min 12)", "", true)
		return nil
	case "set-panel-password":
		m.gotoInput(inpPanelPassword, "New panel password (min 8)", "", true)
		return nil
	case "set-hostname":
		m.gotoInput(inpHostname, "New hostname", m.current.Hostname, false)
		return nil
	case "set-ptr":
		if m.current.PrimaryIPv4ID() == 0 {
			m.lastErr = fmt.Errorf("VM has no IPv4 address with id (load details first)")
			m.screen = m.prevScrn
			return nil
		}
		m.gotoInput(inpPTR, "PTR domain (e.g. host.example.com)", "host.example.com", false)
		return nil
	case "recovery-on":
		m.gotoInput(inpRecoveryPassword, "Recovery root password (min 12)", "", true)
		return nil
	case "recovery-off":
		m.gotoConfirm(confirmRecoveryStop, "Stop recovery mode for "+m.current.Hostname+"?")
		return nil
	case "snapshot":
		m.busy = true
		m.screen = screenSnapshot
		return []tea.Cmd{m.getSnapshotCmd(m.current.ID)}
	case "backups":
		m.busy = true
		m.screen = screenBackups
		return []tea.Cmd{m.listBackupsCmd(m.current.ID)}
	case "metrics":
		m.busy = true
		m.screen = screenMetrics
		return []tea.Cmd{m.getMetricsCmd(m.current.ID)}
	case "ssh-opts":
		m.openSSHOpts(m.current)
		return nil
	case "actions":
		m.prevScrn = m.screen
		m.screen = screenActions
		m.busy = true
		return []tea.Cmd{m.loadActionsCmd(m.current.ID)}
	case "firewall":
		m.prevScrn = m.screen
		m.screen = screenFirewall
		m.busy = true
		return []tea.Cmd{m.loadFirewallsCmd()}
	case "pubkeys":
		m.prevScrn = m.screen
		m.screen = screenPubKeys
		m.busy = true
		return []tea.Cmd{m.loadPubKeysCmd()}
	case "nameservers":
		m.openNameservers(m.current)
		return nil
	case "docker":
		m.prevScrn = m.screen
		m.screen = screenDocker
		m.busy = true
		return []tea.Cmd{m.loadDockerCmd(m.current.ID)}
	case "monarx":
		m.prevScrn = m.screen
		m.screen = screenMonarx
		m.busy = true
		return []tea.Cmd{m.loadMonarxCmd(m.current.ID)}
	case "postinstall":
		m.prevScrn = m.screen
		m.screen = screenPostInstall
		m.piEditing = false
		m.busy = true
		return []tea.Cmd{m.loadPostInstallCmd()}
	}
	return nil
}

func (m *Model) updateSnapshot(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.getSnapshotCmd(m.current.ID)}
		case "c":
			if m.hasSnapshot {
				m.gotoConfirm(confirmCreateSnapshot, "A snapshot already exists. Create a new one? (the existing snapshot will be replaced)")
			} else {
				m.gotoConfirm(confirmCreateSnapshot, "Create snapshot for "+m.current.Hostname+"?")
			}
		case "r":
			if m.hasSnapshot {
				m.gotoConfirm(confirmRestoreSnapshot,
					"Restore snapshot from "+m.snapshot.CreatedAt.Format("2006-01-02 15:04")+
						"? Data created after the snapshot will be lost.")
			}
		case "d":
			if m.hasSnapshot {
				m.gotoConfirm(confirmDeleteSnapshot, "Delete current snapshot?")
			}
		}
	}
	return nil
}

func (m Model) viewSnapshot() string {
	w := min(m.width-2, 100)
	title := m.styles.Title.Render("Snapshot: " + m.current.Hostname)
	if !m.hasSnapshot {
		return m.styles.Box.Width(w).Render(title + "\n\n(no snapshot)\nPress 'c' to create.")
	}
	s := m.snapshot
	rows := []string{
		m.styles.Label.Render("ID") + " " + m.styles.Value.Render(strconv.Itoa(s.ID)),
		m.styles.Label.Render("Created") + " " + m.styles.Value.Render(s.CreatedAt.Format(time.RFC3339)),
		m.styles.Label.Render("Expires") + " " + m.styles.Value.Render(s.ExpiresAt.Format(time.RFC3339)),
		m.styles.Label.Render("Restore ETA") + " " + m.styles.Value.Render(humanSeconds(s.RestoreSeconds)),
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

// sortBackups returns the list newest-first. Callers store the sorted slice so
// that the view and the selection index refer to the same backup.
func sortBackups(list []hostinger.Backup) []hostinger.Backup {
	out := append([]hostinger.Backup(nil), list...)
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (m *Model) updateBackups(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "j", "down":
			if m.backupIdx < len(m.backups)-1 {
				m.backupIdx++
			}
		case "k", "up":
			if m.backupIdx > 0 {
				m.backupIdx--
			}
		case "R":
			m.busy = true
			return []tea.Cmd{m.listBackupsCmd(m.current.ID)}
		case "r":
			if m.backupIdx < len(m.backups) {
				b := m.backups[m.backupIdx]
				m.gotoConfirm(confirmRestoreBackup,
					fmt.Sprintf("Restore backup %d from %s? Data created after the backup will be lost.",
						b.ID, b.CreatedAt.Format("2006-01-02 15:04")))
			}
		}
	}
	return nil
}

func (m Model) viewBackups() string {
	w := min(m.width-2, 100)
	title := m.styles.Title.Render("Backups: " + m.current.Hostname)
	if len(m.backups) == 0 {
		return m.styles.Box.Width(w).Render(title + "\n\n(none)")
	}
	var rows []string
	for i, b := range m.backups {
		mark := "  "
		if i == m.backupIdx {
			mark = "→ "
		}
		ts := "-"
		if !b.CreatedAt.IsZero() {
			ts = b.CreatedAt.Format("2006-01-02 15:04")
		}
		rows = append(rows, fmt.Sprintf("%s%s  %s  %s  %s",
			mark,
			m.styles.Value.Render(strconv.Itoa(b.ID)),
			ts,
			kbStr(b.SizeKB),
			b.Location,
		))
	}
	return m.styles.Box.Width(w).Render(title + "\n\n" + strings.Join(rows, "\n"))
}

var metricsPeriods = []time.Duration{
	time.Hour,
	6 * time.Hour,
	24 * time.Hour,
	7 * 24 * time.Hour,
}

func metricsPeriodLabel(d time.Duration) string {
	switch d {
	case time.Hour:
		return "1h"
	case 6 * time.Hour:
		return "6h"
	case 24 * time.Hour:
		return "24h"
	case 7 * 24 * time.Hour:
		return "7d"
	default:
		return d.String()
	}
}

func (m *Model) updateMetrics(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
		case "R":
			m.busy = true
			return []tea.Cmd{m.getMetricsCmd(m.current.ID)}
		case "[":
			for i, p := range metricsPeriods {
				if m.metricsPeriod == p && i > 0 {
					m.metricsPeriod = metricsPeriods[i-1]
					m.busy = true
					return []tea.Cmd{m.getMetricsCmd(m.current.ID)}
				}
			}
		case "]":
			for i, p := range metricsPeriods {
				if m.metricsPeriod == p && i < len(metricsPeriods)-1 {
					m.metricsPeriod = metricsPeriods[i+1]
					m.busy = true
					return []tea.Cmd{m.getMetricsCmd(m.current.ID)}
				}
			}
		}
	}
	return nil
}

func (m Model) viewMetrics() string {
	mt := m.metrics
	ramTotalBytes := int64(m.current.RAMMB) * 1024 * 1024
	diskTotalBytes := int64(m.current.DiskMB) * 1024 * 1024
	ramPct, diskPct := 0.0, 0.0
	if ramTotalBytes > 0 {
		ramPct = float64(mt.RAMBytes) / float64(ramTotalBytes) * 100
	}
	if diskTotalBytes > 0 {
		diskPct = float64(mt.DiskBytes) / float64(diskTotalBytes) * 100
	}
	uptime := time.Duration(mt.UptimeMS) * time.Millisecond

	const spark = 40
	lines := []string{
		m.styles.Label.Render("CPU") + " " + bar(mt.CPUPercent, 30) + fmt.Sprintf("  %.1f%%", mt.CPUPercent),
		sparkLine(m.styles, mt.CPUSeries, spark),
		m.styles.Label.Render("Memory") + " " + bar(ramPct, 30) + fmt.Sprintf("  %s / %s", humanBytes(mt.RAMBytes), humanBytes(ramTotalBytes)),
		sparkLine(m.styles, mt.RAMSeries, spark),
		m.styles.Label.Render("Disk") + " " + bar(diskPct, 30) + fmt.Sprintf("  %s / %s", humanBytes(mt.DiskBytes), humanBytes(diskTotalBytes)),
		sparkLine(m.styles, mt.DiskSeries, spark),
		m.styles.Label.Render("Net in") + " " + m.styles.Value.Render(humanBytes(mt.IncomingBytes)) + "  " + m.styles.Hint.Render(sparkline(mt.NetInSeries, spark)),
		m.styles.Label.Render("Net out") + " " + m.styles.Value.Render(humanBytes(mt.OutgoingBytes)) + "  " + m.styles.Hint.Render(sparkline(mt.NetOutSeries, spark)),
		m.styles.Label.Render("Uptime") + " " + m.styles.Value.Render(uptime.Truncate(time.Second).String()),
	}
	if !mt.LastSampleAt.IsZero() {
		lines = append(lines, m.styles.Hint.Render("last sample "+mt.LastSampleAt.Format(time.RFC3339)))
	}
	periodLabel := metricsPeriodLabel(m.metricsPeriod)
	return m.styles.Box.Width(min(m.width-2, 100)).Render(
		m.styles.Title.Render("Metrics: "+m.current.Hostname) +
			m.styles.Hint.Render("  [period: "+periodLabel+"]") +
			"\n\n" + strings.Join(lines, "\n"))
}

func (m *Model) updateInput(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc":
			m.input.Blur()
			m.screen = m.prevScrnOr(screenList)
			return nil
		case "enter":
			val := strings.TrimSpace(m.input.Value())
			m.input.Blur()
			return m.commitInput(val)
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return []tea.Cmd{cmd}
}

func (m Model) viewInput() string {
	return m.styles.Box.Width(min(m.width-2, 80)).Render(
		m.styles.Title.Render("Input") + "\n\n" + m.input.View())
}

func (m *Model) commitInput(val string) []tea.Cmd {
	id := m.current.ID
	purpose := m.inputFor
	m.inputFor = inpNone
	switch purpose {
	case inpHostname:
		m.screen = m.prevScrnOr(screenList)
		if val == "" {
			return nil
		}
		m.busy = true
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			if err := m.api.SetHostname(ctx, id, val); err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "set-hostname", vmID: id}
		}}
	case inpRootPassword:
		m.screen = m.prevScrnOr(screenList)
		if len(val) < 12 {
			m.lastErr = fmt.Errorf("password must be at least 12 chars")
			return nil
		}
		m.busy = true
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			if err := m.api.SetRootPassword(ctx, id, val); err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "set-root-password", vmID: id}
		}}
	case inpPTR:
		m.screen = m.prevScrnOr(screenList)
		ipID := m.current.PrimaryIPv4ID()
		if val == "" || ipID == 0 {
			return nil
		}
		m.busy = true
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			if err := m.api.SetPTR(ctx, id, ipID, val); err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "set-ptr", vmID: id}
		}}
	case inpRecreatePassword:
		m.input.SetValue(val) // commit will be read from input value
		tplLabel := m.pendingTemplateName
		if tplLabel == "" {
			tplLabel = fmt.Sprintf("id=%d", m.pendingTemplateID)
		}
		m.gotoConfirm(confirmRecreate,
			fmt.Sprintf("Recreate %s with %q? This DESTROYS all data on the VM.",
				m.current.Hostname, tplLabel))
		return nil
	case inpRecoveryPassword:
		m.screen = m.prevScrnOr(screenList)
		if len(val) < 12 {
			m.lastErr = fmt.Errorf("recovery password must be at least 12 chars")
			return nil
		}
		m.busy = true
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			act, err := m.api.StartRecovery(ctx, id, val)
			if err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "recovery-on", vmID: id, actionID: act.ID}
		}}
	case inpFirewallName:
		m.screen = m.prevScrnOr(screenFirewall)
		if val == "" {
			return nil
		}
		m.busy = true
		return []tea.Cmd{mutateThen(func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if _, err := m.api.CreateFirewall(ctx, val); err != nil {
				return errMsg{err: err}
			}
			return statusMsg("firewall group created: " + val)
		}, m.loadFirewallsCmd())}
	case inpPubKeyName:
		// First step: save the name, now ask for the key content.
		m.pendingPKName = val
		m.screen = screenPubKeys
		m.addingPK = true
		m.pkInputs[0].SetValue(val)
		m.pkInputs[1].SetValue("")
		m.pkFocus = 1
		for i := range m.pkInputs {
			m.pkInputs[i].Blur()
		}
		m.pkInputs[1].Focus()
		return nil
	case inpPanelPassword:
		m.screen = m.prevScrnOr(screenList)
		if len(val) < 8 {
			m.lastErr = fmt.Errorf("panel password must be at least 8 chars")
			return nil
		}
		m.busy = true
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			if err := m.api.SetPanelPassword(ctx, id, val); err != nil {
				return errMsg{err: err}
			}
			return actionDoneMsg{action: "set-panel-password", vmID: id}
		}}
	case inpPurchasePassword:
		m.purchaseSetup.Password = val // blank = API generates a random password
		if m.setupVMID != "" {
			m.gotoConfirm(confirmPurchaseVM, fmt.Sprintf(
				"Provision VM %s with template %s in dc=%d? This installs a fresh OS.",
				m.setupVMID, m.pendingTemplateName, m.purchaseSetup.DataCenterID))
		} else {
			price := "?"
			for _, p := range m.purchaseItem.Prices {
				if p.ID == m.purchasePriceID {
					price = formatCents(p.Price, p.Currency)
				}
			}
			m.gotoConfirm(confirmPurchaseVM, fmt.Sprintf(
				"PURCHASE %s (%s) — template %s, dc=%d.\nThis SPENDS REAL MONEY on your default payment method.",
				m.purchaseItem.Name, price, m.pendingTemplateName, m.purchaseSetup.DataCenterID))
		}
		return nil
	case inpDomainAvailability:
		m.screen = screenDomains
		name := strings.TrimSpace(val)
		if name == "" {
			return nil
		}
		api := m.api
		m.busy = true
		return []tea.Cmd{func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			list, err := api.CheckDomainAvailability(ctx, name,
				[]string{"com", "net", "org", "io", "dev", "co"}, true)
			if err != nil {
				return errMsg{err: err}
			}
			return availabilityMsg{list: list}
		}}
	case inpSaveViewName:
		m.screen = m.prevScrnOr(screenList)
		if val == "" {
			return nil
		}
		v := config.SavedView{Name: val, Filter: m.list.FilterValue()}
		updated := false
		for i, sv := range m.cfg.SavedViews {
			if sv.Name == val {
				m.cfg.SavedViews[i] = v
				updated = true
			}
		}
		if !updated {
			m.cfg.SavedViews = append(m.cfg.SavedViews, v)
		}
		m.saveCfg()
		m.statusLn = "saved view: " + val
		return nil
	}
	m.screen = m.prevScrnOr(screenList)
	return nil
}

// ---------- SSH options editor ----------

func (m *Model) updateSSHOpts(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc":
			m.screen = m.prevScrnOr(screenList)
			return nil
		case "tab", "down":
			m.sshInputs[m.sshFocus].Blur()
			m.sshFocus = (m.sshFocus + 1) % len(m.sshInputs)
			m.sshInputs[m.sshFocus].Focus()
			return nil
		case "shift+tab", "up":
			m.sshInputs[m.sshFocus].Blur()
			m.sshFocus = (m.sshFocus - 1 + len(m.sshInputs)) % len(m.sshInputs)
			m.sshInputs[m.sshFocus].Focus()
			return nil
		case "enter":
			ov := config.SSHOpts{
				User:         strings.TrimSpace(m.sshInputs[0].Value()),
				IdentityFile: strings.TrimSpace(m.sshInputs[2].Value()),
				JumpHost:     strings.TrimSpace(m.sshInputs[3].Value()),
			}
			fmt.Sscanf(strings.TrimSpace(m.sshInputs[1].Value()), "%d", &ov.Port)
			extra := strings.Fields(m.sshInputs[4].Value())
			if len(extra) > 0 {
				ov.ExtraArgs = extra
			}
			if m.cfg.SSHByVM == nil {
				m.cfg.SSHByVM = map[string]config.SSHOpts{}
			}
			m.cfg.SSHByVM[m.sshTargetKey] = ov
			m.saveCfg()
			m.statusLn = "ssh opts saved for " + m.sshTargetKey
			m.screen = m.prevScrnOr(screenList)
			return nil
		}
	}
	var cmd tea.Cmd
	m.sshInputs[m.sshFocus], cmd = m.sshInputs[m.sshFocus].Update(msg)
	return []tea.Cmd{cmd}
}

func (m Model) viewSSHOpts() string {
	labels := []string{"User", "Port", "Identity", "Jump host", "Extra args"}
	var rows []string
	for i, l := range labels {
		rows = append(rows, m.styles.Label.Render(l)+" "+m.sshInputs[i].View())
	}
	body := m.styles.Title.Render("SSH options for "+m.sshTargetKey) + "\n\n" + strings.Join(rows, "\n")
	body += "\n\n" + m.styles.Hint.Render("Set use_mosh in config.json to launch with mosh instead of ssh.")
	return m.styles.Box.Width(min(m.width-2, 100)).Render(body)
}

func (m *Model) updateViews(msg tea.Msg) []tea.Cmd {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "backspace":
			m.screen = m.prevScrnOr(screenList)
			return nil
		case "enter":
			if it, ok := m.views.SelectedItem().(menuItem); ok {
				for _, v := range m.cfg.SavedViews {
					if v.Name == it.key {
						m.statusLn = "applied view " + v.Name + " (filter: " + v.Filter + ")"
						applySavedFilter(&m.list, m.vms, m.styles, v.Filter, m.selectedVMs)
					}
				}
				m.screen = m.prevScrnOr(screenList)
				return nil
			}
		case "d":
			if it, ok := m.views.SelectedItem().(menuItem); ok {
				out := m.cfg.SavedViews[:0]
				for _, v := range m.cfg.SavedViews {
					if v.Name != it.key {
						out = append(out, v)
					}
				}
				m.cfg.SavedViews = out
				m.saveCfg()
				m.openViews()
				return nil
			}
		}
	}
	var cmd tea.Cmd
	m.views, cmd = m.views.Update(msg)
	return []tea.Cmd{cmd}
}

func applySavedFilter(ls *list.Model, vms []hostinger.VM, st styles, filter string, marked map[string]bool) {
	filter = strings.ToLower(strings.TrimSpace(filter))
	items := make([]list.Item, 0, len(vms))
	for _, vm := range vms {
		hay := strings.ToLower(vm.Hostname + " " + vm.ID + " " + vm.IP + " " + vm.Region + " " + vm.Plan + " " + vm.State)
		if filter == "" || strings.Contains(hay, filter) {
			items = append(items, item{vm: vm, styles: st, marked: marked[vm.ID]})
		}
	}
	ls.SetItems(items)
}

// sshArgs builds the ssh/mosh command line for a VM. It returns the binary,
// its arguments, and an error when there is nothing to connect to.
func (m Model) sshArgs(vm hostinger.VM) (string, []string, error) {
	target := vm.IP
	if target == "" && vm.Hostname != "" {
		target = vm.Hostname
	}
	if target == "" {
		return "", nil, fmt.Errorf("no IP/hostname available to ssh")
	}

	opts := m.cfg.SSHFor(vm.ID, vm.Hostname)
	user := opts.User
	if user == "" {
		user = "root"
	}

	bin := "ssh"
	if opts.UseMosh {
		bin = "mosh"
	}
	args := []string{}
	if opts.Port > 0 && bin == "ssh" {
		args = append(args, "-p", strconv.Itoa(opts.Port))
	}
	if opts.Port > 0 && bin == "mosh" {
		args = append(args, "--ssh", fmt.Sprintf("ssh -p %d", opts.Port))
	}
	if opts.IdentityFile != "" {
		args = append(args, "-i", opts.IdentityFile)
	}
	if opts.JumpHost != "" && bin == "ssh" {
		args = append(args, "-J", opts.JumpHost)
	}
	args = append(args, opts.ExtraArgs...)
	args = append(args, fmt.Sprintf("%s@%s", user, target))
	return bin, args, nil
}

// sshCmd hands the terminal over to ssh/mosh. It must go through
// tea.ExecProcess: Bubble Tea owns the alt screen and the stdin reader, so a
// bare exec.Cmd would fight the TUI for the terminal instead of giving the
// user an interactive session.
func (m Model) sshCmd(vm hostinger.VM) tea.Cmd {
	bin, args, err := m.sshArgs(vm)
	if err != nil {
		return func() tea.Msg { return errMsg{err: err} }
	}
	if _, err := exec.LookPath(bin); err != nil {
		return func() tea.Msg {
			return errMsg{err: fmt.Errorf("%s not found in PATH; install openssh-client", bin)}
		}
	}
	vmID := vm.ID
	// Stdin/stdout are deliberately left unset — ExecProcess wires them to the
	// program's own terminal after releasing it.
	return tea.ExecProcess(exec.Command(bin, args...), func(err error) tea.Msg {
		if err != nil {
			return errMsg{err: err}
		}
		return actionDoneMsg{action: "ssh-exited", vmID: vmID}
	})
}

func (m Model) prevScrnOr(def screen) screen {
	if m.prevScrn == m.screen || m.prevScrn == 0 {
		return def
	}
	return m.prevScrn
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

func itoa(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (m Model) templateName(id int) string {
	for _, t := range m.templates {
		if t.ID == id {
			return t.Name
		}
	}
	if id == 0 {
		return ""
	}
	return strconv.Itoa(id)
}

func (m Model) dcName(id int) string {
	if dc, ok := m.dcByID[id]; ok {
		name := dc.City
		if name == "" {
			name = dc.Name
		}
		if dc.Location != "" && dc.Location != name {
			name += " (" + dc.Location + ")"
		}
		return name
	}
	if id == 0 {
		return ""
	}
	return strconv.Itoa(id)
}

// sparkline renders a series as a single line of Unicode block characters,
// scaled to its own min/max. Returns "" for an empty series.
func sparkline(pts []hostinger.MetricPoint, width int) string {
	if len(pts) == 0 || width <= 0 {
		return ""
	}
	// Take the most recent `width` samples.
	if len(pts) > width {
		pts = pts[len(pts)-width:]
	}
	lo, hi := pts[0].V, pts[0].V
	for _, p := range pts {
		if p.V < lo {
			lo = p.V
		}
		if p.V > hi {
			hi = p.V
		}
	}
	blocks := []rune("▁▂▃▄▅▆▇█")
	span := hi - lo
	var b strings.Builder
	for _, p := range pts {
		idx := 0
		if span > 0 {
			idx = int((p.V - lo) / span * float64(len(blocks)-1))
		}
		if idx < 0 {
			idx = 0
		}
		if idx >= len(blocks) {
			idx = len(blocks) - 1
		}
		b.WriteRune(blocks[idx])
	}
	return b.String()
}

// sparkLine renders an indented, faintly-styled sparkline aligned under a bar.
func sparkLine(st styles, pts []hostinger.MetricPoint, width int) string {
	s := sparkline(pts, width)
	if s == "" {
		return st.Hint.Render("               (no history)")
	}
	return "               " + st.Hint.Render(s)
}

func bar(pct float64, width int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int(pct / 100.0 * float64(width))
	return "[" + strings.Repeat("█", filled) + strings.Repeat(" ", width-filled) + "]"
}

func humanBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

func mbStr(mb int) string {
	if mb == 0 {
		return ""
	}
	return humanBytes(int64(mb) * 1024 * 1024)
}

func kbStr(kb int) string {
	if kb == 0 {
		return ""
	}
	return humanBytes(int64(kb) * 1024)
}

func humanSeconds(s int) string {
	if s <= 0 {
		return "?"
	}
	d := time.Duration(s) * time.Second
	return d.String()
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
