package performance

import (
	"testing"
	"time"
)

func TestSample(t *testing.T) {
	proc, sys := newTree(t), newTree(t)
	proc.write("meminfo", "MemTotal:       1000 kB\nMemFree:  100 kB\nMemAvailable:    400 kB\nSwapTotal:   200 kB\nSwapFree:  50 kB\n")
	sys.write("devices/system/cpu/cpufreq/policy0/scaling_cur_freq", "1000000\n")
	sys.write("devices/system/cpu/cpufreq/policy1/scaling_cur_freq", "3000000\n")
	sys.write("class/hwmon/hwmon0/name", "nvme\n")
	sys.write("class/hwmon/hwmon0/temp1_input", "30000\n")
	sys.write("class/hwmon/hwmon1/name", "k10temp\n")
	sys.write("class/hwmon/hwmon1/temp1_input", "74500\n")
	s := &Service{proc: proc.dir, sys: sys.dir}
	start := time.Unix(1000, 0)

	for _, step := range []struct {
		name  string
		after time.Duration
		stat  string
		want  *float64
	}{
		// Fields: user nice system idle iowait irq softirq steal guest guest_nice
		{"first", 0, "cpu  100 0 100 700 100 0 0 0 0 0\ncpu0 1 1 1 1\n", nil},
		// 100 ticks, of which 60 idle and 10 iowait. The guest ticks are part of user.
		{"second", time.Second, "cpu  120 0 110 760 110 0 0 0 15 0\n", ptr(30.0)},
		{"counters went back", 2 * time.Second, "cpu  10 0 10 70 10 0 0 0 0 0\n", nil},
		{"recovered", 3 * time.Second, "cpu  60 0 10 120 10 0 0 0 0 0\n", ptr(50.0)},
		{"after a pause", time.Minute, "cpu  900 0 10 120 10 0 0 0 0 0\n", nil},
		{"after the pause", time.Minute + time.Second, "cpu  1000 0 10 120 10 0 0 0 0 0\n", ptr(100.0)},
		{"unreadable", time.Minute + 2*time.Second, "", nil},
	} {
		proc.write("stat", step.stat)
		got := s.sample(start.Add(step.after))
		checkPtr(t, step.name+": CPU usage", got.CPU.Usage, step.want)
		checkPtr(t, "MHz", got.CPU.MHz, ptr(2000.0))
		checkPtr(t, "temperature", got.CPU.Temperature, ptr(74.5))
		if want := (Memory{Total: 1000 << 10, Used: 600 << 10, SwapTotal: 200 << 10, SwapUsed: 150 << 10}); got.Memory != want {
			t.Errorf("Memory = %+v, want %+v", got.Memory, want)
		}
		if got.GPUs == nil {
			t.Error("GPUs = nil, want an empty slice")
		}
	}
}

func TestIowaitGoingBack(t *testing.T) {
	prev := cpuTimes{total: 1000, idle: 500}
	checkPtr(t, "usage", cpuTimes{total: 1100, idle: 495}.usageSince(prev), ptr(100.0))
}

func TestReadCPUInfo(t *testing.T) {
	proc := newTree(t)
	thread := func(n, core string) string {
		return "processor\t: " + n + "\nmodel name\t: AMD Ryzen 5 3500U with Radeon Vega Mobile Gfx\nphysical id\t: 0\ncore id\t\t: " + core + "\n\n"
	}
	proc.write("cpuinfo", thread("0", "0")+thread("1", "0")+thread("2", "1")+thread("3", "1"))
	got := readCPUInfo(proc.dir)
	if got.CPUModel != "AMD Ryzen 5 3500U" || got.Cores != 2 || got.Threads != 4 {
		t.Errorf("readCPUInfo() = %+v", got)
	}

	// ARM has neither a model nor core IDs.
	proc.write("cpuinfo", "processor\t: 0\nBogoMIPS\t: 48.00\n\nprocessor\t: 1\nBogoMIPS\t: 48.00\n")
	if got := readCPUInfo(proc.dir); got.CPUModel != "" || got.Cores != 2 || got.Threads != 2 {
		t.Errorf("readCPUInfo(ARM) = %+v", got)
	}
}

func TestModelNames(t *testing.T) {
	for in, want := range map[string]string{
		"Intel(R) Core(TM) i7-8550U CPU @ 1.80GHz":      "Intel Core i7-8550U",
		"AMD Ryzen 9 5950X 16-Core Processor":           "AMD Ryzen 9 5950X",
		"12th Gen Intel(R) Core(TM) i5-1240P":           "12th Gen Intel Core i5-1240P",
		"AMD Ryzen 7 7840U w/ Radeon 780M Graphics":     "AMD Ryzen 7 7840U",
		"AMD Ryzen 5 3500U with Radeon Vega Mobile Gfx": "AMD Ryzen 5 3500U",
	} {
		proc := newTree(t)
		proc.write("cpuinfo", "processor : 0\nmodel name : "+in+"\n")
		if got := readCPUInfo(proc.dir).CPUModel; got != want {
			t.Errorf("model of %q = %q, want %q", in, got, want)
		}
	}
}
