// Package network reads and controls Ethernet and Wi-Fi adapters through
// NetworkManager over D-Bus.
package network

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"devices/internal/debounce"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	busName      = "org.freedesktop.NetworkManager"
	rootPath     = dbus.ObjectPath("/org/freedesktop/NetworkManager")
	settingsPath = dbus.ObjectPath("/org/freedesktop/NetworkManager/Settings")
	objMgrPath   = dbus.ObjectPath("/org/freedesktop")

	nmIface       = "org.freedesktop.NetworkManager"
	deviceIface   = nmIface + ".Device"
	wiredIface    = deviceIface + ".Wired"
	wirelessIface = deviceIface + ".Wireless"
	apIface       = nmIface + ".AccessPoint"
	activeIface   = nmIface + ".Connection.Active"
	ip4Iface      = nmIface + ".IP4Config"
	ip6Iface      = nmIface + ".IP6Config"
	settingsIface = nmIface + ".Settings"
	profileIface  = settingsIface + ".Connection"
	propsIface    = "org.freedesktop.DBus.Properties"
	objMgrMethod  = "org.freedesktop.DBus.ObjectManager.GetManagedObjects"

	callTimeout    = 30 * time.Second
	connectTimeout = 60 * time.Second

	// EventState is emitted when an adapter or network changes.
	EventState = "network:state"
)

// Network is a Wi-Fi network in range of an adapter. Access points that share a
// name and a security type are shown as one network.
type Network struct {
	ApPath string `json:"apPath"`
	SSID   string `json:"ssid"`
	// Strength is a percentage.
	Strength int `json:"strength"`
	// Frequency is in MHz.
	Frequency int `json:"frequency"`
	// Security is "open", "owe", "wep", "wpa-psk", "sae" or "enterprise".
	Security string `json:"security"`
	Saved    bool   `json:"saved"`
	Active   bool   `json:"active"`
}

// Device is an Ethernet or Wi-Fi adapter.
type Device struct {
	Path      string `json:"path"`
	Interface string `json:"interface"`
	// Kind is "ethernet" or "wifi".
	Kind string `json:"kind"`
	// State is "unmanaged", "unavailable", "disconnected", "connecting",
	// "connected", "disconnecting", "failed" or "unknown".
	State     string `json:"state"`
	Driver    string `json:"driver"`
	HwAddress string `json:"hwAddress"`
	// SpeedMbps is the link speed, or 0 if unknown.
	SpeedMbps      int      `json:"speedMbps"`
	ConnectionName string   `json:"connectionName"`
	IPv4           []string `json:"ipv4"`
	IPv6           []string `json:"ipv6"`
	Gateway        string   `json:"gateway"`
	DNS            []string `json:"dns"`
	// LastScan changes whenever a Wi-Fi scan finishes.
	LastScan int64     `json:"lastScan"`
	Networks []Network `json:"networks"`
}

// State is a snapshot of all Ethernet and Wi-Fi adapters.
type State struct {
	Available   bool   `json:"available"`
	Error       string `json:"error"`
	WifiEnabled bool   `json:"wifiEnabled"`
	// WifiHardwareEnabled is false if a hardware switch blocks Wi-Fi.
	WifiHardwareEnabled bool     `json:"wifiHardwareEnabled"`
	Devices             []Device `json:"devices"`
}

// objects is the reply of GetManagedObjects.
type objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant

// Service exposes network adapters and Wi-Fi networks to the frontend.
type Service struct {
	emit    func(name string, data any)
	conn    *dbus.Conn
	connErr error
	refresh *debounce.Debouncer

	mu sync.Mutex
	// attempts holds the connection being set up on each device.
	attempts map[string]*attempt
}

