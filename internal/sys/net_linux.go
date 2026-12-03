//go:build linux

package sys

import (
	"bufio"
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func operUp(name string, flags net.Flags) bool {
	b, err := os.ReadFile("/sys/class/net/" + name + "/operstate")
	if err != nil {
		return flags&net.FlagUp != 0
	}
	s := strings.TrimSpace(string(b))
	// Tunnels report "unknown" while they work.
	return s == "up" || (s == "unknown" && flags&net.FlagUp != 0)
}

func isVirtual(name string) bool {
	if _, err := os.Stat("/sys/class/net/" + name + "/device"); err == nil {
		return false
	}
	return true
}

func kindOf(name string, virtual bool) string {
	for _, f := range []string{"wireless", "phy80211"} {
		if _, err := os.Stat("/sys/class/net/" + name + "/" + f); err == nil {
			return "wifi"
		}
	}
	if virtual {
		return "virtual"
	}
	return "ethernet"
}

// wifiSignal reads a wireless interface's link quality from
// /proc/net/wireless, where it is out of 70.
func wifiSignal(name string) int {
	f, err := os.Open("/proc/net/wireless")
	if err != nil {
		return -1
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 3 || strings.TrimSuffix(fs[0], ":") != name {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSuffix(fs[2], "."), 64)
		if err != nil {
			return -1
		}
		return min(100, max(0, int(q*100/70)))
	}
	return -1
}

// defaultRoute reads the IPv4 default route from /proc/net/route.
func defaultRoute() (string, netip.Addr) {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return "", netip.Addr{}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan() // header
	best, bestMetric := "", int(^uint(0)>>1)
	var gw netip.Addr
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 8 || fs[1] != "00000000" || fs[7] != "00000000" {
			continue
		}
		metric := atoi(fs[6])
		if metric >= bestMetric {
			continue
		}
		b, err := hex.DecodeString(fs[2])
		if err != nil || len(b) != 4 {
			continue
		}
		best, bestMetric = fs[0], metric
		gw = netip.AddrFrom4([4]byte{b[3], b[2], b[1], b[0]}) // little-endian
	}
	return best, gw
}
