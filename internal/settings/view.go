package settings

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gak4u/tui-desk/internal/config"
	"github.com/gak4u/tui-desk/internal/icons"
	"github.com/gak4u/tui-desk/internal/sys"
	"github.com/gak4u/tui-desk/internal/theme"
)

const navW = 17 // sidebar width

// canvas builds the screen line by line and records clickable zones.
type canvas struct {
	m     *model
	lines []*row
}

type row struct {
	b strings.Builder
	w int
}

func (c *canvas) line() *row {
	r := &row{}
	c.lines = append(c.lines, r)
	return r
}

func (c *canvas) y() int { return len(c.lines) - 1 }

func (r *row) add(s string, st lipgloss.Style) *row {
	r.b.WriteString(st.Render(s))
	r.w += lipgloss.Width(s)
	return r
}

func (r *row) pad(n int) *row {
	if n > 0 {
		r.b.WriteString(strings.Repeat(" ", n))
		r.w += n
	}
	return r
}

// to pads the row out to column x.
func (r *row) to(x int) *row { return r.pad(x - r.w) }

// zone adds s and makes it clickable as id.
func (c *canvas) zone(r *row, id, s string, st lipgloss.Style) *row {
	x0 := r.w
	r.add(s, st)
	c.m.zones = append(c.m.zones, zone{y: c.y(), x0: x0, x1: r.w, id: id})
	return r
}

func (m *model) View() tea.View {
	m.zones = m.zones[:0]
	c := &canvas{m: m}
	w := max(m.w, 50)
	cx := navW + 2 // content column

	// No title here: the window's title bar already says Settings (and a
	// terminal gets it as its window title).

	// Body rows: sidebar on the left, the page on the right, below a row of
	// space.
	body := m.pageLines()
	side := pages()
	n := max(len(side), m.h-3) // rows between the top margin and the footer
	c.line().to(navW).add("│", lipgloss.NewStyle().Foreground(cEdge))
	for i := 0; i < n; i++ {
		r := c.line()
		if i < len(side) {
			id := fmt.Sprintf("page:%d", side[i])
			st := sNav
			if side[i] == m.page {
				st = sNavOn
			}
			mark := "  "
			if m.focused() == id {
				mark = "▌ "
			}
			r.add(mark, sFocus)
			c.zone(r, id, padRight(pageName(side[i]), navW-3), st)
		}
		r.to(navW).add("│", lipgloss.NewStyle().Foreground(cEdge)).to(cx)
		if i < len(body) {
			body[i](c, r)
		}
	}

	// Footer: status, then key hints.
	c.line().add(strings.Repeat("─", w), lipgloss.NewStyle().Foreground(cEdge))
	st := c.line().pad(1)
	ic := icons.Get()
	switch {
	case m.busy != "":
		st.add(ic.Busy+" "+m.busy, sWarn)
	case m.status != "" && m.isErr:
		st.add(ic.Error+" "+m.status, sErr)
	case m.status != "":
		st.add(ic.OK+" "+m.status, sOK)
	default:
		st.add("Tab/↑↓ move · Enter or click to choose · Esc closes", sDim)
	}

	var out []string
	for i, r := range c.lines {
		if i >= m.h {
			break
		}
		out = append(out, r.b.String())
	}
	v := tea.NewView(strings.Join(out, "\n"))
	v.AltScreen = true
	v.WindowTitle = "Settings"
	v.MouseMode = tea.MouseModeCellMotion
	v.BackgroundColor = cBg
	return v
}

type lineFn func(c *canvas, r *row)

func text(s string, st lipgloss.Style) lineFn {
	return func(_ *canvas, r *row) { r.add(s, st) }
}

func blank() lineFn { return func(*canvas, *row) {} }

func (m *model) pageLines() []lineFn {
	switch {
	case m.picker != nil:
		return m.pickerLines()
	case m.confirm != nil:
		return m.confirmLines()
	case m.page == pageTime:
		return m.timeLines()
	case m.page == pageAppearance:
		return m.appearanceLines()
	default:
		return m.networkLines()
	}
}

func (m *model) button(id, label string, enabled bool) lineFn {
	return func(c *canvas, r *row) { m.btn(c, r, id, label, enabled) }
}

func (m *model) btn(c *canvas, r *row, id, label string, enabled bool) {
	st := sBtn
	switch {
	case !enabled:
		st = sBtnOff
	case m.focused() == id:
		st = sBtnOn
	}
	if enabled {
		c.zone(r, id, " "+label+" ", st)
	} else {
		r.add(" "+label+" ", st)
	}
}