// New returns a Service that publishes state changes through emit.
func New(emit func(name string, data any)) *Service {
	s := &Service{emit: emit, attempts: map[string]*attempt{}}
	s.refresh = debounce.New(300*time.Millisecond, func() { s.emit(EventState, s.GetState()) })
	return s
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		// Keep the app running; the Network tab shows the error.
		s.connErr = err
		log.Printf("network: cannot connect to the system bus: %v", err)
		return nil
	}
	s.conn = conn

	signals := make(chan *dbus.Signal, 256)
	conn.Signal(signals)
	if err := conn.AddMatchSignal(dbus.WithMatchSender(busName)); err != nil {
		log.Printf("network: failed to subscribe to NetworkManager signals: %v", err)
	}
	// NetworkManager sends nothing when it stops, so also watch its bus name.
	_ = conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, busName),
	)
	go func() {
		for range signals {
			s.refresh.Trigger()
		}
	}()
	return nil
}

func (s *Service) ServiceShutdown() error {
	s.refresh.Stop()
	if s.conn != nil {
		return s.conn.Close()
	}
	return nil
}

// GetState returns the current adapters and the Wi-Fi networks in range.
func (s *Service) GetState() State {
	st := State{Devices: []Device{}}
	if s.conn == nil {
		st.Error = fmt.Sprintf("Cannot connect to D-Bus: %v", s.connErr)
		return st
	}

	var objs objects
	err := s.call(objMgrPath, objMgrMethod).Store(&objs)
	root, ok := objs[rootPath][nmIface]
	if err != nil || !ok {
		st.Error = "NetworkManager is not running or cannot be accessed."
		return st
	}
	st.Available = true
	st.WifiEnabled = boolean(root, "WirelessEnabled")
	st.WifiHardwareEnabled = boolean(root, "WirelessHardwareEnabled")
	st.Devices = devices(objs, s.profiles())
	return st
}

// profiles returns the saved Wi-Fi profiles by network name, the most recently
// used first.
func (s *Service) profiles() map[string][]dbus.ObjectPath {
	out := map[string][]dbus.ObjectPath{}
	var paths []dbus.ObjectPath
	if err := s.call(settingsPath, settingsIface+".ListConnections").Store(&paths); err != nil {
		return out
	}
	lastUsed := map[dbus.ObjectPath]uint64{}
	for _, path := range paths {
		var settings map[string]map[string]dbus.Variant
		// Profiles of other users may not be readable.
		if err := s.call(path, profileIface+".GetSettings").Store(&settings); err != nil {
			continue
		}
		if ssid, used, ok := wifiProfile(settings); ok {
			out[ssid] = append(out[ssid], path)
			lastUsed[path] = used
		}
	}
	for _, p := range out {
		sort.Slice(p, func(i, j int) bool { return lastUsed[p[i]] > lastUsed[p[j]] })
	}
	return out
}

// call invokes a NetworkManager method and waits for the reply.
func (s *Service) call(path dbus.ObjectPath, method string, args ...any) *dbus.Call {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	return s.conn.Object(busName, path).CallWithContext(ctx, method, 0, args...)
}

func (s *Service) ready() error {
	if s.conn == nil {
		return fmt.Errorf("not connected to D-Bus: %v", s.connErr)
	}
	return nil
}

// asDBusError extracts a dbus.Error, which godbus returns both as a value and as
// a pointer.
func asDBusError(err error) (dbus.Error, bool) {
	var v dbus.Error
	if errors.As(err, &v) {
		return v, true
	}
	var p *dbus.Error
	if errors.As(err, &p) && p != nil {
		return *p, true
	}
	return dbus.Error{}, false
}

func str(p map[string]dbus.Variant, key string) string {
	s, _ := p[key].Value().(string)
	return s
}

func boolean(p map[string]dbus.Variant, key string) bool {
	b, _ := p[key].Value().(bool)
	return b
}

func u32(p map[string]dbus.Variant, key string) uint32 {
	n, _ := p[key].Value().(uint32)
	return n
}

func objPath(p map[string]dbus.Variant, key string) dbus.ObjectPath {
	o, _ := p[key].Value().(dbus.ObjectPath)
	return o
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
