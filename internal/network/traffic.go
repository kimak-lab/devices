package network

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const netClassDir = "/sys/class/net"

// Traffic holds the bytes an adapter has received and sent. The counters only
// grow, but start over when the driver resets the adapter.
type Traffic struct {
	Interface string `json:"interface"`
	RxBytes   uint64 `json:"rxBytes"`
	TxBytes   uint64 `json:"txBytes"`
}

// GetTraffic returns the byte counters of every hardware adapter. The current
// speed is the difference between two calls.
func (s *Service) GetTraffic() []Traffic {
	return readTraffic(netClassDir)
}

func readTraffic(dir string) []Traffic {
	out := []Traffic{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		base := filepath.Join(dir, e.Name())
		// Virtual interfaces (loopback, bridges, tunnels) have no device.
		if _, err := os.Stat(filepath.Join(base, "device")); err != nil {
			continue
		}
		rx, rxErr := readCounter(filepath.Join(base, "statistics", "rx_bytes"))
		tx, txErr := readCounter(filepath.Join(base, "statistics", "tx_bytes"))
		if rxErr != nil || txErr != nil {
			continue // unplugged while reading
		}
		out = append(out, Traffic{Interface: e.Name(), RxBytes: rx, TxBytes: tx})
	}
	return out
}

func readCounter(path string) (uint64, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
}
