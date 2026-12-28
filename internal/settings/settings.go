// Package settings is the desk Settings app: network, date & time, and
// appearance (theme, wallpaper, icons). It runs
// in a desktop window like any app, reads state through package sys, and makes
// changes through desk-admin (root, via doas).
package settings

import (
	"fmt"
	"image/color"
	"net/netip"
	"os/exec"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gak4u/tui-desk/internal/config"
	"github.com/gak4u/tui-desk/internal/icons"
	"github.com/gak4u/tui-desk/internal/sys"
	"github.com/gak4u/tui-desk/internal/theme"
)

// AdminPath is the privileged helper Settings calls through doas.
const AdminPath = "/usr/local/libexec/desk-admin"

// Run starts Settings on page ("network", "time" or "" for the first).
func Run(page string) error {
	m := newModel(page)
	_, err := tea.NewProgram(m).Run()
	return err
}

// Styles, from the theme in the user's preferences (see applyStyles).
var (
	cBg, cEdge color.Color

	sBase, sDim, sTitle, sHead, sOK, sErr, sWarn lipgloss.Style
	sNav, sNavOn, sBtn, sBtnOn, sBtnOff, sFocus  lipgloss.Style
	sField, sFieldOn                             lipgloss.Style
)

func init() { applyStyles(theme.ByID(config.Get().Theme)) }

func applyStyles(t *theme.Theme) {
	cBg, cEdge = t.Base, t.Surface1
	onSel := color.Color(color.White)
	if theme.Luma(t.Accent) > 0.5 {
		onSel = t.Crust
	}
	st := lipgloss.NewStyle
	sBase = st().Foreground(t.Text)
	sDim = st().Foreground(t.Overlay)
	sTitle = st().Foreground(t.Text).Bold(true)
	sHead = st().Foreground(t.Accent).Bold(true)
	sOK = st().Foreground(t.Green)
	sErr = st().Foreground(t.Red)
	sWarn = st().Foreground(t.Yellow).Bold(true)
	sNav = st().Foreground(t.Text)
	sNavOn = st().Foreground(onSel).Background(t.Accent).Bold(true)
	sBtn = st().Foreground(t.Text).Background(t.Surface0)
	sBtnOn = st().Foreground(onSel).Background(t.Accent).Bold(true)
	sBtnOff = st().Foreground(t.Overlay).Background(t.Mantle)
	sField = st().Foreground(t.Text).Background(t.Mantle)
	sFieldOn = st().Foreground(t.Text).Background(t.Mantle).Underline(true)
	sFocus = st().Foreground(t.Accent).Bold(true)
}

type page int

const (
	pageNetwork page = iota
	pageTime
	pageAppearance
)

// pages is the sidebar: every page where desk manages the system, only
// Appearance elsewhere (macOS has its own System Settings).
func pages() []page {
	if sys.Managed() {
		return []page{pageNetwork, pageTime, pageAppearance}
	}
	return []page{pageAppearance}
}

// pageName is a page's sidebar label, with its symbol.
func pageName(p page) string {
	ic := icons.Get()
	switch p {
	case pageNetwork:
		return ic.Network + "  Network"
	case pageTime:
		return ic.Clock + "  Date & time"
	}
	return ic.Palette + "  Appearance"
}

type model struct {
	w, h  int
	page  page
	focus int // index into controls()

	// Network page
	net     sys.Net
	iface   int // index into editable()
	static  bool
	addr    field
	gateway field
	dns     field
	confirm *confirmState // a network change waiting for Keep or Revert

	// Date & time page
	timeField field
	picker    *zonePicker

	busy   string // an operation in progress
	status string // the last result
	isErr  bool

	zones []zone // clickable areas from the last View
}

type confirmState struct {
	deadline time.Time
}

type zone struct {
	y, x0, x1 int
	id        string
}

// Messages.
type (
	tickMsg  time.Time
	adminMsg struct {
		op  string
		err error
		out string
	}
)

func newModel(p string) *model {
	m := &model{w: 80, h: 24}
	switch p {
	case "time":
		m.page = pageTime
	case "appearance":
		m.page = pageAppearance
	}
	if !sys.Managed() {
		m.page = pageAppearance
	}
	m.focusID(fmt.Sprintf("page:%d", m.page)) // keyboard focus starts on the page's own tab
	m.reloadNet()
	m.timeField = field{value: sys.Now().Format("2006-01-02 15:04"), width: 16}
	return m
}

