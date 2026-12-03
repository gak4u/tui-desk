//go:build darwin

package sys

import (
	"bufio"
	"bytes"
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// macOS has no /sys/class/net. The hardware ports (networksetup) say which
// interfaces are real and which is Wi-Fi; everything else (utun, awdl, llw,
// bridge, anpi, …) is virtual.

var (
	portsOnce sync.Once
	ports     map[string]string // device → hardware port name, such as en0 → Wi-Fi
)

func hardwarePorts() map[string]string {
	portsOnce.Do(func() {
		ports = map[string]string{}
		out, err := exec.Command("/usr/sbin/networksetup", "-listallhardwareports").Output()
		if err != nil {
			return
		}
		var port string
		sc := bufio.NewScanner(bytes.NewReader(out))
		for sc.Scan() {
			line := sc.Text()
			if v, ok := strings.CutPrefix(line, "Hardware Port: "); ok {
				port = v
			} else if v, ok := strings.CutPrefix(line, "Device: "); ok && port != "" {
				ports[v] = port
			}
		}
	})
	return ports
}

// operUp reads the link state from ifconfig's "status:" line: macOS sets the
// running flag on adapters with nothing plugged in. Interfaces without a
// status line (tunnels) count as up while their flags say so.
func operUp(name string, flags net.Flags) bool {
	if flags&net.FlagUp == 0 {
		return false
	}
	if st, ok := linkStatus()[name]; ok {
		return st == "active"
	}
	return flags&net.FlagRunning != 0
}

var (
	statusMu   sync.Mutex
	statusAt   time.Time
	statusByIf map[string]string
)

func linkStatus() map[string]string {
	statusMu.Lock()
	defer statusMu.Unlock()
	if time.Since(statusAt) < time.Second {
		return statusByIf
	}
	statusAt, statusByIf = time.Now(), map[string]string{}
	out, err := exec.Command("/sbin/ifconfig", "-a").Output()
	if err != nil {
		return statusByIf
	}
	var cur string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if line != "" && line[0] != '\t' && line[0] != ' ' {
			cur, _, _ = strings.Cut(line, ":")
		} else if v, ok := strings.CutPrefix(strings.TrimSpace(line), "status: "); ok && cur != "" {
			statusByIf[cur] = v
		}
	}
	return statusByIf
}

func isVirtual(name string) bool {
	port, ok := hardwarePorts()[name]
	// Thunderbolt ports and their bridge only carry a cable between Macs.
	return !ok || strings.HasPrefix(port, "Thunderbolt")
}

func kindOf(name string, virtual bool) string {
	switch {
	case hardwarePorts()[name] == "Wi-Fi":
		return "wifi"
	case virtual:
		return "virtual"
	}
	return "ethernet"
}

// wifiSignal is unknown: macOS no longer has a command-line tool that reports
// it without extra permissions.
func wifiSignal(string) int { return -1 }

// defaultRoute asks route(8) for the IPv4 default route.
func defaultRoute() (string, netip.Addr) {
	out, err := exec.Command("/sbin/route", "-n", "get", "default").Output()
	if err != nil {
		return "", netip.Addr{}
	}
	var iface string
	var gw netip.Addr
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "interface":
			iface = strings.TrimSpace(v)
		case "gateway":
			if a, err := netip.ParseAddr(strings.TrimSpace(v)); err == nil {
				gw = a
			}
		}
	}
	return iface, gw
}
