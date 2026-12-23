package performance

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const nvidiaTimeout = 3 * time.Second

// nvidiaReader runs nvidia-smi. That can take a second or more, so it runs in the
// background, and read returns the latest result.
type nvidiaReader struct {
	id    string
	query func(id string) GPUUsage

	mu      sync.Mutex
	idle    idleGate
	running bool
	latest  GPUUsage
}

func (r *nvidiaReader) read(now time.Time) GPUUsage {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running && r.idle.due(now) {
		r.running = true
		go func() {
			u := r.query(r.id)
			r.mu.Lock()
			defer r.mu.Unlock()
			r.running = false
			r.latest = u
			r.idle.record(u.Usage, now)
		}()
	}
	return r.latest
}

func queryNvidia(id string) GPUUsage {
	ctx, cancel := context.WithTimeout(context.Background(), nvidiaTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nvidia-smi", "--id="+id,
		"--query-gpu=utilization.gpu,memory.used,memory.total,temperature.gpu",
		"--format=csv,noheader,nounits")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return GPUUsage{}
	}
	return parseNvidia(string(out))
}

// parseNvidia reads a line such as "12, 345, 8192, 51". Values that a card does
// not support are "[N/A]" or "[Not Supported]".
func parseNvidia(out string) GPUUsage {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	f := strings.Split(line, ",")
	if len(f) != 4 {
		return GPUUsage{}
	}
	number := func(s string) *float64 {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return nil
		}
		return &v
	}
	mebibytes := func(s string) *uint64 {
		v := number(s)
		if v == nil {
			return nil
		}
		b := uint64(*v) << 20
		return &b
	}
	return GPUUsage{
		Usage:       number(f[0]),
		MemoryUsed:  mebibytes(f[1]),
		MemoryTotal: mebibytes(f[2]),
		Temperature: number(f[3]),
	}
}