func (m *model) Init() tea.Cmd { return tick() }

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// editable is the interfaces Settings may configure: real devices, not tunnels.
func (m *model) editable() []sys.Iface {
	var out []sys.Iface
	for _, it := range m.net.Ifaces {
		if !it.Virtual {
			out = append(out, it)
		}
	}
	return out
}

func (m *model) current() (sys.Iface, bool) {
	ifs := m.editable()
	if m.iface < 0 || m.iface >= len(ifs) {
		return sys.Iface{}, false
	}
	return ifs[m.iface], true
}

// reloadNet reads the network and fills the form from the selected interface.
func (m *model) reloadNet() {
	m.net = sys.ReadNet()
	if m.iface >= len(m.editable()) {
		m.iface = 0
	}
	it, ok := m.current()
	if !ok {
		return
	}
	m.static = it.Method == "static"
	addr, gw := "", ""
	if c, found := sys.ReadStatic(it.Name); found {
		if c.Address.IsValid() {
			addr = c.Address.String()
		}
		if c.Gateway.IsValid() {
			gw = c.Gateway.String()
		}
	}
	if addr == "" && len(it.IPv4) > 0 {
		addr = it.IPv4[0].String()
	}
	if gw == "" && m.net.Gateway.IsValid() && it.Name == m.net.Default {
		gw = m.net.Gateway.String()
	}
	m.addr = field{value: addr, width: 20, hint: "192.168.1.20/24"}
	m.gateway = field{value: gw, width: 20, hint: "192.168.1.1"}
	m.dns = field{value: strings.Join(m.net.DNS, ", "), width: 30, hint: "1.1.1.1, 8.8.8.8"}
}

// Controls on the current page, in Tab order. Page tabs come first.
func (m *model) controls() []string {
	var cs []string
	for _, p := range pages() {
		cs = append(cs, fmt.Sprintf("page:%d", p))
	}
	if m.picker != nil || m.confirm != nil {
		return nil
	}
	switch m.page {
	case pageNetwork:
		if sys.NetManager() == "networkmanager" {
			cs = append(cs, "nmtui")
			break
		}
		if sys.NetManager() != "ifupdown" {
			break
		}
		for i := range m.editable() {
			cs = append(cs, fmt.Sprintf("iface:%d", i))
		}
		if _, ok := m.current(); ok {
			cs = append(cs, "dhcp", "static")
			if m.static {
				cs = append(cs, "addr", "gateway", "dns")
			}
			cs = append(cs, "apply", "reset")
		}
	case pageTime:
		cs = append(cs, "zone", "ntp")
		if !sys.TimeSync() {
			cs = append(cs, "time", "settime")
		}
	case pageAppearance:
		for _, t := range theme.All {
			cs = append(cs, "theme:"+t.ID)
		}
		for _, w := range theme.Wallpapers {
			cs = append(cs, "wall:"+w.ID)
		}
		cs = append(cs, "icons:nerd", "icons:plain", "welcome:show", "welcome:hide")
	}
	return cs
}

func (m *model) focused() string {
	cs := m.controls()
	if m.focus < 0 || m.focus >= len(cs) {
		return ""
	}
	return cs[m.focus]
}

func (m *model) focusID(id string) {
	for i, c := range m.controls() {
		if c == id {
			m.focus = i
			return
		}
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		if m.confirm != nil && time.Now().After(m.confirm.deadline.Add(2*time.Second)) {
			m.confirm = nil
			m.reloadNet()
			m.say("The change was not kept, so the previous network settings are back.", true)
		}
		if m.page == pageTime && m.focused() != "time" {
			m.timeField.value = sys.Now().Format("2006-01-02 15:04")
		}
		return m, tick()
	case adminMsg:
		return m, m.adminDone(msg)
	case tea.MouseClickMsg:
		return m, m.click(msg.Mouse())
	case tea.MouseWheelMsg:
		if m.picker != nil {
			if msg.Mouse().Button == tea.MouseWheelUp {
				m.picker.move(-3)
			} else {
				m.picker.move(3)
			}
		}
	case tea.KeyPressMsg:
		return m, m.key(msg)
	}
	return m, nil
}

