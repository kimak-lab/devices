// Package power reads laptop and peripheral battery status from UPower.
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

	// EventState is emitted when a battery's level or status changes.
	EventState = "battery:state"
)

// deviceTypes maps the UPower Type property to its name.
var deviceTypes = map[uint32]string{
	0: "unknown", 1: "line-power", 2: "battery", 3: "ups", 4: "monitor",
	5: "mouse", 6: "keyboard", 7: "pda", 8: "phone", 9: "media-player",
	10: "tablet", 11: "computer", 12: "gaming-input", 13: "pen", 14: "touchpad",
	15: "modem", 16: "network", 17: "headset", 18: "speakers", 19: "headphones",
	20: "video", 21: "other-audio", 22: "remote-control", 23: "printer",
	24: "scanner", 25: "camera", 26: "wearable", 27: "toy", 28: "bluetooth-generic",
}

// deviceStates maps the UPower State property to its name.
var deviceStates = map[uint32]string{
	0: "unknown", 1: "charging", 2: "discharging", 3: "empty",
	4: "fully-charged", 5: "pending-charge", 6: "pending-discharge",
}

// Battery is a laptop or peripheral battery.
type Battery struct {
	Path       string  `json:"path"`
	NativePath string  `json:"nativePath"`
	Model      string  `json:"model"`
	Vendor     string  `json:"vendor"`
	Serial     string  `json:"serial"`
	Kind       string  `json:"kind"`
	State      string  `json:"state"`
	Percentage float64 `json:"percentage"`
	// PowerSupply reports whether the battery powers the laptop itself.
	PowerSupply bool `json:"powerSupply"`
	// TimeToEmpty and TimeToFull are in seconds; 0 means unknown.
	TimeToEmpty int64 `json:"timeToEmpty"`
	TimeToFull  int64 `json:"timeToFull"`
	// EnergyRate is in watts.
	EnergyRate float64 `json:"energyRate"`
	// Capacity is the battery health: full capacity as a percentage of the
	// design capacity, or 0 if unknown.
	Capacity  float64 `json:"capacity"`
	IconName  string  `json:"iconName"`
	UpdatedAt int64   `json:"updatedAt"`
}

// State is a snapshot of all batteries and the AC adapter.
type State struct {
	Available bool      `json:"available"`
	Error     string    `json:"error"`
	OnAC      bool      `json:"onAc"`
	Batteries []Battery `json:"batteries"`
}

// Service exposes battery information to the frontend.
type Service struct {
	emit    func(name string, data any)
	conn    *dbus.Conn
	connErr error
	refresh *debounce.Debouncer
	stop    chan struct{}
}

// New returns a Service that publishes state changes through emit.
func New(emit func(name string, data any)) *Service {
	s := &Service{emit: emit, stop: make(chan struct{})}
	s.refresh = debounce.New(200*time.Millisecond, func() { s.emit(EventState, s.GetState()) })
	return s
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		// Keep the app running; the Battery tab shows the error.
		s.connErr = err
		log.Printf("power: cannot connect to the system bus: %v", err)
		return nil
	}
	s.conn = conn
	signals := make(chan *dbus.Signal, 64)
	conn.Signal(signals)
	if err := conn.AddMatchSignal(dbus.WithMatchSender(busName)); err != nil {
		log.Printf("power: failed to subscribe to UPower signals: %v", err)
	}
	go func() {
		for range signals {
			s.refresh.Trigger()
		}
	}()
	// Some drivers do not signal every percentage change, so poll as well.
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

// GetState returns all batteries known to UPower.
func (s *Service) GetState() State {
	st := State{Batteries: []Battery{}}
	if s.conn == nil {
		st.Error = fmt.Sprintf("Cannot connect to D-Bus: %v", s.connErr)
		return st
	}
	root := s.conn.Object(busName, rootPath)

	var paths []dbus.ObjectPath
	if err := root.Call(upowerIface+".EnumerateDevices", 0).Store(&paths); err != nil {
		st.Error = "The UPower service is not running or cannot be accessed."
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
		if b, ok := readBattery(path, p); ok {
			st.Batteries = append(st.Batteries, b)
		}
	}

	// Laptop batteries first, then peripherals by name.
	sort.Slice(st.Batteries, func(i, j int) bool {
		a, b := st.Batteries[i], st.Batteries[j]
		if a.PowerSupply != b.PowerSupply {
			return a.PowerSupply
		}
		return strings.ToLower(a.Model) < strings.ToLower(b.Model)
	})
	return st
}

// readBattery converts the properties of a UPower device. It reports false for
// AC adapters and empty battery slots.
func readBattery(path dbus.ObjectPath, p map[string]dbus.Variant) (Battery, bool) {
	kind := deviceTypes[u32(p, "Type")]
	if kind == "line-power" {
		return Battery{}, false
	}
	// UPower still lists empty battery slots, with IsPresent set to false.
	if v, ok := p["IsPresent"]; ok {
		if present, _ := v.Value().(bool); !present {
			return Battery{}, false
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
	return b, true
}

// HistoryPoint is a battery level recorded at a point in time.
type HistoryPoint struct {
	Time       int64   `json:"time"`
	Percentage float64 `json:"percentage"`
	State      string  `json:"state"`
}

// GetHistory returns the battery levels recorded over the last given number of
// hours, oldest first. It is empty if UPower keeps no history for the device.
func (s *Service) GetHistory(devicePath string, hours int) ([]HistoryPoint, error) {
	out := []HistoryPoint{}
	if s.conn == nil {
		return out, fmt.Errorf("not connected to D-Bus: %v", s.connErr)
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
		return out, nil // Not every device has a history.
	}
	for _, r := range raw {
		// UPower marks gaps with zero-valued entries in the "unknown" state.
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
		return "Laptop battery"
	}
	return "Device (" + b.Kind + ")"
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
