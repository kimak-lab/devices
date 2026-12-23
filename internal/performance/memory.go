package performance

import (
	"strconv"
	"strings"
)

// Memory is the current use of RAM and swap, in bytes.
type Memory struct {
	Total uint64 `json:"total"`
	// Used leaves out caches that the kernel can free at any time.
	Used      uint64 `json:"used"`
	SwapTotal uint64 `json:"swapTotal"`
	SwapUsed  uint64 `json:"swapUsed"`
}

func readMemory(proc string) Memory {
	kb := map[string]uint64{}
	for line := range strings.Lines(readString(proc, "meminfo")) {
		key, value, _ := strings.Cut(line, ":")
		number, _, _ := strings.Cut(strings.TrimSpace(value), " ")
		if v, err := strconv.ParseUint(number, 10, 64); err == nil {
			kb[key] = v
		}
	}
	return Memory{
		Total:     kb["MemTotal"] * 1024,
		Used:      (kb["MemTotal"] - min(kb["MemAvailable"], kb["MemTotal"])) * 1024,
		SwapTotal: kb["SwapTotal"] * 1024,
		SwapUsed:  (kb["SwapTotal"] - min(kb["SwapFree"], kb["SwapTotal"])) * 1024,
	}
}
