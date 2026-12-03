package sys

import (
	"testing"
	"time"
)

// The readers return sane values on the machine the test runs on.
func TestReaders(t *testing.T) {
	a := ReadCPU()
	time.Sleep(200 * time.Millisecond)
	b := ReadCPU()
	use := CPUUsage(a, b)
	if len(use) < 2 {
		t.Fatalf("CPU: %d entries, want all CPUs plus one per core", len(use))
	}
	for i, u := range use {
		if u < 0 || u > 100 {
			t.Errorf("CPU entry %d = %.1f%%", i, u)
		}
	}
	m := ReadMem()
	if m.Total == 0 || m.Available > m.Total {
		t.Errorf("memory: %+v", m)
	}
	if Uptime() <= 0 {
		t.Error("uptime is zero")
	}
	n := ReadNet()
	link, state := n.Link()
	t.Logf("CPU %.0f%% over %d cores, memory %d/%d MB, load %s, up %s", use[0], len(use)-1,
		m.Used()>>20, m.Total>>20, LoadAvg(), Uptime().Round(time.Minute))
	t.Logf("network: default %q via %s, link %s (%s) state %d, DNS %v", n.Default, n.Gateway, link.Name, link.KindName(), state, n.DNS)
	for _, it := range n.Ifaces {
		if !it.Virtual || len(it.IPv4) > 0 {
			t.Logf("  %-8s %-9s up=%v %v", it.Name, it.KindName(), it.Up, it.IPv4)
		}
	}
	_, zone := Zone()
	t.Logf("zone %s", zone)
}
