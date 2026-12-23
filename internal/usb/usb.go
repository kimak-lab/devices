// Package usb lists USB devices from sysfs and watches for hotplug events through
// kernel uevents.
package usb

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"devices/internal/debounce"
	"devices/internal/hwids"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	sysfsRoot = "/sys/bus/usb/devices"
	// EventState is emitted when a USB device is plugged in or removed.
	EventState = "usb:state"
)

// Interface is a single interface of a USB device.
type Interface struct {
	Number string `json:"number"`
	Class  string `json:"class"`
	Driver string `json:"driver"`
}

// Device is a USB device or hub.
type Device struct {
	// ID is the sysfs name, e.g. "1-2" or "usb1".
	ID           string      `json:"id"`
	Bus          int         `json:"bus"`
	Address      int         `json:"address"`
	VendorID     string      `json:"vendorId"`
	ProductID    string      `json:"productId"`
	Manufacturer string      `json:"manufacturer"`
	Product      string      `json:"product"`
	Serial       string      `json:"serial"`
	SpeedMbps    float64     `json:"speedMbps"`
	USBVersion   string      `json:"usbVersion"`
	Class        string      `json:"class"`
	Removable    string      `json:"removable"`
	IsHub        bool        `json:"isHub"`
	IsRootHub    bool        `json:"isRootHub"`
	Parent       string      `json:"parent"`
	MaxPowerMA   int         `json:"maxPowerMa"`
	Interfaces   []Interface `json:"interfaces"`
}

// State is a snapshot of the connected USB devices.
type State struct {
	Error string `json:"error"`
	// Live is false when uevents are unavailable and sysfs is polled instead.
	Live    bool     `json:"live"`
	Devices []Device `json:"devices"`
}

// Service exposes USB devices to the frontend.
type Service struct {
	emit    func(name string, data any)
	refresh *debounce.Debouncer
	live    bool
	stop    chan struct{}
}

// New returns a Service that publishes state changes through emit.
func New(emit func(name string, data any)) *Service {
	s := &Service{emit: emit, stop: make(chan struct{})}
	// Uevents arrive in bursts (one per device and interface), and sysfs
	// attributes such as "product" may not be readable right away.
	s.refresh = debounce.New(400*time.Millisecond, func() { s.emit(EventState, s.GetState()) })
	return s
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	events, err := watchUevents(s.stop)
	if err != nil {
		log.Printf("usb: netlink uevent unavailable (%v), falling back to polling", err)
		go s.poll()
		return nil
	}
	s.live = true
	go func() {
		for subsystem := range events {
			if subsystem == "usb" {
				s.refresh.Trigger()
			}
		}
	}()
	return nil
}

func (s *Service) ServiceShutdown() error {
	close(s.stop)
	s.refresh.Stop()
	return nil
}

func (s *Service) poll() {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	prev := ""
	for {
		select {
		case <-t.C:
			entries, _ := os.ReadDir(sysfsRoot)
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			cur := strings.Join(names, ",")
			if cur != prev {
				prev = cur
				s.refresh.Trigger()
			}
		case <-s.stop:
			return
		}
	}
}

// GetState returns all connected USB devices, including hubs.
func (s *Service) GetState() State {
	st := readState(sysfsRoot)
	st.Live = s.live
	return st
}

func readState(root string) State {
	st := State{Devices: []Device{}}
	entries, err := os.ReadDir(root)
	if err != nil {
		st.Error = fmt.Sprintf("Cannot read the USB devices: %v", err)
		return st
	}

	ifaces := map[string][]Interface{}
	var devIDs []string
	for _, e := range entries {
		name := e.Name()
		if dev, num, ok := strings.Cut(name, ":"); ok {
			dir := filepath.Join(root, name)
			ifaces[dev] = append(ifaces[dev], Interface{
				Number: num,
				Class:  className(read(dir, "bInterfaceClass")),
				Driver: driverName(dir),
			})
			continue
		}
		devIDs = append(devIDs, name)
	}

	for _, id := range devIDs {
		dir := filepath.Join(root, id)
		d := Device{
			ID:           id,
			Bus:          atoi(read(dir, "busnum")),
			Address:      atoi(read(dir, "devnum")),
			VendorID:     read(dir, "idVendor"),
			ProductID:    read(dir, "idProduct"),
			Manufacturer: read(dir, "manufacturer"),
			Product:      read(dir, "product"),
			Serial:       read(dir, "serial"),
			USBVersion:   strings.TrimSpace(read(dir, "version")),
			Class:        className(read(dir, "bDeviceClass")),
			Removable:    read(dir, "removable"),
			IsRootHub:    strings.HasPrefix(id, "usb"),
			Interfaces:   ifaces[id],
		}
		d.SpeedMbps, _ = strconv.ParseFloat(read(dir, "speed"), 64)
		d.IsHub = read(dir, "bDeviceClass") == "09"
		d.MaxPowerMA = atoi(strings.TrimSuffix(read(dir, "bMaxPower"), "mA"))
		if i := strings.LastIndex(id, "."); i > 0 {
			d.Parent = id[:i]
		} else if b, _, ok := strings.Cut(id, "-"); ok {
			d.Parent = "usb" + b
		}
		if d.Interfaces == nil {
			d.Interfaces = []Interface{}
		}
		sort.Slice(d.Interfaces, func(i, j int) bool { return d.Interfaces[i].Number < d.Interfaces[j].Number })

		// Many cheap devices lack string descriptors, so fall back to usb.ids.
		vendor, product := hwids.LookupUSB(d.VendorID, d.ProductID)
		if d.Manufacturer == "" {
			d.Manufacturer = vendor
		}
		if d.Product == "" {
			d.Product = product
		}
		if d.Product == "" {
			d.Product = "Device " + d.VendorID + ":" + d.ProductID
		}
		// Classes 00 (per interface) and ef (miscellaneous, e.g. webcams) say
		// nothing about the device, so use the class of its first interface.
		if (d.Class == "Per-interface" || d.Class == "Miscellaneous") && len(d.Interfaces) > 0 {
			d.Class = d.Interfaces[0].Class
		}
		st.Devices = append(st.Devices, d)
	}

	sort.Slice(st.Devices, func(i, j int) bool {
		a, b := st.Devices[i], st.Devices[j]
		if a.Bus != b.Bus {
			return a.Bus < b.Bus
		}
		if a.IsRootHub != b.IsRootHub {
			return a.IsRootHub
		}
		return a.ID < b.ID
	})
	return st
}

var classNames = map[string]string{
	"00": "Per-interface", "01": "Audio", "02": "Communications", "03": "HID",
	"05": "Physical", "06": "Imaging", "07": "Printer", "08": "Storage",
	"09": "Hub", "0a": "CDC Data", "0b": "Smart card", "0d": "Content security",
	"0e": "Video", "0f": "Personal healthcare", "10": "Audio/Video", "11": "Billboard",
	"12": "USB-C Bridge", "dc": "Diagnostic", "e0": "Wireless",
	"ef": "Miscellaneous", "fe": "Application specific", "ff": "Vendor specific",
}

func className(code string) string {
	code = strings.ToLower(code)
	if n, ok := classNames[code]; ok {
		return n
	}
	if code == "" {
		return ""
	}
	return "Class 0x" + code
}

func driverName(dir string) string {
	target, err := os.Readlink(filepath.Join(dir, "driver"))
	if err != nil {
		return ""
	}
	return filepath.Base(target)
}

func read(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
