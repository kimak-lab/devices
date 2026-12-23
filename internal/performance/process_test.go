package performance

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func stat(pid int, name string, flags, user, system, start uint64) string {
	return fmt.Sprintf("%d (%s) S 1 1 1 0 -1 %d 0 0 0 0 %d %d 0 0 20 0 1 0 %d 1000 10 0\n", pid, name, flags, user, system, start)
}

func TestTopProcesses(t *testing.T) {
	proc := newTree(t)
	page := uint64(os.Getpagesize())
	start := time.Unix(1000, 0)
	var s processSampler

	proc.write("stat", "cpu 1000 0 0 0 0 0 0 0\n")
	proc.write("10/stat", stat(10, "Web (Content) 1", 0, 100, 50, 5))
	proc.write("10/statm", "900 300 100 1 0 1 0\n")
	proc.write("20/stat", stat(20, "bash", 0, 10, 0, 6))
	proc.write("20/statm", "900 500 100 1 0 1 0\n")
	proc.write("30/stat", stat(30, "kworker/0:1", pfKthread, 900, 0, 1))
	proc.write("self/stat", stat(10, "self", 0, 0, 0, 5))

	got := s.top(proc.dir, "cpu", start)
	if len(got) != 2 {
		t.Fatalf("got %d processes, want 2 (no kernel threads): %+v", len(got), got)
	}
	// No CPU usage yet, so the list falls back to memory.
	if got[0].PID != 20 || got[0].CPU != nil || got[0].Memory != 400*page {
		t.Errorf("first process = %+v", got[0])
	}
	if got[1].Name != "Web (Content) 1" {
		t.Errorf("name = %q", got[1].Name)
	}

	// 200 ticks pass: PID 10 uses 50 of them, PID 20 now belongs to another
	// process that used 20, and PID 40 is new.
	proc.write("stat", "cpu 1200 0 0 0 0 0 0 0\n")
	proc.write("10/stat", stat(10, "Web (Content) 1", 0, 120, 80, 5))
	proc.write("20/stat", stat(20, "zsh", 0, 20, 0, 99))
	proc.write("40/stat", stat(40, "gnome-control-c", 0, 100, 0, 98))
	proc.write("40/statm", "900 200 100 1 0 1 0\n")
	proc.write("40/cmdline", "/usr/bin/gnome-control-center\x00--verbose\x00")

	got = s.top(proc.dir, "cpu", start.Add(time.Second))
	want := []struct {
		name string
		cpu  float64
	}{{"gnome-control-center", 50}, {"Web (Content) 1", 25}, {"zsh", 10}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if got[i].Name != w.name {
			t.Errorf("process %d = %q, want %q", i, got[i].Name, w.name)
		}
		checkPtr(t, w.name, got[i].CPU, &w.cpu)
	}

	// Too soon to measure again: a new order, but the same numbers.
	proc.write("stat", "cpu 1201 0 0 0 0 0 0 0\n")
	got = s.top(proc.dir, "memory", start.Add(time.Second+minInterval/2))
	if got[0].Name != "zsh" {
		t.Errorf("most memory right after = %q, want zsh", got[0].Name)
	}
	checkPtr(t, "CPU right after", got[0].CPU, ptr(10.0))
	proc.write("stat", "cpu 9000 0 0 0 0 0 0 0\n")
	if got := s.top(proc.dir, "cpu", start.Add(time.Minute)); got[0].CPU != nil {
		t.Errorf("CPU after a pause = %v, want nil", *got[0].CPU)
	}
}

func TestTopProcessesLimit(t *testing.T) {
	proc := newTree(t)
	proc.write("stat", "cpu 1000 0 0 0 0 0 0 0\n")
	for pid := 1; pid <= topProcesses+5; pid++ {
		proc.write(fmt.Sprintf("%d/stat", pid), stat(pid, "p", 0, 0, 0, 1))
	}
	var s processSampler
	if got := s.top(proc.dir, "cpu", time.Unix(1000, 0)); len(got) != topProcesses {
		t.Errorf("got %d processes, want %d", len(got), topProcesses)
	}
}

func TestParseProcessStatInvalid(t *testing.T) {
	for _, in := range []string{"", "1 (a", "1 (a) S 1", strings.Repeat("x ", 40)} {
		if _, ok := parseProcessStat(1, in); ok {
			t.Errorf("parseProcessStat(%q) succeeded", in)
		}
	}
}