func (m *model) networkLines() []lineFn {
	if sys.NetManager() != "ifupdown" {
		return m.networkInfoLines()
	}
	var ls []lineFn
	ls = append(ls, text("Network", sHead), blank())
	ifs := m.editable()
	if len(ifs) == 0 {
		return append(ls, text("No network adapters found.", sDim))
	}
	ls = append(ls, text("Adapter", sTitle))
	for i, it := range ifs {
		i, it := i, it
		ls = append(ls, func(c *canvas, r *row) {
			dot, dst := ifaceIcon(it), sDim
			if it.Up {
				dst = sOK
			}
			addr := "no address"
			if len(it.IPv4) > 0 {
				addr = it.IPv4[0].String()
			}
			method := map[string]string{"dhcp": "DHCP", "static": "Manual"}[it.Method]
			label := fmt.Sprintf(" %-10s %-18s %-6s", it.Name, addr, method)
			st := sBase
			if i == m.iface {
				st = sNavOn
			}
			if m.focused() == fmt.Sprintf("iface:%d", i) {
				r.add("▌", sFocus)
			} else {
				r.pad(1)
			}
			r.add(dot, dst)
			c.zone(r, fmt.Sprintf("iface:%d", i), label, st)
		})
	}
	ls = append(ls, blank(), text("IPv4", sTitle))
	ls = append(ls, func(c *canvas, r *row) {
		m.radio(c, r, "dhcp", "Automatic (DHCP)", !m.static)
		r.pad(3)
		m.radio(c, r, "static", "Manual", m.static)
	})
	if m.static {
		ls = append(ls,
			m.fieldLine("addr", "Address", &m.addr),
			m.fieldLine("gateway", "Gateway", &m.gateway),
			m.fieldLine("dns", "DNS", &m.dns))
	} else {
		it, _ := m.current()
		dns := strings.Join(m.net.DNS, ", ")
		if dns == "" {
			dns = "none"
		}
		gw := "none"
		if m.net.Gateway.IsValid() && it.Name == m.net.Default {
			gw = m.net.Gateway.String()
		}
		ls = append(ls,
			func(_ *canvas, r *row) { r.pad(1).add(padRight("Gateway", 10), sDim).add(gw, sBase) },
			func(_ *canvas, r *row) { r.pad(1).add(padRight("DNS", 10), sDim).add(dns, sBase) })
	}
	ls = append(ls, blank(), func(c *canvas, r *row) {
		r.pad(1)
		ic := icons.Get()
		m.btn(c, r, "apply", ic.Apply+" Apply", true)
		r.pad(2)
		m.btn(c, r, "reset", ic.Undo+" Reset", true)
	})
	var others []string
	for _, it := range m.net.Ifaces {
		if it.Virtual {
			state := "not connected"
			if len(it.IPv4) > 0 {
				state = it.IPv4[0].Addr().String()
			}
			others = append(others, fmt.Sprintf(" %-10s %s", it.Name, state))
		}
	}
	if len(others) > 0 {
		ls = append(ls, blank(), text("Other connections (managed by their own apps)", sTitle))
		for _, o := range others {
			ls = append(ls, text(o, sDim))
		}
	}
	return ls
}

// networkInfoLines is the Network page where desk does not configure the
// network itself: the adapters, and NetworkManager's own nmtui when it runs
// the network (Debian and Ubuntu desktops).
func (m *model) networkInfoLines() []lineFn {
	ls := []lineFn{text("Network", sHead), blank(), text("Adapters", sTitle)}
	for _, it := range m.net.Ifaces {
		if it.Virtual && len(it.IPv4) == 0 {
			continue
		}
		it := it
		ls = append(ls, func(_ *canvas, r *row) {
			st, state := sDim, "not connected"
			if it.Up {
				st, state = sOK, "connected"
			}
			addr := ""
			if len(it.IPv4) > 0 {
				addr = it.IPv4[0].String()
			}
			r.pad(1).add(ifaceIcon(it)+" ", st).add(fmt.Sprintf("%-12s %-10s %-20s ", it.Name, it.KindName(), addr), sBase).add(state, st)
		})
	}
	gw, dns := "none", "none"
	if m.net.Gateway.IsValid() {
		gw = m.net.Gateway.String()
	}
	if len(m.net.DNS) > 0 {
		dns = strings.Join(m.net.DNS, ", ")
	}
	ls = append(ls, blank(),
		func(_ *canvas, r *row) { r.pad(1).add(padRight("Gateway", 10), sDim).add(gw, sBase) },
		func(_ *canvas, r *row) { r.pad(1).add(padRight("DNS", 10), sDim).add(dns, sBase) },
		blank())
	if sys.NetManager() == "networkmanager" {
		ls = append(ls,
			text("NetworkManager runs this computer's network.", sBase),
			text("Change connections, addresses and Wi-Fi in its own settings:", sDim),
			blank(),
			func(c *canvas, r *row) {
				r.pad(1)
				m.btn(c, r, "nmtui", icons.Get().Edit+" Open network settings (nmtui)", true)
			})
	} else {
		ls = append(ls, text("desk does not manage this system's network.", sDim))
	}
	return ls
}

func (m *model) radio(c *canvas, r *row, id, label string, on bool) {
	mark := icons.Get().RadioOff
	if on {
		mark = icons.Get().RadioOn
	}
	st := sBase
	if m.focused() == id {
		st = sFocus
	}
	c.zone(r, id, mark+" "+label, st)
}

func (m *model) fieldLine(id, label string, f *field) lineFn {
	return func(c *canvas, r *row) {
		r.pad(1).add(padRight(label, 10), sDim)
		c.zone(r, id, f.view(m.focused() == id), lipgloss.NewStyle())
		if f.value == "" && f.hint != "" && m.focused() != id {
			r.pad(1).add("e.g. "+f.hint, sDim)
		}
	}
}

