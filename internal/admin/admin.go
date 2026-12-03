// Package admin is desk-admin: the only part of desk that runs as root. The
// desktop user may run it through doas or sudo (see install/), so every
// argument is checked here, and each command does one narrow thing.
//
//	desk-admin net-apply IFACE dhcp
//	desk-admin net-apply IFACE static ADDRESS/PREFIX [GATEWAY|-] [DNS,DNS|-]
//	desk-admin net-confirm     keep the settings just applied
//	desk-admin net-revert      go back to the settings before the last apply
//	desk-admin nmtui           NetworkManager's own settings (Debian, Ubuntu)
//	desk-admin tz-set ZONE
//	desk-admin ntp on|off
//	desk-admin time-set "YYYY-MM-DD HH:MM"
//
// net-apply puts back the old settings after RevertAfter unless net-confirm
// comes first, so a change that cuts the connection undoes itself.
package admin

import (
	"bufio"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gak4u/tui-desk/internal/sys"
)

// RevertAfter is how long a network change waits for confirmation.
const RevertAfter = 30 * time.Second

const (
	stateDir   = "/run/desk"
	ifacesFile = "/etc/network/interfaces"
	resolvFile = "/etc/resolv.conf"
	pending    = stateDir + "/net-pending" // holds the interface name while unconfirmed
	cloudCfg   = "/etc/cloud/cloud.cfg.d/99-desk-network.cfg"
)

// Main runs one admin command and returns the process exit code.
func Main(args []string) int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "desk-admin: must run as root (through doas or sudo)")
		return 1
	}
	if err := run(args); err != nil {
		fmt.Fprintln(os.Stderr, "desk-admin:", err)
		return 1
	}
	return 0
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("no command")
	}
	cmd, a := args[0], args[1:]
	if strings.HasPrefix(cmd, "net-") && sys.NetManager() != "ifupdown" {
		return errors.New("this system's network is not configured through /etc/network/interfaces")
	}
	switch cmd {
	case "nmtui":
		return nmtui()
	case "net-apply":
		return netApply(a)
	case "net-confirm":
		return netConfirm()
	case "net-revert":
		return netRevert()
	case "net-revert-after": // internal: the timer net-apply starts
		return netRevertAfter(a)
	case "tz-set":
		if len(a) != 1 || !sys.ValidZone(a[0]) {
			return errors.New("tz-set: unknown time zone")
		}
		return tzSet(a[0])
	case "ntp":
		if len(a) != 1 || (a[0] != "on" && a[0] != "off") {
			return errors.New("ntp: on or off")
		}
		return ntp(a[0] == "on")
	case "time-set":
		if len(a) != 1 {
			return errors.New(`time-set "YYYY-MM-DD HH:MM"`)
		}
		return timeSet(a[0])
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
}

// Network.

type netConf struct {
	iface   string
	static  bool
	addr    netip.Prefix
	gateway netip.Addr
	dns     []netip.Addr
}

func parseNetConf(a []string) (netConf, error) {
	var c netConf
	if len(a) < 2 {
		return c, errors.New("net-apply IFACE dhcp|static …")
	}
	c.iface = a[0]
	if !validIface(c.iface) {
		return c, fmt.Errorf("no such interface %q", c.iface)
	}
	switch a[1] {
	case "dhcp":
		if len(a) != 2 {
			return c, errors.New("dhcp takes no more arguments")
		}
	case "static":
		if len(a) < 3 || len(a) > 5 {
			return c, errors.New("static ADDRESS/PREFIX [GATEWAY|-] [DNS,DNS|-]")
		}
		c.static = true
		p, err := netip.ParsePrefix(a[2])
		if err != nil || !p.Addr().Is4() || p.Bits() < 1 || p.Bits() > 32 {
			return c, errors.New("address must be IPv4 with a prefix, like 192.168.1.20/24")
		}
		c.addr = p
		if len(a) > 3 && a[3] != "-" {
			g, err := netip.ParseAddr(a[3])
			if err != nil || !g.Is4() {
				return c, errors.New("gateway must be an IPv4 address")
			}
			if !p.Masked().Contains(g) {
				return c, errors.New("gateway is not on the address's network")
			}
			c.gateway = g
		}
		if len(a) > 4 && a[4] != "-" {
			for _, s := range strings.Split(a[4], ",") {
				d, err := netip.ParseAddr(strings.TrimSpace(s))
				if err != nil {
					return c, fmt.Errorf("DNS server %q is not an IP address", s)
				}
				c.dns = append(c.dns, d)
			}
			if len(c.dns) > 3 {
				return c, errors.New("at most three DNS servers")
			}
		}
	default:
		return c, errors.New("method must be dhcp or static")
	}
	return c, nil
}

