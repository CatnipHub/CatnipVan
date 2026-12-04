package runtime

import (
	"os"
	"runtime"
	"sync"
	"time"
)

// Version is overridden at build time with -ldflags "-X .../runtime.Version=...".
var Version = "dev"

// SystemInfo is the machine/process snapshot shown on the overview page.
type SystemInfo struct {
	Version       string  `json:"version"`
	Platform      string  `json:"platform"`
	Arch          string  `json:"arch"`
	GoVersion     string  `json:"goVersion"`
	PID           int     `json:"pid"`
	ProcessUptime float64 `json:"processUptime"`
	CPUUsage      float64 `json:"cpuUsage"`
	CPUScope      string  `json:"cpuScope"` // system | process
	MemUsage      float64 `json:"memUsage"`
	MemTotal      uint64  `json:"memTotal"`
	MemUsed       uint64  `json:"memUsed"`
	ProcessMem    uint64  `json:"processMem"`
	Goroutines    int     `json:"goroutines"`
}

type sysSampler struct {
	mu     sync.Mutex
	cpu    float64
	scope  string
	cancel chan struct{}
}

func (s *sysSampler) start() {
	s.cancel = make(chan struct{})
	go func() {
		prev := readCPUTimes()
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.cancel:
				return
			case <-t.C:
				cur := readCPUTimes()
				if cur.ok && prev.ok && cur.total > prev.total {
					busy := float64(cur.busy-prev.busy) / float64(cur.total-prev.total) * 100
					if busy < 0 {
						busy = 0
					}
					if busy > 100 {
						busy = 100
					}
					s.mu.Lock()
					s.cpu = busy
					s.scope = cur.scope
					s.mu.Unlock()
				}
				prev = cur
			}
		}
	}()
}

func (s *sysSampler) stop() {
	if s.cancel != nil {
		close(s.cancel)
		s.cancel = nil
	}
}

func round1(f float64) float64 { return float64(int(f*10+0.5)) / 10 }

func (r *Runtime) System() SystemInfo {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	total, used := readMemory()
	var memPct float64
	if total > 0 {
		memPct = float64(used) / float64(total) * 100
	}
	r.sampler.mu.Lock()
	cpu, scope := r.sampler.cpu, r.sampler.scope
	r.sampler.mu.Unlock()
	if scope == "" {
		scope = "system"
	}
	return SystemInfo{
		Version: Version, Platform: runtime.GOOS, Arch: runtime.GOARCH, GoVersion: runtime.Version(),
		PID: os.Getpid(), ProcessUptime: time.Since(r.started).Seconds(),
		CPUUsage: round1(cpu), CPUScope: scope,
		MemUsage: round1(memPct), MemTotal: total, MemUsed: used, ProcessMem: ms.Sys,
		Goroutines: runtime.NumGoroutine(),
	}
}

type cpuTimes struct {
	busy, total uint64
	ok          bool
	scope       string
}
