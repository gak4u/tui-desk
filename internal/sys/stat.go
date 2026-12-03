package sys

// CPUTimes is a reading of /proc/stat: entry 0 is all CPUs, then one per core.
type CPUTimes struct {
	busy, total []uint64
}

// CPUUsage is the busy percentage of each entry between two readings: entry 0
// for all CPUs, then one per core.
func CPUUsage(prev, cur CPUTimes) []float64 {
	n := min(len(prev.total), len(cur.total))
	out := make([]float64, n)
	for i := range n {
		dt := float64(cur.total[i] - prev.total[i])
		if dt <= 0 {
			continue
		}
		out[i] = 100 * float64(cur.busy[i]-prev.busy[i]) / dt
	}
	return out
}

// Mem is memory use from /proc/meminfo, in bytes.
type Mem struct {
	Total, Available, SwapTotal, SwapFree uint64
}

// Used is memory in use (not available to start new programs).
func (m Mem) Used() uint64 { return m.Total - m.Available }

// Total is the total time counters (for checking a reading was taken).
func (t CPUTimes) Total() []uint64 { return t.total }
