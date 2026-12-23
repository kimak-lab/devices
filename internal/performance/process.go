package performance

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	topProcesses = 10
	// minInterval keeps CPU usage meaningful: the kernel counts in steps of 10 ms,
	// so a shorter interval would be mostly rounding. A sooner call, such as after
	// a change of sort order, gets the same measurements again.
	minInterval = 500 * time.Millisecond
	// The kernel cuts process names off at this length.
	maxCommLen = 15
	// pfKthread is the flag of kernel threads, from linux/sched.h.
	pfKthread = 0x00200000
)

// Process is a running program.
type Process struct {
	PID  int    `json:"pid"`
	Name string `json:"name"`
	// CPU is a percentage of all threads together, like CPU.Usage. It is null
	// until the second sample.
	CPU *float64 `json:"cpu"`
	// Memory is in bytes, without memory shared with other processes.
	Memory uint64 `json:"memory"`
}

// processKey identifies a process. The kernel reuses PIDs, so a PID alone is not
// enough.
type processKey struct {
	pid   int
	start uint64
}

type processStat struct {
	processKey
	name  string
	ticks uint64
}

type processSampler struct {
	last  time.Time
	total uint64 // cpuTimes.total
	ticks map[processKey]uint64
	list  []Process
}

func (s *processSampler) top(proc, sortBy string, now time.Time) []Process {
	if s.ticks == nil || now.Sub(s.last) >= minInterval {
		s.measure(proc, now)
	}
	slices.SortFunc(s.list, func(a, b Process) int {
		if sortBy != "memory" && a.CPU != nil && b.CPU != nil {
			if c := cmp.Compare(*b.CPU, *a.CPU); c != 0 {
				return c
			}
		}
		return cmp.Or(cmp.Compare(b.Memory, a.Memory), cmp.Compare(a.PID, b.PID))
	})
	out := append([]Process{}, s.list[:min(len(s.list), topProcesses)]...)
	for i := range out {
		out[i].Name = fullName(proc, out[i])
	}
	return out
}

func (s *processSampler) measure(proc string, now time.Time) {
	total := readCPUTimes(proc).total
	hasPrevious := s.ticks != nil && now.Sub(s.last) <= maxAge && total > s.total
	ticks := map[processKey]uint64{}
	list := []Process{}
	entries, _ := os.ReadDir(proc)
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join(proc, e.Name())
		st, ok := parseProcessStat(pid, readString(dir, "stat"))
		if !ok {
			continue // a kernel thread, or gone already
		}
		ticks[st.processKey] = st.ticks
		p := Process{PID: pid, Name: st.name, Memory: parseStatm(readString(dir, "statm"))}
		if hasPrevious {
			// A process missing from the previous sample started after it, so all of
			// its ticks are new.
			used := st.ticks - min(s.ticks[st.processKey], st.ticks)
			p.CPU = percent(float64(used), float64(total-s.total))
		}
		list = append(list, p)
	}
	s.last, s.total, s.ticks, s.list = now, total, ticks, list
}

func parseProcessStat(pid int, stat string) (processStat, bool) {
	// The name is in parentheses and may itself contain spaces and parentheses.
	open, end := strings.IndexByte(stat, '('), strings.LastIndexByte(stat, ')')
	if open < 0 || end < open {
		return processStat{}, false
	}
	// From the state on: field 3 in proc_pid_stat(5) is f[0] here.
	f := strings.Fields(stat[end+1:])
	if len(f) < 20 {
		return processStat{}, false
	}
	flags, _ := strconv.ParseUint(f[6], 10, 64)
	if flags&pfKthread != 0 {
		return processStat{}, false
	}
	user, _ := strconv.ParseUint(f[11], 10, 64)
	system, _ := strconv.ParseUint(f[12], 10, 64)
	start, _ := strconv.ParseUint(f[19], 10, 64)
	return processStat{processKey{pid, start}, stat[open+1 : end], user + system}, true
}

func parseStatm(statm string) uint64 {
	f := strings.Fields(statm)
	if len(f) < 3 {
		return 0
	}
	resident, _ := strconv.ParseUint(f[1], 10, 64)
	shared, _ := strconv.ParseUint(f[2], 10, 64)
	return (resident - min(shared, resident)) * uint64(os.Getpagesize())
}

// fullName restores a name that the kernel cut off, using the command line.
func fullName(proc string, p Process) string {
	if len(p.Name) < maxCommLen {
		return p.Name
	}
	command, _, _ := strings.Cut(readString(proc, strconv.Itoa(p.PID), "cmdline"), "\x00")
	if base := filepath.Base(command); strings.HasPrefix(base, p.Name) {
		// Some programs put their arguments in the first field.
		base, _, _ = strings.Cut(base, " ")
		if len(base) > len(p.Name) {
			return base
		}
	}
	return p.Name
}
