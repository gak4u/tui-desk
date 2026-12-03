//go:build linux

package sys

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// ReadCPU reads the CPU time counters.
func ReadCPU() CPUTimes {
	var t CPUTimes
	f, err := os.Open("/proc/stat")
	if err != nil {
		return t
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 5 || !strings.HasPrefix(fs[0], "cpu") {
			continue
		}
		var total, idle uint64
		for i, v := range fs[1:] {
			n, _ := strconv.ParseUint(v, 10, 64)
			if i >= 8 { // guest and guest_nice are already in user and nice
				break
			}
			total += n
			if i == 3 || i == 4 { // idle, iowait
				idle += n
			}
		}
		t.total = append(t.total, total)
		t.busy = append(t.busy, total-idle)
	}
	return t
}

// ReadMem reads /proc/meminfo.
func ReadMem() Mem {
	var m Mem
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return m
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 2 {
			continue
		}
		kb, _ := strconv.ParseUint(fs[1], 10, 64)
		switch fs[0] {
		case "MemTotal:":
			m.Total = kb << 10
		case "MemAvailable:":
			m.Available = kb << 10
		case "SwapTotal:":
			m.SwapTotal = kb << 10
		case "SwapFree:":
			m.SwapFree = kb << 10
		}
	}
	return m
}

// LoadAvg is the 1, 5 and 15 minute load averages.
func LoadAvg() string {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return ""
	}
	fs := strings.Fields(string(b))
	if len(fs) < 3 {
		return ""
	}
	return fs[0] + "  " + fs[1] + "  " + fs[2]
}

// Uptime is how long the system has been running.
func Uptime() time.Duration {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fs := strings.Fields(string(b))
	if len(fs) == 0 {
		return 0
	}
	s, _ := strconv.ParseFloat(fs[0], 64)
	return time.Duration(s * float64(time.Second))
}
