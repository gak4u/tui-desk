//go:build darwin

package sys

/*
#include <mach/mach.h>
#include <mach/mach_host.h>
#include <mach/processor_info.h>
#include <stdlib.h>
#include <sys/sysctl.h>
#include <sys/time.h>

static host_t host(void) {
	static host_t h;
	if (!h) h = mach_host_self();
	return h;
}

// cpu_ticks writes user, system, idle and nice ticks for each CPU into out
// and returns the number of CPUs, or -1.
static int cpu_ticks(unsigned long long *out, int max) {
	natural_t n = 0;
	processor_info_array_t info;
	mach_msg_type_number_t count;
	if (host_processor_info(host(), PROCESSOR_CPU_LOAD_INFO, &n, &info, &count) != KERN_SUCCESS) return -1;
	int k = 0;
	for (natural_t i = 0; i < n && k + CPU_STATE_MAX <= max; i++)
		for (int s = 0; s < CPU_STATE_MAX; s++) out[k++] = (unsigned int)info[i * CPU_STATE_MAX + s];
	vm_deallocate(mach_task_self(), (vm_address_t)info, count * sizeof(integer_t));
	return (int)n;
}

// mem_used is memory in use the way Activity Monitor counts it: app memory,
// wired and compressed.
static unsigned long long mem_used(void) {
	vm_statistics64_data_t vm;
	mach_msg_type_number_t count = HOST_VM_INFO64_COUNT;
	if (host_statistics64(host(), HOST_VM_INFO64, (host_info64_t)&vm, &count) != KERN_SUCCESS) return 0;
	vm_size_t page;
	host_page_size(host(), &page);
	unsigned long long app = vm.internal_page_count > vm.purgeable_count ? vm.internal_page_count - vm.purgeable_count : 0;
	return (app + vm.wire_count + vm.compressor_page_count) * (unsigned long long)page;
}

static unsigned long long mem_total(void) {
	unsigned long long m = 0;
	size_t l = sizeof m;
	sysctlbyname("hw.memsize", &m, &l, NULL, 0);
	return m;
}

static int swap_usage(unsigned long long *total, unsigned long long *used) {
	struct xsw_usage s;
	size_t l = sizeof s;
	if (sysctlbyname("vm.swapusage", &s, &l, NULL, 0) != 0) return -1;
	*total = s.xsu_total;
	*used = s.xsu_used;
	return 0;
}

static long long boot_time(void) {
	struct timeval tv;
	size_t l = sizeof tv;
	int mib[2] = {CTL_KERN, KERN_BOOTTIME};
	if (sysctl(mib, 2, &tv, &l, NULL, 0) != 0) return 0;
	return tv.tv_sec;
}
*/
import "C"

import (
	"fmt"
	"time"
)

// ReadCPU reads the CPU tick counters from the Mach host.
func ReadCPU() CPUTimes {
	var t CPUTimes
	var buf [256 * 4]C.ulonglong
	n := int(C.cpu_ticks(&buf[0], C.int(len(buf))))
	if n <= 0 {
		return t
	}
	var allBusy, allTotal uint64
	busy, total := make([]uint64, n), make([]uint64, n)
	for i := 0; i < n; i++ {
		user, system, idle, nice := uint64(buf[i*4]), uint64(buf[i*4+1]), uint64(buf[i*4+2]), uint64(buf[i*4+3])
		busy[i] = user + system + nice
		total[i] = busy[i] + idle
		allBusy += busy[i]
		allTotal += total[i]
	}
	t.busy = append([]uint64{allBusy}, busy...)
	t.total = append([]uint64{allTotal}, total...)
	return t
}

// ReadMem reads memory and swap use.
func ReadMem() Mem {
	m := Mem{Total: uint64(C.mem_total())}
	used := uint64(C.mem_used())
	if used <= m.Total {
		m.Available = m.Total - used
	}
	var st, su C.ulonglong
	if C.swap_usage(&st, &su) == 0 {
		m.SwapTotal = uint64(st)
		m.SwapFree = uint64(st) - uint64(su)
	}
	return m
}

// LoadAvg is the 1, 5 and 15 minute load averages.
func LoadAvg() string {
	var a [3]C.double
	if C.getloadavg(&a[0], 3) != 3 {
		return ""
	}
	return fmt.Sprintf("%.2f  %.2f  %.2f", float64(a[0]), float64(a[1]), float64(a[2]))
}

// Uptime is how long the system has been running.
func Uptime() time.Duration {
	b := int64(C.boot_time())
	if b == 0 {
		return 0
	}
	return time.Since(time.Unix(b, 0))
}
