package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/gak4u/tui-desk/internal/icons"
	"github.com/gak4u/tui-desk/internal/sys"
)

// systemSettings opens the system's settings at a page ("network", "time" or
// "" for all): desk's Settings where desk manages the system, macOS System
// Settings on a Mac.
func (d *Desktop) systemSettings(page string) {
	if sys.Managed() {
		d.Open(settingsApp(page))
		return
	}
	url := map[string]string{
		"network": "x-apple.systempreferences:com.apple.Network-Settings.extension",
		"time":    "x-apple.systempreferences:com.apple.Date-Time-Settings.extension",
	}[page]
	if url == "" {
		url = "x-apple.systempreferences:"
	}
	if err := exec.Command("open", url).Start(); err != nil {
		d.say("Could not open System Settings: " + err.Error())
	}
}

func settingsLabel() string {
	if sys.Managed() {
		return "Settings"
	}
	return "System Settings"
}

// settingsApp opens the Settings app at one of its pages ("" for the first).
func settingsApp(page string) App {
	self, err := os.Executable()
	if err != nil {
		self = "desk"
	}
	cmd := self + " settings"
	if page != "" {
		cmd += " " + page
	}
	return App{Name: "Settings", Cmd: cmd, W: 84, H: 26}
}

// desktopMenu is the right-click menu on the wallpaper.
func (d *Desktop) desktopMenu(x, y int) *popup {
	d.apps = loadApps()
	ic := icons.Get()
	es := []entry{info("Open", "")}
	es[0].dim = true
	for _, a := range d.apps {
		a := a
		es = append(es, item(appIcon(a), a.Name, "", func() { d.Open(a) }))
	}
	showLabel := "Show desktop"
	if len(d.windows) > 0 && d.allMinimized() {
		showLabel = "Restore windows"
	}
	showIcon := ic.ShowDesktop
	if showLabel == "Restore windows" {
		showIcon = ic.Restore
	}
	es = append(es, sep(),
		item(ic.Add, "Add a program to the desktop…", "", func() { d.openPopup(d.launcher("desktop", "")) }),
		item(showIcon, showLabel, "", d.toggleShowDesktop),
		item(ic.Cascade, "Cascade windows", "", d.cascadeWindows),
		sep(),
		item(ic.Palette, "Personalize…", "", func() { d.Open(settingsApp("appearance")) }),
		item(ic.Settings, settingsLabel(), "", func() { d.systemSettings("") }),
		item(ic.Logout, "Log out", "", func() { d.logout() }),
	)
	for i := range es {
		if len(d.windows) == 0 && (es[i].label == showLabel || es[i].label == "Cascade windows") {
			es[i].act = nil
		}
	}
	return d.newPopup("context", x, y, es)
}

// windowMenu is the right-click menu of a window (title bar, taskbar button,
// or the content of an app that does not use the mouse).
func (d *Desktop) windowMenu(w *Window, x, y int) *popup {
	ic := icons.Get()
	maxLabel, maxIcon := "Maximize", ic.Max
	if w.Maximized {
		maxLabel, maxIcon = "Restore", ic.Restore
	}
	es := []entry{head(w.Title, "")}
	if w.Minimized {
		es = append(es, item(ic.Restore, "Restore", "", func() { d.raise(w) }))
	} else {
		if w != d.Focused() {
			es = append(es, item(ic.Front, "Bring to front", "", func() { d.raise(w) }))
		}
		es = append(es,
			item(ic.Min, "Minimize", "", func() { d.minimize(w) }),
			item(maxIcon, maxLabel, "", func() { d.raise(w); d.toggleMaximize(w) }))
	}
	es = append(es, sep(), item(ic.Close, "Close", "Alt+F4", func() { d.closeWindow(w) }))
	return d.newPopup("context", x, y, es)
}

// Tray: CPU, network and the clock, right-aligned on the taskbar.

type trayItem struct {
	kind  string // "cpu", "net" or "clock": also the kind of panel it opens
	x, w  int
	spans []span
}

func spansWidth(ss []span) int {
	w := 0
	for _, s := range ss {
		w += ansi.StringWidth(s.text)
	}
	return w
}

// level colours a percentage: calm, busy, critical.
func level(pct float64) uiColor {
	switch {
	case pct >= 85:
		return offline
	case pct >= 60:
		return limited
	default:
		return online
	}
}

// sparkline draws recent CPU use in eighth blocks.
func sparkline(hist []float64) []span {
	const blocks = "▁▂▃▄▅▆▇█"
	var out []span
	for _, v := range hist {
		i := min(7, max(0, int(v/100*8)))
		out = append(out, span{string([]rune(blocks)[i]), style(level(v), barBg, 0)})
	}
	return out
}