func validIface(name string) bool {
	if name == "" || name == "lo" || len(name) > 15 || strings.ContainsAny(name, "/ \t\n") || strings.HasPrefix(name, ".") {
		return false
	}
	_, err := os.Stat("/sys/class/net/" + name)
	return err == nil
}

func netApply(a []string) error {
	c, err := parseNetConf(a)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	// Keep the settings from before the first unconfirmed change, so several
	// applies in a row still revert to the last confirmed state.
	if _, err := os.Stat(pending); errors.Is(err, os.ErrNotExist) {
		if err := backup(ifacesFile); err != nil {
			return err
		}
		if err := backup(resolvFile); err != nil {
			return err
		}
	}
	// cloud-init rewrites the network config at boot; settings made here win.
	if _, err := os.Stat(filepath.Dir(cloudCfg)); err == nil {
		_ = os.WriteFile(cloudCfg, []byte("# Written by desk Settings: keep the network configured there.\nnetwork: {config: disabled}\n"), 0o644)
	}
	old, _ := os.ReadFile(ifacesFile)
	if err := writeAtomic(ifacesFile, []byte(rewriteIfaces(string(old), c)), 0o644); err != nil {
		return err
	}
	if c.static && len(c.dns) > 0 {
		var b strings.Builder
		b.WriteString("# Written by desk Settings\n")
		for _, d := range c.dns {
			b.WriteString("nameserver " + d.String() + "\n")
		}
		if err := writeAtomic(resolvFile, []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(pending, []byte(c.iface), 0o600); err != nil {
		return err
	}
	if err := startRevertTimer(); err != nil {
		return err
	}
	return restartIface(c.iface)
}

// rewriteIfaces replaces iface's stanzas in an ifupdown file and keeps the rest.
func rewriteIfaces(old string, c netConf) string {
	var out []string
	skip := false
	sc := bufio.NewScanner(strings.NewReader(old))
	for sc.Scan() {
		line := sc.Text()
		fs := strings.Fields(line)
		if len(fs) > 0 {
			switch fs[0] {
			case "iface":
				skip = len(fs) > 1 && fs[1] == c.iface
			case "auto", "allow-hotplug":
				skip = false
				if slicesContains(fs[1:], c.iface) {
					rest := without(fs[1:], c.iface)
					if len(rest) == 0 {
						continue
					}
					line = fs[0] + " " + strings.Join(rest, " ")
				}
			case "source", "source-directory", "mapping":
				skip = false
			case "#":
				if len(fs) >= 3 && fs[1] == "control-alias" && fs[2] == c.iface {
					continue
				}
			}
		}
		if !skip {
			out = append(out, line)
		}
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	out = append(out, "", "# "+c.iface+": written by desk Settings", "auto "+c.iface)
	if c.static {
		out = append(out, "iface "+c.iface+" inet static", "\taddress "+c.addr.String())
		if c.gateway.IsValid() {
			out = append(out, "\tgateway "+c.gateway.String())
		}
	} else {
		out = append(out, "iface "+c.iface+" inet dhcp")
	}
	return strings.Join(out, "\n") + "\n"
}

func restartIface(iface string) error {
	_ = runCmd(20*time.Second, "ifdown", "-f", iface)
	if err := runCmd(40*time.Second, "ifup", iface); err != nil {
		return fmt.Errorf("ifup %s: %w", iface, err)
	}
	return nil
}

// startRevertTimer starts `desk-admin net-revert-after N` in its own session,
// so it outlives this command and the Settings window.
func startRevertTimer() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, "net-revert-after", strconv.Itoa(int(RevertAfter/time.Second)))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func netRevertAfter(a []string) error {
	secs := 30
	if len(a) == 1 {
		if n, err := strconv.Atoi(a[0]); err == nil && n > 0 && n <= 600 {
			secs = n
		}
	}
	started, err := os.Stat(pending)
	if err != nil {
		return nil
	}
	time.Sleep(time.Duration(secs) * time.Second)
	// Only revert the change this timer was started for.
	if st, err := os.Stat(pending); err != nil || !st.ModTime().Equal(started.ModTime()) {
		return nil
	}
	return netRevert()
}

func netConfirm() error {
	_ = os.Remove(pending)
	_ = os.Remove(bak(ifacesFile))
	_ = os.Remove(bak(resolvFile))
	return nil
}

func netRevert() error {
	b, err := os.ReadFile(pending)
	if err != nil {
		return errors.New("nothing to revert")
	}
	iface := strings.TrimSpace(string(b))
	for _, f := range []string{ifacesFile, resolvFile} {
		if data, err := os.ReadFile(bak(f)); err == nil {
			if err := writeAtomic(f, data, 0o644); err != nil {
				return err
			}
		}
	}
	_ = os.Remove(pending)
	_ = os.Remove(bak(ifacesFile))
	_ = os.Remove(bak(resolvFile))
	if validIface(iface) {
		return restartIface(iface)
	}
	return nil
}

// Time.

// nmtui runs NetworkManager's own text interface as root, in place of this
// process, where NetworkManager runs the network (Debian and Ubuntu).
func nmtui() error {
	if sys.NetManager() != "networkmanager" {
		return errors.New("NetworkManager is not running")
	}
	path, err := exec.LookPath("nmtui")
	if err != nil {
		return errors.New("nmtui is not installed (it comes with NetworkManager)")
	}
	env := []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "TERM=" + os.Getenv("TERM"), "LANG=C.UTF-8"}
	return syscall.Exec(path, []string{"nmtui"}, env)
}

func tzSet(zone string) error {
	if sys.Systemd() {
		return runCmd(20*time.Second, "timedatectl", "set-timezone", zone)
	}
	target := "/usr/share/zoneinfo/" + zone
	tmp := "/etc/.localtime.desk"
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, "/etc/localtime"); err != nil {
		return err
	}
	return writeAtomic("/etc/timezone", []byte(zone+"\n"), 0o644)
}

