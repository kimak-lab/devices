// Package power membaca status baterai laptop dan perangkat periferal dari UPower.
package power

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"devices/internal/debounce"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	busName     = "org.freedesktop.UPower"
	rootPath    = dbus.ObjectPath("/org/freedesktop/UPower")
	upowerIface = "org.freedesktop.UPower"
	deviceIface = "org.freedesktop.UPower.Device"

	// EventState dikirim setiap kali level atau status baterai berubah.
	EventState = "battery:state"
)

// Nilai enum Type dari UPower.
var deviceTypes = map[uint32]string{
	0: "unknown", 1: "line-power", 2: "battery", 3: "ups", 4: "monitor",
	5: "mouse", 6: "keyboard", 7: "pda", 8: "phone", 9: "media-player",
	10: "tablet", 11: "computer", 12: "gaming-input", 13: "pen", 14: "touchpad",
	15: "modem", 16: "network", 17: "headset", 18: "speakers", 19: "headphones",
	20: "video", 21: "other-audio", 22: "remote-control", 23: "printer",
	24: "scanner", 25: "camera", 26: "wearable", 27: "toy", 28: "bluetooth-generic",
}

// Nilai enum State dari UPower.
var deviceStates = map[uint32]string{
	0: "unknown", 1: "charging", 2: "discharging", 3: "empty",
	4: "fully-charged", 5: "pending-charge", 6: "pending-discharge",
}

type Battery struct {
	Path       string  `json:"path"`
	NativePath string  `json:"nativePath"`
	Model      string  `json:"model"`
	Vendor     string  `json:"vendor"`
	Serial     string  `json:"serial"`
	Kind       string  `json:"kind"`
	State      string  `json:"state"`
	Percentage float64 `json:"percentage"`
	// PowerSupply true untuk baterai yang menyuplai daya sistem (baterai laptop).
	PowerSupply bool `json:"powerSupply"`
	// Detik sampai habis/penuh; 0 jika tidak diketahui.
	TimeToEmpty int64   `json:"timeToEmpty"`
	TimeToFull  int64   `json:"timeToFull"`
	EnergyRate  float64 `json:"energyRate"`
	// Kapasitas saat ini terhadap kapasitas desain (kesehatan baterai), 0 jika tidak ada.
	Capacity  float64 `json:"capacity"`
	IconName  string  `json:"iconName"`
	UpdatedAt int64   `json:"updatedAt"`
}

type State struct {
	Available bool      `json:"available"`
	Error     string    `json:"error"`
	OnAC      bool      `json:"onAc"`
	Batteries []Battery `json:"batteries"`
}

type Service struct {
	emit    func(name string, data any)
	conn    *dbus.Conn
	connErr error
	refresh *debounce.Debouncer
	stop    chan struct{}
}

func New(emit func(name string, data any)) *Service {
	s := &Service{emit: emit, stop: make(chan struct{})}
	s.refresh = debounce.New(200*time.Millisecond, func() { s.emit(EventState, s.GetState()) })
	return s
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		s.connErr = err
		log.Printf("power: tidak bisa terhubung ke system bus: %v", err)
		return nil
	}
	s.conn = conn
	signals := make(chan *dbus.Signal, 64)
	conn.Signal(signals)
	if err := conn.AddMatchSignal(dbus.WithMatchSender(busName)); err != nil {
		log.Printf("power: gagal subscribe sinyal UPower: %v", err)
	}
	go func() {
		for range signals {
			s.refresh.Trigger()
		}
	}()
	// Beberapa driver tidak mengirim PropertiesChanged untuk setiap perubahan
	// persen, jadi segarkan juga secara berkala.
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				s.refresh.Trigger()
			case <-s.stop:
				return
			}
		}
	}()
	return nil
}

func (s *Service) ServiceShutdown() error {
	close(s.stop)
	s.refresh.Stop()
	if s.conn != nil {
		return s.conn.Close()
	}
	return nil
}

