package performance

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// CPU is the current state of the processor.
type CPU struct {
	// Usage is a percentage of all threads together.
	Usage *float64 `json:"usage"`
	// MHz is the average clock speed.
	MHz *float64 `json:"mhz"`
	// Temperature is in degrees Celsius.
	Temperature *float64 `json:"temperature"`
}

// cpuTimes counts the clock ticks of all threads since boot.
type cpuTimes struct{ total, idle uint64 }

func readCPUTimes(proc string) cpuTimes {
	line, _, _ := strings.Cut(readString(proc, "stat"), "\n")
	fields := strings.Fields(line)
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTimes{}
	}
	var t cpuTimes
	// user nice system idle iowait irq softirq steal. The guest times that follow
	// are already part of user and nice.
	for i, f := range fields[1:min(len(fields), 9)] {
		v, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			return cpuTimes{}
		}
		t.total += v
		if i == 3 || i == 4 {
			t.idle += v
		}
	}
	return t
}

func (t cpuTimes) usageSince(prev cpuTimes) *float64 {
	if prev.total == 0 || t.total <= prev.total {
		return nil
	}
	total := float64(t.total - prev.total)
	// The kernel may lower iowait, so idle can go backwards.
	idle := max(float64(t.idle)-float64(prev.idle), 0)
	return percent(total-idle, total)
}

func readFrequency(sys string) *float64 {
	files, _ := filepath.Glob(filepath.Join(sys, "devices/system/cpu/cpufreq/policy*/scaling_cur_freq"))
	var sum float64
	n := 0
	for _, f := range files {
		if khz := readUint(f); khz != nil {
			sum += float64(*khz)
			n++
		}
	}
	if n == 0 {
		return nil
	}
	mhz := sum / float64(n) / 1000
	return &mhz
}

// cpuSensors are the hwmon drivers whose first sensor is the whole processor.
var cpuSensors = map[string]bool{"k10temp": true, "zenpower": true, "coretemp": true, "cpu_thermal": true}

func readCPUTemperature(sys string) *float64 {
	dirs, _ := filepath.Glob(filepath.Join(sys, "class/hwmon/hwmon*"))
	for _, dir := range dirs {
		if cpuSensors[readString(dir, "name")] {
			if t := readTemperature(dir, "temp1_input"); t != nil {
				return t
			}
		}
	}
	return nil
}

// modelNoise matches the parts of a model name that only repeat other details:
// trademarks, the base clock, the core count, and the built-in graphics.
var modelNoise = regexp.MustCompile(`\((R|TM|r|tm)\)|( CPU)? @ .*$| \d+-Core Processor| (with|w/) Radeon .*$`)

func readCPUInfo(proc string) Info {
	var info Info
	b, err := os.ReadFile(filepath.Join(proc, "cpuinfo"))
	if err != nil {
		return info
	}
	cores := map[string]bool{}
	socket := ""
	for line := range strings.Lines(string(b)) {
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "processor":
			info.Threads++
		case "model name":
			if info.CPUModel == "" {
				info.CPUModel = strings.Join(strings.Fields(modelNoise.ReplaceAllString(value, "")), " ")
			}
		case "physical id":
			socket = value
		case "core id":
			cores[socket+":"+value] = true
		}
	}
	info.Cores = len(cores)
	if info.Cores == 0 {
		info.Cores = info.Threads
	}
	return info
}