func (d *Desktop) trayItems() []trayItem {
	base := style(barText, barBg, 0)
	dim := style(barDim, barBg, 0)

	now := sys.Now()
	clock := []span{{" " + now.Format("Mon 2 Jan  15:04") + " ", base}}

	// Network: one symbol for the kind of link, coloured by whether it works.
	// The details are in its tooltip and panel.
	glyph, col := d.netGlyph()
	netSpans := []span{{" " + glyph + " ", style(col, barBg, 0)}}

	cpu := 0.0
	if len(d.cpu) > 0 {
		cpu = d.cpu[0]
	}
	cpuSpans := []span{{" " + icons.Get().CPU + " ", dim}}
	cpuSpans = append(cpuSpans, sparkline(d.cpuHist)...)
	cpuSpans = append(cpuSpans, span{fmt.Sprintf(" %3.0f%% ", cpu), style(level(cpu), barBg, uv.AttrBold)})

	items := []trayItem{{kind: "cpu", spans: cpuSpans}, {kind: "net", spans: netSpans}, {kind: "clock", spans: clock}}
	x := d.w
	for i := len(items) - 1; i >= 0; i-- {
		items[i].w = spansWidth(items[i].spans)
		x -= items[i].w
		items[i].x = x
		x-- // a gap between items
	}
	return items
}

// netGlyph is the network's symbol and colour for the taskbar.
func (d *Desktop) netGlyph() (string, uiColor) {
	ic := icons.Get()
	link, state := d.net.Link()
	wifi := link.Kind == "wifi"
	switch {
	case state == sys.LinkConnected && wifi:
		return ic.WifiSignal(link.Signal), online
	case state == sys.LinkConnected:
		return ic.Ethernet, online
	case state == sys.LinkLimited && wifi:
		return ic.WifiLimited, limited
	case state == sys.LinkLimited:
		return ic.Ethernet, limited
	case link.Name == "":
		return ic.NetOff, offline
	case wifi:
		return ic.WifiOff, offline
	}
	return ic.EthernetOff, offline
}

// netStatus says in words what netGlyph shows.
func (d *Desktop) netStatus() string {
	link, state := d.net.Link()
	switch state {
	case sys.LinkConnected:
		s := link.KindName() + " connected"
		if link.Kind == "wifi" && link.Signal >= 0 {
			s += fmt.Sprintf(", signal %d%%", link.Signal)
		}
		return s
	case sys.LinkLimited:
		if len(link.IPv4) == 0 {
			return link.KindName() + ": no address yet"
		}
		return link.KindName() + ": no route out"
	case sys.LinkNone:
		if link.Name == "" {
			return "No network adapter"
		}
	}
	return link.KindName() + " not connected"
}

// trayTip is the tooltip for a status-area item.
func (d *Desktop) trayTip(kind string) string {
	switch kind {
	case "cpu":
		cpu := 0.0
		if len(d.cpu) > 0 {
			cpu = d.cpu[0]
		}
		s := fmt.Sprintf("CPU %.0f%%", cpu)
		if d.mem.Total > 0 {
			s += "  ·  Memory " + gb(d.mem.Used()) + " / " + gb(d.mem.Total) + " GB"
		}
		return s
	case "net":
		return d.netStatus()
	case "clock":
		_, zone := sys.Zone()
		return sys.Now().Format("Monday, 2 January 2006") + "  ·  " + zone
	}
	return ""
}

func (d *Desktop) trayLeft() int {
	items := d.trayItems()
	return items[0].x - 1
}

// SampleSystem takes a CPU and memory reading for the tray (once a second).
func (d *Desktop) SampleSystem() {
	cur := sys.ReadCPU()
	if len(d.cpuPrev.Total()) > 0 {
		d.cpu = sys.CPUUsage(d.cpuPrev, cur)
		if len(d.cpu) > 0 {
			d.cpuHist = append(d.cpuHist, d.cpu[0])
			if len(d.cpuHist) > 6 {
				d.cpuHist = d.cpuHist[len(d.cpuHist)-6:]
			}
		}
	}
	d.cpuPrev = cur
	d.mem = sys.ReadMem()
}

// bar is a meter of pct percent, w cells wide.
func bar(pct float64, w int) []span {
	n := min(w, max(0, int(pct/100*float64(w)+0.5)))
	return []span{
		{strings.Repeat("█", n), style(level(pct), popBg, 0)},
		{strings.Repeat("░", w-n), style(popEdge, popBg, 0)},
	}
}

func gb(b uint64) string { return fmt.Sprintf("%.1f", float64(b)/(1<<30)) }

