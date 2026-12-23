// Package performance measures how busy the CPU, memory, and graphics cards are,
// and which processes use them most.
//
// Nothing is measured in the background: every value is the change since the
// previous call, so callers are expected to poll while they show it.
package performance

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxAge is how old the previous sample may be. After a longer pause a new
// sample only sets the starting point, because an average over the pause would
// look like the current usage.
const maxAge = 5 * time.Second

// Info describes the hardware. It does not change while the app runs.
type Info struct {
	// CPUModel is empty if the kernel does not report it, as on most ARM boards.
	CPUModel string `json:"cpuModel"`
	Cores    int    `json:"cores"`
	Threads  int    `json:"threads"`
	GPUs     []GPU  `json:"gpus"`
}

// Sample holds the current usage. Values that cannot be measured are null.
type Sample struct {
	CPU    CPU        `json:"cpu"`
	Memory Memory     `json:"memory"`
	GPUs   []GPUUsage `json:"gpus"`
}

// Service exposes performance measurements to the frontend.
type Service struct {
	proc, sys string

	detect  sync.Once
	info    Info
	devices []gpuDevice

	mu       sync.Mutex
	last     time.Time
	lastCPU  cpuTimes
	gpuUsage []gpuReader

	procMu    sync.Mutex
	processes processSampler
}

// New returns a Service that reads /proc and /sys.
func New() *Service {
	return &Service{proc: "/proc", sys: "/sys"}
}

// GetInfo returns the CPU model and the graphics cards.
func (s *Service) GetInfo() Info {
	s.detect.Do(func() {
		s.info = readCPUInfo(s.proc)
		s.devices = findGPUs(s.sys)
		s.info.GPUs = []GPU{}
		for _, d := range s.devices {
			s.info.GPUs = append(s.info.GPUs, d.GPU)
		}
	})
	return s.info
}

// GetSample returns the usage since the previous call. The first call, and any
// call after a pause, has no CPU usage yet.
func (s *Service) GetSample() Sample {
	s.GetInfo()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sample(time.Now())
}

func (s *Service) sample(now time.Time) Sample {
	if now.Sub(s.last) > maxAge {
		s.lastCPU = cpuTimes{}
		// New readers forget their previous sample too.
		s.gpuUsage = nil
		for _, d := range s.devices {
			s.gpuUsage = append(s.gpuUsage, newGPUReader(d, s.proc))
		}
	}
	s.last = now

	times := readCPUTimes(s.proc)
	out := Sample{
		CPU: CPU{
			Usage:       times.usageSince(s.lastCPU),
			MHz:         readFrequency(s.sys),
			Temperature: readCPUTemperature(s.sys),
		},
		Memory: readMemory(s.proc),
		GPUs:   []GPUUsage{},
	}
	s.lastCPU = times
	for i, r := range s.gpuUsage {
		u := r.read(now)
		u.ID = s.devices[i].ID
		out.GPUs = append(out.GPUs, u)
	}
	return out
}

// GetProcesses returns the processes that use the most CPU, or the most memory
// if sortBy is "memory". CPU usage is measured since the previous call.
func (s *Service) GetProcesses(sortBy string) []Process {
	s.procMu.Lock()
	defer s.procMu.Unlock()
	return s.processes.top(s.proc, sortBy, time.Now())
}

func readString(elem ...string) string {
	b, err := os.ReadFile(filepath.Join(elem...))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// readUint returns nil if the file is missing or does not hold a number.
func readUint(elem ...string) *uint64 {
	v, err := strconv.ParseUint(readString(elem...), 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

// readTemperature converts a hwmon reading from millidegrees.
func readTemperature(elem ...string) *float64 {
	v, err := strconv.ParseInt(readString(elem...), 10, 64)
	if err != nil {
		return nil
	}
	c := float64(v) / 1000
	return &c
}

func percent(part, whole float64) *float64 {
	if whole <= 0 {
		return nil
	}
	p := min(max(100*part/whole, 0), 100)
	return &p
}