// GetState mengembalikan semua baterai yang terdeteksi UPower.
func (s *Service) GetState() State {
	st := State{Batteries: []Battery{}}
	if s.conn == nil {
		st.Error = fmt.Sprintf("Tidak bisa terhubung ke D-Bus: %v", s.connErr)
		return st
	}
	root := s.conn.Object(busName, rootPath)

	var paths []dbus.ObjectPath
	if err := root.Call(upowerIface+".EnumerateDevices", 0).Store(&paths); err != nil {
		st.Error = "Layanan UPower tidak berjalan atau tidak bisa diakses."
		return st
	}
	st.Available = true
	if v, err := root.GetProperty(upowerIface + ".OnBattery"); err == nil {
		onBattery, _ := v.Value().(bool)
		st.OnAC = !onBattery
	}

	for _, path := range paths {
		var p map[string]dbus.Variant
		err := s.conn.Object(busName, path).
			Call("org.freedesktop.DBus.Properties.GetAll", 0, deviceIface).Store(&p)
		if err != nil {
			continue
		}
		kind := deviceTypes[u32(p, "Type")]
		if kind == "line-power" {
			continue
		}
		// Baterai laptop yang slotnya kosong tetap muncul dengan IsPresent=false.
		if v, ok := p["IsPresent"]; ok {
			if present, _ := v.Value().(bool); !present {
				continue
			}
		}
		b := Battery{
			Path:        string(path),
			NativePath:  str(p, "NativePath"),
			Model:       str(p, "Model"),
			Vendor:      str(p, "Vendor"),
			Serial:      str(p, "Serial"),
			Kind:        kind,
			State:       deviceStates[u32(p, "State")],
			Percentage:  f64(p, "Percentage"),
			PowerSupply: boolean(p, "PowerSupply"),
			TimeToEmpty: i64(p, "TimeToEmpty"),
			TimeToFull:  i64(p, "TimeToFull"),
			EnergyRate:  f64(p, "EnergyRate"),
			Capacity:    f64(p, "Capacity"),
			IconName:    str(p, "IconName"),
			UpdatedAt:   int64(u64(p, "UpdateTime")),
		}
		if b.Model == "" {
			b.Model = defaultName(b)
		}
		st.Batteries = append(st.Batteries, b)
	}

	// Baterai laptop dulu, lalu perangkat lain urut nama.
	sort.Slice(st.Batteries, func(i, j int) bool {
		a, b := st.Batteries[i], st.Batteries[j]
		if a.PowerSupply != b.PowerSupply {
			return a.PowerSupply
		}
		return strings.ToLower(a.Model) < strings.ToLower(b.Model)
	})
	return st
}

// HistoryPoint adalah satu titik riwayat level baterai.
type HistoryPoint struct {
	Time       int64   `json:"time"`
	Percentage float64 `json:"percentage"`
	State      string  `json:"state"`
}

// GetHistory mengembalikan riwayat level baterai perangkat UPower selama
// `hours` jam terakhir, urut dari yang terlama. Kosong jika UPower tidak
// menyimpan riwayat untuk perangkat ini.
func (s *Service) GetHistory(devicePath string, hours int) ([]HistoryPoint, error) {
	out := []HistoryPoint{}
	if s.conn == nil {
		return out, fmt.Errorf("tidak terhubung ke D-Bus: %v", s.connErr)
	}
	hours = max(1, min(hours, 24*30))
	var raw []struct {
		Time  uint32
		Value float64
		State uint32
	}
	err := s.conn.Object(busName, dbus.ObjectPath(devicePath)).
		Call(deviceIface+".GetHistory", 0, "charge", uint32(hours*3600), uint32(200)).Store(&raw)
	if err != nil {
		return out, nil // perangkat tanpa riwayat: bukan error bagi pengguna
	}
	for _, r := range raw {
		// UPower menyisipkan entri state "unknown" bernilai 0 sebagai penanda jeda.
		if r.State == 0 {
			continue
		}
		out = append(out, HistoryPoint{Time: int64(r.Time), Percentage: r.Value, State: deviceStates[r.State]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	return out, nil
}

func defaultName(b Battery) string {
	if b.PowerSupply {
		return "Baterai laptop"
	}
	return "Perangkat (" + b.Kind + ")"
}

func str(p map[string]dbus.Variant, k string) string {
	s, _ := p[k].Value().(string)
	return s
}

func boolean(p map[string]dbus.Variant, k string) bool {
	b, _ := p[k].Value().(bool)
	return b
}

func f64(p map[string]dbus.Variant, k string) float64 {
	f, _ := p[k].Value().(float64)
	return f
}

func i64(p map[string]dbus.Variant, k string) int64 {
	n, _ := p[k].Value().(int64)
	return n
}

func u32(p map[string]dbus.Variant, k string) uint32 {
	n, _ := p[k].Value().(uint32)
	return n
}

func u64(p map[string]dbus.Variant, k string) uint64 {
	n, _ := p[k].Value().(uint64)
	return n
}
