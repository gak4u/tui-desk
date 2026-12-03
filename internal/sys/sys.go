// Package sys reads the system state the desktop shows and Settings changes:
// network interfaces and routes, DNS, the time zone and time sync. Nothing here
// needs root.
package sys

import (
	"bufio"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // zone data inside the binary, for minimal images without tzdata
)

// Iface is one network interface.
type Iface struct {
	Name    string
	Up      bool // link is up (has carrier)
	MAC     string
	IPv4    []netip.Prefix
	IPv6    []netip.Prefix // global and link-local
	Method  string         // "dhcp", "static" or "" (not configured), from /etc/network/interfaces
	Virtual bool           // tunnel or bridge (tailscale0, docker0, …)
	Kind    string         // "ethernet", "wifi" or "virtual"
	Signal  int            // Wi-Fi link quality in percent, -1 when unknown
}

// KindName is how the interface's kind reads in the interface.
func (i Iface) KindName() string {
	switch {
	case i.Kind == "wifi":
		return "Wi-Fi"
	case i.Kind == "ethernet":
		return "Ethernet"
	case strings.HasPrefix(i.Name, "tailscale"):
		return "Tailscale"
	case strings.HasPrefix(i.Name, "wg"):
		return "WireGuard"
	default:
		return "Virtual"
	}
}

// LinkState is whether the computer is on a network.
type LinkState int

const (
	LinkNone      LinkState = iota // no cable or no Wi-Fi network
	LinkLimited                    // a link, but no address or no route out
	LinkConnected                  // a link with an address and the default route
)

// Link is the physical connection the desktop reports (Ethernet or Wi-Fi) and
// its state. Tunnels such as Tailscale ride on it and are not reported here.
func (n Net) Link() (Iface, LinkState) {
	var up, any *Iface
	for i := range n.Ifaces {
		it := &n.Ifaces[i]
		if it.Virtual {
			continue
		}
		if any == nil {
			any = it
		}
		if !it.Up {
			continue
		}
		if n.Online && len(it.IPv4) > 0 && (it.Name == n.Default || n.Primary == nil || n.Primary.Virtual) {
			return *it, LinkConnected // carries the default route, or a tunnel over it does
		}
		if up == nil {
			up = it
		}
	}
	switch {
	case up != nil:
		return *up, LinkLimited
	case any != nil:
		return *any, LinkNone
	}
	return Iface{}, LinkNone
}

// Net is the network as the desktop shows it.
type Net struct {
	Ifaces  []Iface
	Default string     // interface of the default route
	Gateway netip.Addr // default gateway
	DNS     []string
	Online  bool // a default route over an interface with an IPv4 address
	Primary *Iface
}

// ReadNet collects the current network state.
func ReadNet() Net {
	var n Net
	methods := configuredMethods("/etc/network/interfaces")
	ifs, _ := net.Interfaces()
	for _, it := range ifs {
		if it.Flags&net.FlagLoopback != 0 {
			continue
		}
		x := Iface{Name: it.Name, MAC: it.HardwareAddr.String(), Method: methods[it.Name]}
		x.Up = operUp(it.Name, it.Flags)
		x.Virtual = isVirtual(it.Name)
		x.Kind = kindOf(it.Name, x.Virtual)
		x.Signal = -1
		if x.Kind == "wifi" {
			x.Signal = wifiSignal(it.Name)
		}
		addrs, _ := it.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ones, _ := ipn.Mask.Size()
			ip, ok := netip.AddrFromSlice(ipn.IP)
			if !ok {
				continue
			}
			ip = ip.Unmap()
			p := netip.PrefixFrom(ip, ones)
			if ip.Is4() {
				x.IPv4 = append(x.IPv4, p)
			} else {
				x.IPv6 = append(x.IPv6, p)
			}
		}
		n.Ifaces = append(n.Ifaces, x)
	}
	n.Default, n.Gateway = defaultRoute()
	n.DNS = nameservers("/etc/resolv.conf")
	// systemd-resolved puts only its local stub in resolv.conf; the servers it
	// asks are in its own copy.
	if len(n.DNS) == 1 && n.DNS[0] == "127.0.0.53" {
		if up := nameservers("/run/systemd/resolve/resolv.conf"); len(up) > 0 {
			n.DNS = up
		}
	}
	for i := range n.Ifaces {
		if n.Ifaces[i].Name == n.Default {
			n.Primary = &n.Ifaces[i]
			n.Online = len(n.Ifaces[i].IPv4) > 0
		}
	}
	return n
}

func nameservers(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) >= 2 && fs[0] == "nameserver" {
			out = append(out, fs[1])
		}
	}
	return out
}

// configuredMethods maps interface name to its inet method in an ifupdown file.
func configuredMethods(path string) map[string]string {
	m := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return m
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) >= 4 && fs[0] == "iface" && fs[2] == "inet" {
			m[fs[1]] = fs[3]
		}
	}
	return m
}

// StaticConfig is the static IPv4 setup written for an interface, if any.
type StaticConfig struct {
	Address netip.Prefix
	Gateway netip.Addr
}