func (m *model) key(k tea.KeyPressMsg) tea.Cmd {
	s := k.String()
	if s == "ctrl+c" {
		return tea.Quit
	}
	if m.picker != nil {
		return m.pickerKey(k)
	}
	if m.confirm != nil {
		switch s {
		case "enter", "k", "y":
			return m.keep()
		case "esc", "r", "n":
			return m.revert()
		}
		return nil
	}
	if f := m.fieldFor(m.focused()); f != nil && f.key(k) {
		return nil
	}
	cs := m.controls()
	switch s {
	case "q", "esc":
		return tea.Quit
	case "tab", "down":
		m.focus = (m.focus + 1) % len(cs)
	case "shift+tab", "up":
		m.focus = (m.focus - 1 + len(cs)) % len(cs)
	case "enter", "space":
		return m.activate(m.focused())
	case "left", "right":
		if c := m.focused(); c == "dhcp" || c == "static" {
			m.static = c == "dhcp"
			m.focusID(map[bool]string{true: "static", false: "dhcp"}[m.static])
		}
	}
	return nil
}

func (m *model) fieldFor(id string) *field {
	switch id {
	case "addr":
		return &m.addr
	case "gateway":
		return &m.gateway
	case "dns":
		return &m.dns
	case "time":
		return &m.timeField
	}
	return nil
}

func (m *model) activate(id string) tea.Cmd {
	switch {
	case strings.HasPrefix(id, "page:"):
		m.page = page(id[5] - '0')
		m.status = ""
		m.focusID(id)
	case strings.HasPrefix(id, "iface:"):
		m.iface = int(id[6] - '0')
		m.reloadNet()
		m.focusID(id)
	case id == "dhcp":
		m.static = false
	case id == "static":
		m.static = true
	case id == "reset":
		m.reloadNet()
		m.say("Form reset to the current settings.", false)
	case id == "apply":
		return m.apply()
	case id == "nmtui":
		m.status = ""
		return nmtui(privileged("nmtui"), "nmtui")
	case id == "zone":
		m.picker = newZonePicker()
	case id == "ntp":
		on := !sys.TimeSync()
		m.busy = "Turning automatic time " + map[bool]string{true: "on", false: "off"}[on] + "…"
		return admin("ntp", "ntp", map[bool]string{true: "on", false: "off"}[on])
	case id == "settime":
		m.busy = "Setting the clock…"
		return admin("time", "time-set", strings.TrimSpace(m.timeField.value))
	case id == "keep":
		return m.keep()
	case id == "revert":
		return m.revert()
	case strings.HasPrefix(id, "tz:"):
		return m.chooseZone(id[3:])
	case strings.HasPrefix(id, "theme:"), strings.HasPrefix(id, "wall:"), strings.HasPrefix(id, "icons:"), strings.HasPrefix(id, "welcome:"):
		m.setLook(id)
	}
	return nil
}

// apply checks the form and asks desk-admin to apply it.
func (m *model) apply() tea.Cmd {
	it, ok := m.current()
	if !ok {
		return nil
	}
	args := []string{"net-apply", it.Name, "dhcp"}
	if m.static {
		p, err := netip.ParsePrefix(strings.TrimSpace(m.addr.value))
		if err != nil || !p.Addr().Is4() {
			m.say("Address must be IPv4 with a prefix length, like 192.168.1.20/24.", true)
			m.focusID("addr")
			return nil
		}
		gw := strings.TrimSpace(m.gateway.value)
		if gw == "" {
			gw = "-"
		} else if g, err := netip.ParseAddr(gw); err != nil || !p.Masked().Contains(g) {
			m.say("Gateway must be an address on the same network as the address.", true)
			m.focusID("gateway")
			return nil
		}
		var dns []string
		for _, s := range strings.Split(m.dns.value, ",") {
			if s = strings.TrimSpace(s); s == "" {
				continue
			}
			if _, err := netip.ParseAddr(s); err != nil {
				m.say(fmt.Sprintf("DNS server %q is not an IP address.", s), true)
				m.focusID("dns")
				return nil
			}
			dns = append(dns, s)
		}
		d := "-"
		if len(dns) > 0 {
			d = strings.Join(dns, ",")
		}
		args = []string{"net-apply", it.Name, "static", p.String(), gw, d}
	}
	m.busy = "Applying network settings to " + it.Name + "…"
	m.status = ""
	return admin("net-apply", args...)
}

func (m *model) keep() tea.Cmd {
	m.confirm = nil
	m.busy = "Keeping the new settings…"
	return admin("net-confirm", "net-confirm")
}

func (m *model) revert() tea.Cmd {
	m.confirm = nil
	m.busy = "Going back to the previous settings…"
	return admin("net-revert", "net-revert")
}

func (m *model) chooseZone(z string) tea.Cmd {
	m.picker = nil
	m.busy = "Setting the time zone to " + z + "…"
	return admin("tz", "tz-set", z)
}

