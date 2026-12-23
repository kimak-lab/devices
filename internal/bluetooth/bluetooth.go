// Package bluetooth reads and controls Bluetooth devices through BlueZ over D-Bus.
package bluetooth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"devices/internal/debounce"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	busName       = "org.bluez"
	adapterIface  = "org.bluez.Adapter1"
	deviceIface   = "org.bluez.Device1"
	batteryIface  = "org.bluez.Battery1"
	propsIface    = "org.freedesktop.DBus.Properties"
	objMgrMethod  = "org.freedesktop.DBus.ObjectManager.GetManagedObjects"
	discoveryTime = 60 * time.Second
	callTimeout   = 30 * time.Second

	// EventState is emitted when an adapter or device changes.
	EventState = "bluetooth:state"
	// EventPairing is emitted when pairing needs user interaction.
	EventPairing = "bluetooth:pairing"
)

// Adapter is a local Bluetooth controller.
type Adapter struct {
	Path         string `json:"path"`
	Address      string `json:"address"`
	Name         string `json:"name"`
	Powered      bool   `json:"powered"`
	Discovering  bool   `json:"discovering"`
	Discoverable bool   `json:"discoverable"`
}

// Device is a remote Bluetooth device, either paired or discovered.
type Device struct {
	Path      string `json:"path"`
	Adapter   string `json:"adapter"`
	Address   string `json:"address"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	Paired    bool   `json:"paired"`
	Trusted   bool   `json:"trusted"`
	Connected bool   `json:"connected"`
	Blocked   bool   `json:"blocked"`
	// RSSI is only set while the device is seen by an active scan.
	RSSI *int `json:"rssi"`
	// Battery is a percentage, or nil if the device does not report it to BlueZ.
	Battery *int    `json:"battery"`
	Details Details `json:"details"`
}

// Details holds the additional information shown on the device detail page.
type Details struct {
	// Name is the device's own name, whereas Device.Name is its editable alias.
	Name string `json:"name"`
	// AddressType is "public" or "random" (common for BLE devices).
	AddressType   string `json:"addressType"`
	Bonded        bool   `json:"bonded"`
	LegacyPairing bool   `json:"legacyPairing"`
	// WakeAllowed is nil if the device cannot wake the laptop.
	WakeAllowed      *bool `json:"wakeAllowed"`
	ServicesResolved bool  `json:"servicesResolved"`
	TxPower          *int  `json:"txPower"`

	Class          uint32   `json:"class"`
	MajorClass     string   `json:"majorClass"`
	MinorClass     string   `json:"minorClass"`
	ServiceClasses []string `json:"serviceClasses"`
	// Appearance is the BLE GAP appearance value, or 0 if unknown.
	Appearance uint16 `json:"appearance"`

	Modalias string    `json:"modalias"`
	DeviceID *DeviceID `json:"deviceId"`
	Profiles []Profile `json:"profiles"`
	// Interfaces lists the device's other BlueZ interfaces, e.g. Input1.
	Interfaces []string `json:"interfaces"`
	// ReconnectMode comes from org.bluez.Input1 and is only set for HID devices.
	ReconnectMode string `json:"reconnectMode"`
}

// State is a snapshot of all adapters and devices.
type State struct {
	Available bool      `json:"available"`
	Error     string    `json:"error"`
	Adapters  []Adapter `json:"adapters"`
	Devices   []Device  `json:"devices"`
}

// Service exposes Bluetooth adapters and devices to the frontend.
type Service struct {
	emit func(name string, data any)

	conn      *dbus.Conn
	refresh   *debounce.Debouncer
	agent     *agent
	connErr   error
	stopTimer *time.Timer
	mu        sync.Mutex
}

// New returns a Service that publishes events through emit.
func New(emit func(name string, data any)) *Service {
	s := &Service{emit: emit}
	s.refresh = debounce.New(150*time.Millisecond, func() { s.emit(EventState, s.GetState()) })
	s.agent = newAgent(s)
	return s
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		// Keep the app running; the Bluetooth tab shows the error.
		s.connErr = err
		log.Printf("bluetooth: cannot connect to the system bus: %v", err)
		return nil
	}
	s.conn = conn

	signals := make(chan *dbus.Signal, 128)
	conn.Signal(signals)
	if err := conn.AddMatchSignal(dbus.WithMatchSender(busName)); err != nil {
		log.Printf("bluetooth: failed to subscribe to BlueZ signals: %v", err)
	}
	// The agent must be registered again whenever bluetoothd restarts.
	_ = conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, busName),
	)

	if err := s.agent.export(conn); err != nil {
		log.Printf("bluetooth: failed to export agent: %v", err)
	}
	s.agent.register()

	go func() {
		for sig := range signals {
			if sig.Name == "org.freedesktop.DBus.NameOwnerChanged" && len(sig.Body) == 3 {
				if newOwner, _ := sig.Body[2].(string); newOwner != "" {
					s.agent.register()
				}
			}
			s.refresh.Trigger()
		}
	}()
	return nil
}

func (s *Service) ServiceShutdown() error {
	s.refresh.Stop()
	if s.conn != nil {
		s.agent.unregister()
		return s.conn.Close()
	}
	return nil
}

// GetState returns the current adapters and devices.
func (s *Service) GetState() State {
	st := State{Adapters: []Adapter{}, Devices: []Device{}}
	if s.conn == nil {
		st.Error = fmt.Sprintf("Cannot connect to D-Bus: %v", s.connErr)
		return st
	}

	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	err := s.conn.Object(busName, "/").Call(objMgrMethod, 0).Store(&objs)
	if err != nil {
		st.Error = "The Bluetooth service (bluetoothd) is not running or cannot be accessed."
		return st
	}
	st.Available = true

	for path, ifaces := range objs {
		if p, ok := ifaces[adapterIface]; ok {
			st.Adapters = append(st.Adapters, Adapter{
				Path:         string(path),
				Address:      str(p, "Address"),
				Name:         firstNonEmpty(str(p, "Alias"), str(p, "Name")),
				Powered:      boolean(p, "Powered"),
				Discovering:  boolean(p, "Discovering"),
				Discoverable: boolean(p, "Discoverable"),
			})
		}
		if p, ok := ifaces[deviceIface]; ok {
			d := Device{
				Path:      string(path),
				Adapter:   string(objPath(p, "Adapter")),
				Address:   str(p, "Address"),
				Name:      firstNonEmpty(str(p, "Alias"), str(p, "Name"), str(p, "Address")),
				Icon:      str(p, "Icon"),
				Paired:    boolean(p, "Paired"),
				Trusted:   boolean(p, "Trusted"),
				Connected: boolean(p, "Connected"),
				Blocked:   boolean(p, "Blocked"),
			}
			if v, ok := p["RSSI"]; ok {
				if r, ok := v.Value().(int16); ok {
					rssi := int(r)
					d.RSSI = &rssi
				}
			}
			d.Details = details(p, ifaces)
			if b, ok := ifaces[batteryIface]; ok {
				if v, ok := b["Percentage"]; ok {
					if pct, ok := v.Value().(byte); ok {
						n := int(pct)
						d.Battery = &n
					}
				}
			}
			st.Devices = append(st.Devices, d)
		}
	}

	sort.Slice(st.Adapters, func(i, j int) bool { return st.Adapters[i].Path < st.Adapters[j].Path })
	sort.Slice(st.Devices, func(i, j int) bool {
		a, b := st.Devices[i], st.Devices[j]
		if a.Connected != b.Connected {
			return a.Connected
		}
		if a.Paired != b.Paired {
			return a.Paired
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return st
}

func (s *Service) Connect(devicePath string) error {
	return s.call(devicePath, deviceIface+".Connect")
}

func (s *Service) Disconnect(devicePath string) error {
	return s.call(devicePath, deviceIface+".Disconnect")
}

// Pair pairs with the device, marks it as trusted, and connects to it.
func (s *Service) Pair(devicePath string) error {
	defer s.agent.closePrompt()
	if err := s.callTimeout(devicePath, deviceIface+".Pair", 90*time.Second); err != nil {
		return err
	}
	if err := s.SetTrusted(devicePath, true); err != nil {
		return err
	}
	return s.Connect(devicePath)
}

func (s *Service) CancelPairing(devicePath string) error {
	s.agent.cancelAll()
	return s.call(devicePath, deviceIface+".CancelPairing")
}

func (s *Service) SetTrusted(devicePath string, trusted bool) error {
	return s.setProp(devicePath, deviceIface, "Trusted", trusted)
}

// Remove deletes the device and its pairing from the adapter.
func (s *Service) Remove(devicePath string) error {
	if err := s.ready(); err != nil {
		return err
	}
	var adapter dbus.Variant
	err := s.conn.Object(busName, dbus.ObjectPath(devicePath)).
		Call(propsIface+".Get", 0, deviceIface, "Adapter").Store(&adapter)
	if err != nil {
		return friendly(err)
	}
	adapterPath, _ := adapter.Value().(dbus.ObjectPath)
	return s.call(string(adapterPath), adapterIface+".RemoveDevice", dbus.ObjectPath(devicePath))
}

// SetAlias renames the device. An empty alias restores the device's own name.
func (s *Service) SetAlias(devicePath, alias string) error {
	return s.setProp(devicePath, deviceIface, "Alias", strings.TrimSpace(alias))
}

// SetBlocked blocks or unblocks the device. Blocking also disconnects it.
func (s *Service) SetBlocked(devicePath string, blocked bool) error {
	return s.setProp(devicePath, deviceIface, "Blocked", blocked)
}

// SetWakeAllowed sets whether the device may wake the laptop from suspend.
func (s *Service) SetWakeAllowed(devicePath string, allowed bool) error {
	return s.setProp(devicePath, deviceIface, "WakeAllowed", allowed)
}

func (s *Service) SetPowered(adapterPath string, powered bool) error {
	return s.setProp(adapterPath, adapterIface, "Powered", powered)
}

// StartDiscovery starts scanning for devices. The scan stops by itself after
// discoveryTime to save power.
func (s *Service) StartDiscovery(adapterPath string) error {
	if err := s.call(adapterPath, adapterIface+".StartDiscovery"); err != nil {
		return err
	}
	s.mu.Lock()
	if s.stopTimer != nil {
		s.stopTimer.Stop()
	}
	s.stopTimer = time.AfterFunc(discoveryTime, func() { _ = s.StopDiscovery(adapterPath) })
	s.mu.Unlock()
	return nil
}

// StopDiscovery stops scanning. It is not an error if no scan is running.
func (s *Service) StopDiscovery(adapterPath string) error {
	s.mu.Lock()
	if s.stopTimer != nil {
		s.stopTimer.Stop()
		s.stopTimer = nil
	}
	s.mu.Unlock()
	err := s.call(adapterPath, adapterIface+".StopDiscovery")
	if dErr, ok := asDBusError(err); ok && dErr.Name == "org.bluez.Error.Failed" {
		return nil // No scan was running.
	}
	return err
}

// RespondPairing answers the pending pairing prompt with the given ID. The value
// is the PIN or passkey, and is ignored for other prompts.
func (s *Service) RespondPairing(id string, accept bool, value string) {
	s.agent.respond(id, accept, value)
}

func (s *Service) ready() error {
	if s.conn == nil {
		return fmt.Errorf("not connected to D-Bus: %v", s.connErr)
	}
	return nil
}

func (s *Service) call(path, method string, args ...any) error {
	return s.callTimeout(path, method, callTimeout, args...)
}

func (s *Service) callTimeout(path, method string, timeout time.Duration, args ...any) error {
	if err := s.ready(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err := s.conn.Object(busName, dbus.ObjectPath(path)).CallWithContext(ctx, method, 0, args...).Err
	return friendly(err)
}

func (s *Service) setProp(path, iface, name string, value any) error {
	return s.call(path, propsIface+".Set", iface, name, dbus.MakeVariant(value))
}

// friendly turns common BlueZ errors into messages suitable for users.
func friendly(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("Timed out waiting for the device to respond.")
	}
	dErr, ok := asDBusError(err)
	if !ok {
		return err
	}
	msg := ""
	if len(dErr.Body) > 0 {
		msg, _ = dErr.Body[0].(string)
	}
	switch dErr.Name {
	case "org.bluez.Error.NotReady":
		return errors.New("The Bluetooth adapter is not ready. Make sure Bluetooth is turned on.")
	case "org.bluez.Error.AuthenticationFailed", "org.bluez.Error.AuthenticationRejected":
		return errors.New("Authentication failed. Try pairing again and make sure the codes match.")
	case "org.bluez.Error.AuthenticationCanceled":
		return errors.New("Pairing canceled.")
	case "org.bluez.Error.AuthenticationTimeout":
		return errors.New("Pairing timed out.")
	case "org.bluez.Error.AlreadyExists":
		return errors.New("The device is already paired.")
	case "org.bluez.Error.InProgress":
		return errors.New("Another operation is in progress for this device.")
	case "org.bluez.Error.DoesNotExist":
		return errors.New("Device not found.")
	case "org.bluez.Error.Failed", "org.bluez.Error.ConnectionAttemptFailed":
		if strings.Contains(msg, "page-timeout") || strings.Contains(msg, "Host is down") {
			return errors.New("The device is not responding. Make sure it is turned on and in range.")
		}
	case "org.freedesktop.DBus.Error.NoReply":
		return errors.New("Timed out waiting for the device to respond.")
	case "org.freedesktop.DBus.Error.ServiceUnknown":
		return errors.New("The Bluetooth service (bluetoothd) is not running.")
	}
	if msg != "" {
		return fmt.Errorf("%s (%s)", msg, strings.TrimPrefix(dErr.Name, "org.bluez.Error."))
	}
	return errors.New(dErr.Name)
}

func details(p map[string]dbus.Variant, ifaces map[string]map[string]dbus.Variant) Details {
	d := Details{
		Name:             str(p, "Name"),
		AddressType:      str(p, "AddressType"),
		Bonded:           boolean(p, "Bonded"),
		LegacyPairing:    boolean(p, "LegacyPairing"),
		ServicesResolved: boolean(p, "ServicesResolved"),
		Modalias:         str(p, "Modalias"),
		Interfaces:       []string{},
	}
	if v, ok := p["WakeAllowed"]; ok {
		if b, ok := v.Value().(bool); ok {
			d.WakeAllowed = &b
		}
	}
	if v, ok := p["TxPower"]; ok {
		if n, ok := v.Value().(int16); ok {
			tx := int(n)
			d.TxPower = &tx
		}
	}
	if v, ok := p["Class"]; ok {
		d.Class, _ = v.Value().(uint32)
	}
	if v, ok := p["Appearance"]; ok {
		d.Appearance, _ = v.Value().(uint16)
	}
	d.MajorClass, d.MinorClass, d.ServiceClasses = decodeClass(d.Class)
	d.DeviceID = decodeModalias(d.Modalias)

	var uuids []string
	if v, ok := p["UUIDs"]; ok {
		uuids, _ = v.Value().([]string)
	}
	d.Profiles = decodeUUIDs(uuids)

	for name := range ifaces {
		if strings.HasPrefix(name, "org.bluez.") && name != deviceIface {
			d.Interfaces = append(d.Interfaces, strings.TrimPrefix(name, "org.bluez."))
		}
	}
	sort.Strings(d.Interfaces)
	if in, ok := ifaces["org.bluez.Input1"]; ok {
		d.ReconnectMode = str(in, "ReconnectMode")
	}
	return d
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
	if v, ok := p[key]; ok {
		if s, ok := v.Value().(string); ok {
			return s
		}
	}
	return ""
}

func boolean(p map[string]dbus.Variant, key string) bool {
	if v, ok := p[key]; ok {
		if b, ok := v.Value().(bool); ok {
			return b
		}
	}
	return false
}

func objPath(p map[string]dbus.Variant, key string) dbus.ObjectPath {
	if v, ok := p[key]; ok {
		if o, ok := v.Value().(dbus.ObjectPath); ok {
			return o
		}
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
