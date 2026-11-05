// Package usb mendaftar perangkat USB dari sysfs dan memantau colok/cabut
// lewat netlink uevent kernel.
package usb

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"devices/internal/debounce"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	sysfsRoot = "/sys/bus/usb/devices"
	// EventState dikirim setiap kali ada perangkat USB yang dicolok/dicabut.
	EventState = "usb:state"
)

type Interface struct {
	Number string `json:"number"`
	Class  string `json:"class"`
	Driver string `json:"driver"`
}

type Device struct {
	// ID sysfs, mis. "1-2" atau "usb1".
	ID           string      `json:"id"`
	Bus          int         `json:"bus"`
	Address      int         `json:"address"`
	VendorID     string      `json:"vendorId"`
	ProductID    string      `json:"productId"`
	Manufacturer string      `json:"manufacturer"`
	Product      string      `json:"product"`
	Serial       string      `json:"serial"`
	// Kecepatan dalam Mbps (1.5, 12, 480, 5000, 10000, ...).
	SpeedMbps   float64     `json:"speedMbps"`
	USBVersion  string      `json:"usbVersion"`
	Class       string      `json:"class"`
	Removable   string      `json:"removable"`
	IsHub       bool        `json:"isHub"`
	IsRootHub   bool        `json:"isRootHub"`
	Parent      string      `json:"parent"`
	MaxPowerMA  int         `json:"maxPowerMa"`
	Interfaces  []Interface `json:"interfaces"`
}

type State struct {
	Error   string   `json:"error"`
	Live    bool     `json:"live"`
	Devices []Device `json:"devices"`
}

type Service struct {
	emit    func(name string, data any)
	refresh *debounce.Debouncer
	ids     *idDB
	live    bool
	stop    chan struct{}
}

func New(emit func(name string, data any)) *Service {
	s := &Service{emit: emit, ids: defaultDB, stop: make(chan struct{})}
	// Uevent datang beruntun (device + tiap interface); tunggu sebentar agar
	// atribut sysfs seperti "product" sudah tersedia.
	s.refresh = debounce.New(400*time.Millisecond, func() { s.emit(EventState, s.GetState()) })
	return s
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	events, err := watchUevents(s.stop)
	if err != nil {
		log.Printf("usb: netlink uevent tidak tersedia (%v), beralih ke polling", err)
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

// GetState mengembalikan semua perangkat USB, termasuk hub.
func (s *Service) GetState() State {
	st := State{Live: s.live, Devices: []Device{}}
	entries, err := os.ReadDir(sysfsRoot)
	if err != nil {
		st.Error = "Tidak bisa membaca " + sysfsRoot + ": " + err.Error()
		return st
	}

	ifaces := map[string][]Interface{}
	var devIDs []string
	for _, e := range entries {
		name := e.Name()
		if dev, num, ok := strings.Cut(name, ":"); ok {
			dir := filepath.Join(sysfsRoot, name)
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
		dir := filepath.Join(sysfsRoot, id)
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

		// Banyak perangkat murah tidak punya string descriptor; pakai usb.ids.
		vendor, product := s.ids.lookup(d.VendorID, d.ProductID)
		if d.Manufacturer == "" {
			d.Manufacturer = vendor
		}
		if d.Product == "" {
			d.Product = product
		}
		if d.Product == "" {
			d.Product = "Perangkat " + d.VendorID + ":" + d.ProductID
		}
		// Class 00 (per interface) dan ef (misc/IAD, mis. webcam) tidak informatif;
		// pakai kelas interface pertama.
		if (d.Class == "Per-interface" || d.Class == "Lain-lain") && len(d.Interfaces) > 0 {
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
	"00": "Per-interface", "01": "Audio", "02": "Komunikasi", "03": "HID",
	"05": "Physical", "06": "Gambar", "07": "Printer", "08": "Penyimpanan",
	"09": "Hub", "0a": "CDC Data", "0b": "Smart card", "0d": "Keamanan konten",
	"0e": "Video", "0f": "Kesehatan", "10": "Audio/Video", "11": "Billboard",
	"12": "USB-C Bridge", "dc": "Diagnostik", "e0": "Nirkabel",
	"ef": "Lain-lain", "fe": "Khusus aplikasi", "ff": "Khusus vendor",
}

func className(code string) string {
	code = strings.ToLower(code)
	if n, ok := classNames[code]; ok {
		return n
	}
	if code == "" {
		return ""
	}
	return "Kelas 0x" + code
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