func uptime(d time.Duration) string {
	d = d.Round(time.Minute)
	days, h, m := int(d.Hours())/24, int(d.Hours())%24, int(d.Minutes())%60
	switch {
	case days > 0:
		return fmt.Sprintf("up %dd %dh", days, h)
	case h > 0:
		return fmt.Sprintf("up %dh %dm", h, m)
	default:
		return fmt.Sprintf("up %dm", m)
	}
}

// systemPanel shows CPU per core, load, memory and swap.
func (d *Desktop) systemPanel(anchorRight int) *popup {
	const bw = 16
	ic := icons.Get()
	text := style(popText, popBg, 0)
	dim := style(popDim, popBg, 0)
	row := func(label string, spans []span, value string) entry {
		ss := append([]span{{padTo(label, 10), dim}}, spans...)
		ss = append(ss, span{" " + value, text})
		return entry{kind: textEntry, spans: ss}
	}
	es := []entry{head("System", ic.Uptime+" "+uptime(sys.Uptime())), sep()}
	if len(d.cpu) > 0 {
		es = append(es, row(ic.CPU+" CPU", bar(d.cpu[0], bw), fmt.Sprintf("%3.0f%%", d.cpu[0])))
		for i, v := range d.cpu[1:] {
			es = append(es, row(fmt.Sprintf("  core %d", i), bar(v, bw), fmt.Sprintf("%3.0f%%", v)))
		}
	} else {
		es = append(es, info(ic.CPU+" CPU", "measuring…"))
	}
	es = append(es, info(ic.Load+" Load", sys.LoadAvg()), sep())
	m := d.mem
	if m.Total > 0 {
		pct := 100 * float64(m.Used()) / float64(m.Total)
		es = append(es, row(ic.Memory+" Memory", bar(pct, bw), gb(m.Used())+" / "+gb(m.Total)+" GB"))
	}
	if m.SwapTotal > 0 {
		used := m.SwapTotal - m.SwapFree
		es = append(es, row(ic.Swap+" Swap", bar(100*float64(used)/float64(m.SwapTotal), bw), gb(used)+" / "+gb(m.SwapTotal)+" GB"))
	} else {
		es = append(es, info(ic.Swap+" Swap", "none"))
	}
	es = append(es, sep(), item(ic.Monitor, "System Monitor…", "", func() { d.Open(App{Name: "System Monitor", Cmd: "btop"}) }))
	p := d.newPopup("cpu", 0, 0, es)
	p.r.W = max(p.r.W, 42)
	p.r.X = clamp(anchorRight-p.r.W, 0, d.w-p.r.W)
	p.r.Y = d.h - 1 - p.r.H
	return p
}

// netPanel shows the network state, with a way into Settings.
func (d *Desktop) netPanel(anchorRight int) *popup {
	n := d.net
	ic := icons.Get()
	glyph, _ := d.netGlyph()
	es := []entry{head("Network", glyph+" "+d.netStatus()), sep()}
	if len(n.Ifaces) == 0 {
		es = append(es, info("No network interfaces", ""))
	}
	for _, it := range n.Ifaces {
		if it.Virtual && len(it.IPv4) == 0 {
			continue // an idle tunnel or bridge (macOS has many)
		}
		state := "not connected"
		switch {
		case it.Up && len(it.IPv4) == 0:
			state = "no address"
		case it.Up:
			state = "connected"
		}
		label := it.Name + "  " + it.KindName()
		if it.Name == n.Default {
			label += "  (default)"
		}
		es = append(es, entry{kind: textEntry, icon: ifaceIcon(it), label: label, hint: state})
		addr := "no IPv4 address"
		if len(it.IPv4) > 0 {
			addr = it.IPv4[0].String()
		}
		method := ""
		switch it.Method {
		case "dhcp":
			method = "DHCP"
		case "static":
			method = "Static"
		}
		e := info("  "+addr, method)
		e.dim = len(it.IPv4) == 0
		es = append(es, e)
	}
	es = append(es, sep())
	gw := "none"
	if n.Gateway.IsValid() {
		gw = n.Gateway.String()
	}
	dns := "none"
	if len(n.DNS) > 0 {
		dns = strings.Join(n.DNS, ", ")
	}
	es = append(es, info(ic.Gateway+" Gateway", gw), info(ic.DNS+" DNS", dns), sep(),
		item(ic.Settings, "Network settings…", "", func() { d.systemSettings("network") }),
		item(ic.Refresh, "Refresh", "", func() { d.RefreshNet(); d.openPopup(d.netPanel(anchorRight)) }),
	)
	p := d.newPopup("net", 0, 0, es)
	p.r.W = max(p.r.W, 40)
	p.r.X = clamp(anchorRight-p.r.W, 0, d.w-p.r.W)
	p.r.Y = d.h - 1 - p.r.H
	return p
}