func ntp(on bool) error {
	if sys.Systemd() {
		return runCmd(20*time.Second, "timedatectl", "set-ntp", map[bool]string{true: "true", false: "false"}[on])
	}
	svc := "chronyd"
	if _, err := os.Stat("/etc/init.d/chronyd"); err != nil {
		svc = "ntpd"
	}
	if on {
		_ = runCmd(10*time.Second, "rc-update", "add", svc, "default")
		return runCmd(20*time.Second, "rc-service", svc, "start")
	}
	_ = runCmd(10*time.Second, "rc-update", "del", svc, "default")
	return runCmd(20*time.Second, "rc-service", svc, "stop")
}

func timeSet(s string) error {
	t, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(s), mustZone())
	if err != nil {
		return errors.New(`time must look like "2026-12-02 14:30"`)
	}
	if sys.TimeSync() {
		return errors.New("turn off automatic time first")
	}
	if sys.Systemd() {
		return runCmd(20*time.Second, "timedatectl", "set-time", t.Format("2006-01-02 15:04:05"))
	}
	tv := syscall.NsecToTimeval(t.UnixNano())
	if err := syscall.Settimeofday(&tv); err != nil {
		return err
	}
	_ = runCmd(10*time.Second, "hwclock", "-w") // not every machine has an RTC to write
	return nil
}

func mustZone() *time.Location {
	loc, _ := sys.Zone()
	return loc
}

// Helpers.

func bak(path string) string { return filepath.Join(stateDir, filepath.Base(path)+".bak") }

func backup(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.WriteFile(bak(path), data, 0o600)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".desk-tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func runCmd(timeout time.Duration, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out := make(chan error, 1)
	var buf strings.Builder
	cmd.Stdout, cmd.Stderr = &buf, &buf
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { out <- cmd.Wait() }()
	select {
	case err := <-out:
		if err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(buf.String()))
		}
		return nil
	case <-time.After(timeout):
		_ = cmd.Process.Kill()
		return fmt.Errorf("%s timed out", name)
	}
}

func slicesContains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func without(xs []string, s string) []string {
	var out []string
	for _, x := range xs {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}
