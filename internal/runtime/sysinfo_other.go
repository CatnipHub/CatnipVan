//go:build !linux && !windows

package runtime

import (
	"runtime"
	"syscall"
	"time"
)

// readCPUTimes reports this process's CPU usage on platforms where host-wide
// counters are not available without cgo (macOS, BSD). Scope is "process":
// busy = cumulative process CPU time, total = wall time x cores.
func readCPUTimes() cpuTimes {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return cpuTimes{}
	}
	busy := uint64(ru.Utime.Nano() + ru.Stime.Nano())
	total := uint64(time.Now().UnixNano()) * uint64(runtime.NumCPU())
	return cpuTimes{busy: busy, total: total, ok: true, scope: "process"}
}

func readMemory() (total, used uint64) { return 0, 0 }