// clockPanel shows the date, a calendar for the month and the time zone.
func (d *Desktop) clockPanel() *popup {
	now := sys.Now()
	_, zone := sys.Zone()
	es := []entry{head(now.Format("Monday, 2 January 2006"), now.Format("15:04")), sep()}

	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	es = append(es, entry{kind: textEntry, spans: []span{{centerText(now.Format("January 2006"), 20), style(titleText, popBg, uv.AttrBold)}}})
	es = append(es, entry{kind: textEntry, spans: []span{{"Mo Tu We Th Fr Sa Su", style(popDim, popBg, 0)}}})
	offset := (int(first.Weekday()) + 6) % 7 // Monday first
	days := first.AddDate(0, 1, -1).Day()
	var row []span
	pad := strings.Repeat("   ", offset)
	if pad != "" {
		row = append(row, span{pad, style(popText, popBg, 0)})
	}
	col := offset
	for day := 1; day <= days; day++ {
		st := style(popText, popBg, 0)
		if col >= 5 {
			st = style(popDim, popBg, 0)
		}
		if day == now.Day() {
			st = style(accentFg, popSel, uv.AttrBold)
		}
		row = append(row, span{fmt.Sprintf("%2d", day), st})
		col++
		if col == 7 || day == days {
			es = append(es, entry{kind: textEntry, spans: row})
			row, col = nil, 0
		} else {
			row = append(row, span{" ", style(popText, popBg, 0)})
		}
	}
	sync := "Off"
	if sys.TimeSync() {
		sync = "On"
	}
	ic := icons.Get()
	es = append(es, sep(), info(ic.Zone+" Time zone", zone))
	if sys.Managed() { // elsewhere desk cannot tell
		es = append(es, info(ic.Sync+" Automatic time", sync))
	}
	es = append(es, sep(),
		item(ic.Settings, "Date & time settings…", "", func() { d.systemSettings("time") }),
	)
	p := d.newPopup("clock", 0, 0, es)
	p.r.W = max(p.r.W, 30)
	p.r.X = d.w - p.r.W
	p.r.Y = d.h - 1 - p.r.H
	return p
}

// ifaceIcon is the symbol for a network interface's kind.
func ifaceIcon(it sys.Iface) string {
	ic := icons.Get()
	switch it.Kind {
	case "wifi":
		if it.Up {
			return ic.WifiSignal(it.Signal)
		}
		return ic.WifiOff
	case "ethernet":
		if it.Up {
			return ic.Ethernet
		}
		return ic.EthernetOff
	}
	return ic.VPN
}

// padTo pads s with spaces to w cells.
func padTo(s string, w int) string {
	if n := ansi.StringWidth(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func centerText(s string, w int) string {
	n := len([]rune(s))
	if n >= w {
		return s
	}
	left := (w - n) / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", w-n-left)
}

// Window arrangement from the desktop menu.

func (d *Desktop) allMinimized() bool {
	for _, w := range d.windows {
		if !w.Minimized {
			return false
		}
	}
	return true
}

func (d *Desktop) toggleShowDesktop() {
	restore := d.allMinimized()
	for _, w := range d.windows {
		w.Minimized = !restore
	}
}

func (d *Desktop) cascadeWindows() {
	a := d.area()
	i := 0
	for _, w := range d.windows {
		if w.Minimized {
			continue
		}
		if w.Maximized {
			w.Maximized = false
			w.setFrame(d.fromRel(w))
		}
		f := w.frame()
		f.W, f.H = min(f.W, a.W-2), min(f.H, a.H-1)
		f.X = clamp(2+i*3, 0, a.W-f.W)
		f.Y = clamp(1+i*2, 0, a.H-f.H)
		d.place(w, f)
		i++
	}
}

func (d *Desktop) logout() {
	if d.OnLogout != nil {
		d.OnLogout()
	}
}

func (d *Desktop) shutdown() {
	if d.OnShutdown != nil {
		d.OnShutdown()
	}
}

// RefreshNet re-reads the network state for the tray.
func (d *Desktop) RefreshNet() { d.net = sys.ReadNet() }

// refreshSystemPanel rebuilds an open System panel with the latest reading.
func (d *Desktop) refreshSystemPanel() {
	for _, it := range d.trayItems() {
		if it.kind == "cpu" {
			sel := d.pop.sel
			d.pop = d.systemPanel(it.x + it.w)
			d.pop.sel = sel
		}
	}
}
