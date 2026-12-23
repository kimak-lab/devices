package performance

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// scanInterval is how often to look for programs that opened a graphics card.
// Going through the open files of every process is too slow to do each second.
const scanInterval = 5 * time.Second

// fdinfoReader adds up how long each program kept the engines of a card busy.
// Intel drivers have no total for the whole card that a normal user may read. The
// format is described in the kernel's Documentation/gpu/drm-usage-stats.rst.
type fdinfoReader struct {
	dir, id, proc string

	files    []string
	lastScan time.Time
	last     time.Time
	clients  map[string]drmClient // by client ID
}

type drmClient map[string]drmEngine // by engine name

type drmEngine struct {
	busy uint64 // nanoseconds (i915) or cycles (xe)
	// total counts the cycles that passed, busy or not. It is 0 if busy is in
	// nanoseconds.
	total    uint64
	capacity uint64 // number of engines with this name
}

func (r *fdinfoReader) read(now time.Time) GPUUsage {
	if now.Sub(r.lastScan) >= scanInterval {
		r.files = findDRMFiles(r.proc)
		r.lastScan = now
	}
	clients := map[string]drmClient{}
	for _, f := range r.files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue // closed since the scan
		}
		// Several files may belong to one client, and then have the same counters.
		if id, device, c := parseFdinfo(string(b)); id != "" && device == r.id {
			clients[id] = c
		}
	}
	u := GPUUsage{Temperature: readDeviceTemperature(r.dir)}
	if r.clients != nil {
		u.Usage = busiestEngine(r.clients, clients, now.Sub(r.last))
	}
	r.clients, r.last = clients, now
	return u
}

func findDRMFiles(proc string) []string {
	var out []string
	entries, _ := os.ReadDir(proc)
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		// Fails for processes of other users.
		fds, err := os.ReadDir(filepath.Join(proc, e.Name(), "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(proc, e.Name(), "fd", fd.Name()))
			if err == nil && strings.HasPrefix(target, "/dev/dri/") {
				out = append(out, filepath.Join(proc, e.Name(), "fdinfo", fd.Name()))
			}
		}
	}
	return out
}

func parseFdinfo(text string) (id, device string, c drmClient) {
	c = drmClient{}
	for line := range strings.Lines(text) {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch key {
		case "drm-client-id":
			id = value
			continue
		case "drm-pdev":
			device = value
			continue
		}
		number, _, _ := strings.Cut(value, " ") // drop the unit
		n, err := strconv.ParseUint(number, 10, 64)
		if err != nil {
			continue
		}
		// The capacity prefix must be tried before the shorter "drm-engine-".
		if name, ok := strings.CutPrefix(key, "drm-engine-capacity-"); ok {
			e := c[name]
			e.capacity = n
			c[name] = e
		} else if name, ok := strings.CutPrefix(key, "drm-total-cycles-"); ok {
			e := c[name]
			e.total = n
			c[name] = e
		} else if name, ok := strings.CutPrefix(key, "drm-engine-"); ok {
			e := c[name]
			e.busy = n
			c[name] = e
		} else if name, ok := strings.CutPrefix(key, "drm-cycles-"); ok {
			e := c[name]
			e.busy = n
			c[name] = e
		}
	}
	return id, device, c
}

// busiestEngine returns the usage of the engine with the most work. Engines run
// side by side, so adding them up would go over 100%.
func busiestEngine(prev, cur map[string]drmClient, elapsed time.Duration) *float64 {
	usage := map[string]float64{}
	for id, c := range cur {
		before, ok := prev[id]
		if !ok {
			continue // no starting point yet
		}
		for name, e := range c {
			p := before[name]
			whole := float64(elapsed.Nanoseconds())
			if e.total > 0 {
				whole = float64(e.total) - float64(p.total)
			}
			whole *= float64(max(e.capacity, 1))
			if whole > 0 && e.busy > p.busy {
				usage[name] += float64(e.busy-p.busy) / whole
			}
		}
	}
	busiest := 0.0
	for _, u := range usage {
		busiest = max(busiest, u)
	}
	return percent(busiest, 1)
}