func (m *model) adminDone(r adminMsg) tea.Cmd {
	m.busy = ""
	if r.err != nil {
		msg := strings.TrimSpace(r.out)
		if msg == "" {
			msg = r.err.Error()
		}
		msg = strings.TrimPrefix(msg, "desk-admin: ")
		if r.op != "nmtui-user" && (strings.Contains(msg, "doas") || strings.Contains(msg, "permitted") || strings.Contains(msg, "not found") ||
			strings.Contains(msg, "password is required") || strings.Contains(msg, "not allowed")) {
			if r.op == "nmtui" {
				// The installer's doas or sudo rule is for the desk login only, and desk
				// may run in any account. Open nmtui as the user instead, as a terminal
				// would: NetworkManager then decides what they may change, which on the
				// computer's own screen is usually everything.
				return nmtui(exec.Command("nmtui"), "nmtui-user")
			}
			msg = "This account may not change system settings (no doas or sudo rule for desk-admin)."
		}
		m.say(msg, true)
		if r.op == "net-apply" {
			m.reloadNet()
		}
		return nil
	}
	switch r.op {
	case "nmtui", "nmtui-user":
		m.reloadNet()
	case "net-apply":
		m.reloadNet()
		m.confirm = &confirmState{deadline: time.Now().Add(28 * time.Second)}
	case "net-confirm":
		m.say("Network settings saved.", false)
	case "net-revert":
		m.reloadNet()
		m.say("Previous network settings restored.", false)
	case "tz":
		_, z := sys.Zone()
		m.say("Time zone set to "+z+".", false)
	case "ntp":
		m.say("Automatic time is "+map[bool]string{true: "on", false: "off"}[sys.TimeSync()]+".", false)
	case "time":
		m.say("Clock set.", false)
	}
	return nil
}

// setLook saves an Appearance choice. The desktop picks it up within a second;
// Settings re-dresses itself at once.
func (m *model) setLook(id string) {
	key, val, _ := strings.Cut(id, ":")
	if key == "wall" {
		key = "wallpaper"
	}
	if err := config.Set(key, val); err != nil {
		m.say("Could not save the preference: "+err.Error(), true)
		return
	}
	applyStyles(theme.ByID(config.Get().Theme))
	m.focusID(id)
	switch key {
	case "theme":
		m.say("Theme: "+theme.ByID(val).Name+".", false)
	case "wallpaper":
		m.say("Wallpaper changed.", false)
	case "icons":
		m.say("Icons changed.", false)
	case "welcome":
		m.say("Desktop message "+map[string]string{"show": "shown", "hide": "hidden"}[val]+".", false)
	}
}

func (m *model) say(s string, isErr bool) { m.status, m.isErr = s, isErr }

func admin(op string, args ...string) tea.Cmd {
	return func() tea.Msg {
		out, err := privileged(args...).CombinedOutput()
		return adminMsg{op: op, err: err, out: string(out)}
	}
}

// nmtui hands this window to NetworkManager's nmtui until it quits. What it or
// doas or sudo says on stderr goes to adminDone, in place of "exit status 1".
func nmtui(cmd *exec.Cmd, op string) tea.Cmd {
	var stderr strings.Builder
	cmd.Stderr = &stderr
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return adminMsg{op: op, err: err, out: stderr.String()}
	})
}

// privileged runs desk-admin as root: through doas where it is installed
// (Alpine), else sudo (Debian, Ubuntu). -n: fail rather than ask for a
// password, since the rule for desk-admin needs none.
func privileged(args ...string) *exec.Cmd {
	tool := "sudo"
	if _, err := exec.LookPath("doas"); err == nil {
		tool = "doas"
	}
	return exec.Command(tool, append([]string{"-n", AdminPath}, args...)...)
}

func (m *model) click(ms tea.Mouse) tea.Cmd {
	if ms.Button != tea.MouseLeft {
		return nil
	}
	for _, z := range m.zones {
		if ms.Y == z.y && ms.X >= z.x0 && ms.X < z.x1 {
			if m.picker != nil && !strings.HasPrefix(z.id, "tz:") && z.id != "cancel" {
				continue
			}
			if z.id == "cancel" {
				m.picker = nil
				return nil
			}
			if f := m.fieldFor(z.id); f != nil {
				m.focusID(z.id)
				f.cursor = min(len([]rune(f.value)), max(0, ms.X-z.x0-1))
				return nil
			}
			m.focusID(z.id)
			return m.activate(z.id)
		}
	}
	return nil
}
