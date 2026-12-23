package performance

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"devices/internal/hwids"
)

const (
	// After this many readings without any load, a graphics card that can power
	// down is read only every idleInterval: reading it more often would keep it on
	// and drain the battery.
	idleReadings = 10
	idleInterval = 20 * time.Second
)

// GPU is a graphics card.
type GPU struct {
	// ID is the PCI address, e.g. "0000:04:00.0".
	ID     string `json:"id"`
	Name   string `json:"name"`
	Vendor string `json:"vendor"`
	Driver string `json:"driver"`
	// Measurable is false if the usage of this card cannot be read.
	Measurable bool `json:"measurable"`
	// Note explains what is missing from the measurements, if anything.
	Note string `json:"note"`
}

// GPUUsage is the current state of a graphics card. Memory is in bytes.
type GPUUsage struct {
	ID string `json:"id"`
	// Asleep is true while the card is powered down to save energy.
	Asleep      bool     `json:"asleep"`
	Usage       *float64 `json:"usage"`
	Temperature *float64 `json:"temperature"`
	MemoryUsed  *uint64  `json:"memoryUsed"`
	MemoryTotal *uint64  `json:"memoryTotal"`
	// Shared memory is the part of RAM that the card may use.
	SharedUsed  *uint64 `json:"sharedUsed"`
	SharedTotal *uint64 `json:"sharedTotal"`
}

type gpuDevice struct {
	GPU
	dir string // in sysfs
}

type gpuReader interface {
	read(now time.Time) GPUUsage
}

// vendorNames shortens the names in pci.ids.
var vendorNames = map[string]string{"1002": "AMD", "10de": "NVIDIA", "8086": "Intel"}

func findGPUs(sys string) []gpuDevice {
	root := filepath.Join(sys, "bus/pci/devices")
	entries, _ := os.ReadDir(root)
	var out []gpuDevice
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		if !strings.HasPrefix(readString(dir, "class"), "0x03") {
			continue
		}
		d := gpuDevice{GPU: GPU{ID: e.Name()}, dir: dir}
		if link, err := os.Readlink(filepath.Join(dir, "driver")); err == nil {
			d.Driver = filepath.Base(link)
		}
		vendorID := strings.TrimPrefix(readString(dir, "vendor"), "0x")
		deviceID := strings.TrimPrefix(readString(dir, "device"), "0x")
		vendor, name := hwids.LookupPCI(vendorID, deviceID)
		d.Vendor = vendorNames[vendorID]
		if d.Vendor == "" {
			d.Vendor = vendor
		}
		d.Name = marketingName(name)
		if d.Name == "" {
			d.Name = "Graphics " + vendorID + ":" + deviceID
		}

		switch d.Driver {
		case "amdgpu":
			d.Measurable = true
		case "nvidia":
			_, err := exec.LookPath("nvidia-smi")
			d.Measurable = err == nil
			if err != nil {
				d.Note = "Install nvidia-smi to see the usage of this card."
			}
		case "i915", "xe":
			d.Measurable = true
			d.Note = "Only counts the programs that you run, not those of the system or other users."
		case "":
			d.Note = "This card has no driver, so its usage is not available."
		default:
			d.Note = "Usage is not available for the " + d.Driver + " driver."
		}
		out = append(out, d)
	}
	return out
}

// marketingName returns the part in brackets of a name such as
// "TigerLake-LP GT2 [Iris Xe Graphics]", or the whole name if there is none.
func marketingName(name string) string {
	open, end := strings.LastIndexByte(name, '['), strings.LastIndexByte(name, ']')
	if open >= 0 && end > open+1 {
		return name[open+1 : end]
	}
	return name
}

func newGPUReader(d gpuDevice, proc string) gpuReader {
	var r gpuReader
	switch {
	case !d.Measurable:
		return unknownReader{}
	case d.Driver == "amdgpu":
		r = &amdReader{dir: d.dir, idle: newIdleGate(d.dir)}
	case d.Driver == "nvidia":
		r = &nvidiaReader{id: d.ID, idle: newIdleGate(d.dir), query: queryNvidia}
	default:
		r = &fdinfoReader{dir: d.dir, id: d.ID, proc: proc}
	}
	return sleepReader{d.dir, r}
}

type unknownReader struct{}

func (unknownReader) read(time.Time) GPUUsage { return GPUUsage{} }

// sleepReader leaves a card alone while it is powered down, because reading it
// would wake it up.
type sleepReader struct {
	dir string
	gpuReader
}

func (r sleepReader) read(now time.Time) GPUUsage {
	if readString(r.dir, "power/runtime_status") == "suspended" {
		return GPUUsage{Asleep: true, Usage: new(float64)}
	}
	return r.gpuReader.read(now)
}

// idleGate decides when a card may be read again.
type idleGate struct {
	canSleep bool
	idle     int
	last     time.Time
}

func newIdleGate(dir string) idleGate {
	// The card that drives the screen stays on anyway.
	return idleGate{canSleep: readString(dir, "power/control") == "auto" && readString(dir, "boot_vga") != "1"}
}

func (g *idleGate) due(now time.Time) bool {
	return !g.canSleep || g.idle < idleReadings || now.Sub(g.last) >= idleInterval
}

func (g *idleGate) record(usage *float64, now time.Time) {
	g.last = now
	if usage != nil && *usage == 0 {
		g.idle++
	} else {
		g.idle = 0
	}
}

// amdReader reads the counters that amdgpu keeps in sysfs.
type amdReader struct {
	dir    string
	idle   idleGate
	latest GPUUsage
}

func (r *amdReader) read(now time.Time) GPUUsage {
	if !r.idle.due(now) {
		return r.latest
	}
	u := GPUUsage{
		Temperature: readDeviceTemperature(r.dir),
		MemoryUsed:  readUint(r.dir, "mem_info_vram_used"),
		MemoryTotal: readUint(r.dir, "mem_info_vram_total"),
		SharedUsed:  readUint(r.dir, "mem_info_gtt_used"),
		SharedTotal: readUint(r.dir, "mem_info_gtt_total"),
	}
	if busy := readUint(r.dir, "gpu_busy_percent"); busy != nil {
		u.Usage = percent(float64(*busy), 100)
	}
	r.idle.record(u.Usage, now)
	r.latest = u
	return u
}

func readDeviceTemperature(dir string) *float64 {
	files, _ := filepath.Glob(filepath.Join(dir, "hwmon/hwmon*/temp1_input"))
	if len(files) == 0 {
		return nil
	}
	return readTemperature(files[0])
}