func (m *model) confirmLines() []lineFn {
	left := max(0, int(time.Until(m.confirm.deadline).Round(time.Second)/time.Second))
	return []lineFn{
		text("Keep these network settings?", sHead),
		blank(),
		text("If this connection stopped working, do nothing:", sBase),
		text("the previous settings come back by themselves.", sBase),
		blank(),
		text(fmt.Sprintf("Going back in %d s", left), sWarn),
		blank(),
		func(c *canvas, r *row) {
			r.pad(1)
			m.btn(c, r, "keep", icons.Get().Apply+" Keep", true)
			r.pad(2)
			m.btn(c, r, "revert", icons.Get().Undo+" Revert", true)
		},
	}
}

func (m *model) timeLines() []lineFn {
	now := sys.Now()
	_, zone := sys.Zone()
	auto := sys.TimeSync()
	ic := icons.Get()
	ls := []lineFn{
		text("Date & time", sHead), blank(),
		text(ic.Clock+" "+now.Format("15:04:05"), sTitle),
		text(ic.Calendar+" "+now.Format("Monday, 2 January 2006"), sDim),
		blank(),
		func(c *canvas, r *row) {
			r.pad(1).add(padRight(ic.Zone+" Time zone", 18), sDim).add(padRight(zone, 22), sBase)
			m.btn(c, r, "zone", ic.Edit+" Change…", true)
		},
		func(c *canvas, r *row) {
			r.pad(1).add(padRight(ic.Sync+" Automatic time", 18), sDim)
			state, st := ic.ToggleOff+" Off", sDim
			if auto {
				state, st = ic.ToggleOn+" On", sOK
			}
			r.add(padRight(state, 22), st)
			label := "Turn on"
			if auto {
				label = "Turn off"
			}
			m.btn(c, r, "ntp", label, true)
		},
	}
	if auto {
		ls = append(ls, blank(), text("The clock is set over the network.", sDim))
	} else {
		ls = append(ls, blank(), func(c *canvas, r *row) {
			r.pad(1).add(padRight(ic.Edit+" Set manually", 18), sDim)
			c.zone(r, "time", m.timeField.view(m.focused() == "time"), lipgloss.NewStyle())
			r.pad(2)
			m.btn(c, r, "settime", ic.Apply+" Set", true)
		})
	}
	return ls
}

// appearanceLines is the Appearance page: theme, wallpaper and icons. A choice
// applies at once.
func (m *model) appearanceLines() []lineFn {
	cfg := config.Get()
	current := theme.ByID(cfg.Theme).ID
	ls := []lineFn{text("Appearance", sHead), blank(), text("Theme", sTitle)}
	for _, t := range theme.All {
		t := t
		ls = append(ls, func(c *canvas, r *row) {
			id := "theme:" + t.ID
			if m.focused() == id {
				r.add("▌", sFocus)
			} else {
				r.pad(1)
			}
			m.radio(c, r, id, padRight(t.Name, 20), t.ID == current)
			r.pad(1)
			for _, col := range []color.Color{t.Base, t.Surface1, t.Text, t.Accent, t.Red, t.Green, t.Yellow, t.Blue, t.Magenta, t.Cyan} {
				r.add("██", lipgloss.NewStyle().Foreground(col))
			}
		})
	}
	const lw = 18 // label column
	ls = append(ls, blank(), func(c *canvas, r *row) {
		r.add(padRight("Wallpaper", lw), sTitle)
		for i, w := range theme.Wallpapers {
			if i > 0 {
				r.pad(2)
			}
			m.radio(c, r, "wall:"+w.ID, w.Name, cfg.Wallpaper == w.ID)
		}
	})
	n, p := icons.Nerd, icons.Plain
	ls = append(ls, func(c *canvas, r *row) {
		r.add(padRight("Icons", lw), sTitle)
		m.radio(c, r, "icons:nerd", "Nerd Font "+n.Files+" "+n.Web+" "+n.Terminal+" ", cfg.Icons != "plain")
		r.pad(2)
		m.radio(c, r, "icons:plain", "Plain "+p.Files+" "+p.Web+" "+p.Terminal, cfg.Icons == "plain")
	}, func(c *canvas, r *row) {
		r.add(padRight("Desktop message", lw), sTitle)
		m.radio(c, r, "welcome:show", "Show", cfg.Welcome != "hide")
		r.pad(2)
		m.radio(c, r, "welcome:hide", "Hide", cfg.Welcome == "hide")
	})
	return ls
}

// ifaceIcon is the symbol for a network adapter's kind and state.
func ifaceIcon(it sys.Iface) string {
	ic := icons.Get()
	switch {
	case it.Virtual:
		return ic.VPN
	case it.Kind == "wifi" && it.Up:
		return ic.WifiSignal(it.Signal)
	case it.Kind == "wifi":
		return ic.WifiOff
	case it.Up:
		return ic.Ethernet
	}
	return ic.EthernetOff
}

func padRight(s string, w int) string {
	if n := lipgloss.Width(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}