// ReadStatic returns the static address and gateway configured for iface.
func ReadStatic(iface string) (StaticConfig, bool) {
	f, err := os.Open("/etc/network/interfaces")
	if err != nil {
		return StaticConfig{}, false
	}
	defer f.Close()
	var c StaticConfig
	in, found := false, false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) == 0 {
			continue
		}
		switch fs[0] {
		case "iface":
			in = len(fs) >= 4 && fs[1] == iface && fs[2] == "inet" && fs[3] == "static"
			found = found || in
		case "auto", "allow-hotplug", "source", "mapping":
			in = false
		case "address":
			if in && len(fs) > 1 {
				c.Address, _ = netip.ParsePrefix(fs[1])
			}
		case "gateway":
			if in && len(fs) > 1 {
				c.Gateway, _ = netip.ParseAddr(fs[1])
			}
		}
	}
	return c, found
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// Time zones.

const zoneinfo = "/usr/share/zoneinfo"

var (
	zoneMu   sync.Mutex
	zoneKey  string
	zoneLoc  = time.Local
	zoneName = "UTC"
)

// Zone is the system time zone, read from /etc/localtime each call so a
// change in Settings shows without a restart.
func Zone() (*time.Location, string) {
	key := ""
	if t, err := os.Readlink("/etc/localtime"); err == nil {
		key = t
	} else if b, err := os.ReadFile("/etc/timezone"); err == nil {
		key = strings.TrimSpace(string(b))
	}
	zoneMu.Lock()
	defer zoneMu.Unlock()
	if key == zoneKey && zoneLoc != nil {
		return zoneLoc, zoneName
	}
	zoneKey = key
	name := key
	if i := strings.Index(name, "zoneinfo/"); i >= 0 {
		name = name[i+len("zoneinfo/"):]
	}
	if name == "" {
		zoneLoc, zoneName = time.UTC, "UTC"
		return zoneLoc, zoneName
	}
	if loc, err := time.LoadLocation(name); err == nil {
		zoneLoc, zoneName = loc, name
	} else {
		zoneLoc, zoneName = time.UTC, "UTC"
	}
	return zoneLoc, zoneName
}

// Now is the current time in the system time zone.
func Now() time.Time {
	loc, _ := Zone()
	return time.Now().In(loc)
}

// Zones lists the time zones installed under /usr/share/zoneinfo.
func Zones() []string {
	var out []string
	_ = filepath.WalkDir(zoneinfo, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel := strings.TrimPrefix(p, zoneinfo+"/")
		if d.IsDir() {
			if rel == "posix" || rel == "right" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.Contains(rel, "/") && rel != "UTC" {
			return nil // skip legacy aliases (EST, GB, …) and data files
		}
		if strings.HasSuffix(rel, ".tab") || strings.HasSuffix(rel, ".zi") || strings.Contains(rel, "SystemV") {
			return nil
		}
		out = append(out, rel)
		return nil
	})
	slices.Sort(out)
	return out
}

// ValidZone reports whether name is an installed zone.
func ValidZone(name string) bool {
	if name == "" || strings.Contains(name, "..") || strings.HasPrefix(name, "/") {
		return false
	}
	for _, r := range name {
		if !(r == '/' || r == '_' || r == '-' || r == '+' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z') {
			return false
		}
	}
	st, err := os.Stat(filepath.Join(zoneinfo, name))
	return err == nil && st.Mode().IsRegular()
}

// Systemd reports whether systemd runs this machine (Debian, Ubuntu and most
// distributions; not Alpine), so the clock is set through timedatectl.
func Systemd() bool {
	_, err := os.Stat("/run/systemd/system")
	return err == nil
}

// NetManager says what configures this machine's network: "networkmanager"
// (Ubuntu and Debian desktops), "ifupdown" (/etc/network/interfaces, as on
// Alpine), or "" for something desk does not know.
func NetManager() string {
	if _, err := os.Stat("/run/NetworkManager"); err == nil {
		return "networkmanager"
	}
	if _, err := os.Stat("/etc/network/interfaces"); err == nil {
		for _, p := range []string{"/sbin/ifup", "/usr/sbin/ifup"} {
			if _, err := os.Stat(p); err == nil {
				return "ifupdown"
			}
		}
	}
	return ""
}

// TimeSync reports whether the clock is set over the network: timedatectl's
// NTP setting under systemd, else whether chronyd or ntpd is running.
func TimeSync() bool {
	if Systemd() {
		out, err := exec.Command("timedatectl", "show", "-p", "NTP", "--value").Output()
		return err == nil && strings.TrimSpace(string(out)) == "yes"
	}
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	for _, e := range ents {
		if !e.IsDir() || e.Name()[0] < '0' || e.Name()[0] > '9' {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/comm")
		if err != nil {
			continue
		}
		switch strings.TrimSpace(string(b)) {
		case "chronyd", "ntpd":
			return true
		}
	}
	return false
}

// Managed reports whether desk manages this system's network and clock (Linux,
// through desk-admin). Elsewhere, such as macOS, the system's own settings do.
func Managed() bool { return runtime.GOOS == "linux" }
