// Package bluetooth membaca dan mengendalikan perangkat Bluetooth lewat BlueZ
// (D-Bus system bus, layanan org.bluez).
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

	// EventState dikirim setiap kali daftar adapter/perangkat berubah.
	EventState = "bluetooth:state"
	// EventPairing dikirim saat BlueZ butuh interaksi pengguna untuk pairing.
	EventPairing = "bluetooth:pairing"
)

type Adapter struct {
	Path         string `json:"path"`
	Address      string `json:"address"`
	Name         string `json:"name"`
	Powered      bool   `json:"powered"`
	Discovering  bool   `json:"discovering"`
	Discoverable bool   `json:"discoverable"`
}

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
	// RSSI hanya ada saat perangkat terlihat dalam pemindaian yang sedang berjalan.
	RSSI *int `json:"rssi"`
	// Battery berasal dari org.bluez.Battery1; nil jika perangkat tidak melaporkannya.
	Battery *int    `json:"battery"`
	Details Details `json:"details"`
}

// Details berisi informasi lengkap untuk halaman detail perangkat.
type Details struct {
	// Name adalah nama asli dari perangkat; Device.Name adalah alias (bisa diganti).
	Name string `json:"name"`
	// AddressType: "public" atau "random" (umum pada perangkat BLE).
	AddressType   string `json:"addressType"`
	Bonded        bool   `json:"bonded"`
	LegacyPairing bool   `json:"legacyPairing"`
	// WakeAllowed nil jika perangkat tidak mendukung membangunkan laptop.
	WakeAllowed      *bool `json:"wakeAllowed"`
	ServicesResolved bool  `json:"servicesResolved"`
	TxPower          *int  `json:"txPower"`

	Class          uint32   `json:"class"`
	MajorClass     string   `json:"majorClass"`
	MinorClass     string   `json:"minorClass"`
	ServiceClasses []string `json:"serviceClasses"`
	// Appearance (BLE GAP), 0 jika tidak ada.
	Appearance uint16 `json:"appearance"`

	Modalias string    `json:"modalias"`
	DeviceID *DeviceID `json:"deviceId"`
	Profiles []Profile `json:"profiles"`
	// Interfaces BlueZ tambahan, mis. Input1, MediaControl1, Battery1.
	Interfaces []string `json:"interfaces"`
	// ReconnectMode dari org.bluez.Input1 (khusus perangkat HID).
	ReconnectMode string `json:"reconnectMode"`
}

type State struct {
	Available bool      `json:"available"`
	Error     string    `json:"error"`
	Adapters  []Adapter `json:"adapters"`
	Devices   []Device  `json:"devices"`
}

type Service struct {
	emit func(name string, data any)

	conn      *dbus.Conn
	refresh   *debounce.Debouncer
	agent     *agent
	connErr   error
	stopTimer *time.Timer
	mu        sync.Mutex
}

func New(emit func(name string, data any)) *Service {
	s := &Service{emit: emit}
	s.refresh = debounce.New(150*time.Millisecond, func() { s.emit(EventState, s.GetState()) })
	s.agent = newAgent(s)
	return s
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		// Jangan gagalkan aplikasi; tab Bluetooth akan menampilkan pesan error.
		s.connErr = err
		log.Printf("bluetooth: tidak bisa terhubung ke system bus: %v", err)
		return nil
	}
	s.conn = conn

	signals := make(chan *dbus.Signal, 128)
	conn.Signal(signals)
	if err := conn.AddMatchSignal(dbus.WithMatchSender(busName)); err != nil {
		log.Printf("bluetooth: gagal subscribe sinyal BlueZ: %v", err)
	}
	// Pantau restart bluetoothd agar agent didaftarkan ulang.
	_ = conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, busName),
	)

	if err := s.agent.export(conn); err != nil {
		log.Printf("bluetooth: gagal export agent: %v", err)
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

// GetState mengembalikan snapshot adapter dan perangkat saat ini.
func (s *Service) GetState() State {
	st := State{Adapters: []Adapter{}, Devices: []Device{}}
	if s.conn == nil {
		st.Error = fmt.Sprintf("Tidak bisa terhubung ke D-Bus: %v", s.connErr)
		return st
	}

	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	err := s.conn.Object(busName, "/").Call(objMgrMethod, 0).Store(&objs)
	if err != nil {
		st.Error = "Layanan Bluetooth (bluetoothd) tidak berjalan atau tidak bisa diakses."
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

// Pair melakukan pairing, menandai perangkat sebagai trusted, lalu menghubungkannya.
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

// Remove menghapus pairing perangkat dari adapter-nya.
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

// SetAlias mengganti nama tampilan perangkat. String kosong mengembalikan ke nama asli.
func (s *Service) SetAlias(devicePath, alias string) error {
	return s.setProp(devicePath, deviceIface, "Alias", strings.TrimSpace(alias))
}

// SetBlocked memblokir perangkat: koneksi diputus dan koneksi baru ditolak.
func (s *Service) SetBlocked(devicePath string, blocked bool) error {
	return s.setProp(devicePath, deviceIface, "Blocked", blocked)
}

// SetWakeAllowed mengatur apakah perangkat boleh membangunkan laptop dari suspend.
func (s *Service) SetWakeAllowed(devicePath string, allowed bool) error {
	return s.setProp(devicePath, deviceIface, "WakeAllowed", allowed)
}

func (s *Service) SetPowered(adapterPath string, powered bool) error {
	return s.setProp(adapterPath, adapterIface, "Powered", powered)
}

// StartDiscovery memulai pemindaian perangkat baru. Pemindaian otomatis
// berhenti setelah 60 detik agar tidak menguras baterai.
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

func (s *Service) StopDiscovery(adapterPath string) error {
	s.mu.Lock()
	if s.stopTimer != nil {
		s.stopTimer.Stop()
		s.stopTimer = nil
	}
	s.mu.Unlock()
	err := s.call(adapterPath, adapterIface+".StopDiscovery")
	if dErr, ok := asDBusError(err); ok && dErr.Name == "org.bluez.Error.Failed" {
		return nil // tidak sedang memindai
	}
	return err
}

// RespondPairing menjawab permintaan pairing yang sedang menunggu.
// value dipakai untuk permintaan PIN/passkey; abaikan untuk konfirmasi.
func (s *Service) RespondPairing(id string, accept bool, value string) {
	s.agent.respond(id, accept, value)
}

func (s *Service) ready() error {
	if s.conn == nil {
		return fmt.Errorf("tidak terhubung ke D-Bus: %v", s.connErr)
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

// friendly menerjemahkan error BlueZ yang umum ke pesan yang bisa dipahami.
func friendly(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("Waktu habis menunggu respons perangkat.")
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
		return errors.New("Adapter Bluetooth belum siap. Pastikan Bluetooth dalam keadaan menyala.")
	case "org.bluez.Error.AuthenticationFailed", "org.bluez.Error.AuthenticationRejected":
		return errors.New("Autentikasi gagal. Coba ulangi pairing dan pastikan kode cocok.")
	case "org.bluez.Error.AuthenticationCanceled":
		return errors.New("Pairing dibatalkan.")
	case "org.bluez.Error.AuthenticationTimeout":
		return errors.New("Waktu pairing habis.")
	case "org.bluez.Error.AlreadyExists":
		return errors.New("Perangkat sudah di-pair.")
	case "org.bluez.Error.InProgress":
		return errors.New("Operasi lain sedang berjalan untuk perangkat ini.")
	case "org.bluez.Error.DoesNotExist":
		return errors.New("Perangkat tidak ditemukan.")
	case "org.bluez.Error.Failed", "org.bluez.Error.ConnectionAttemptFailed":
		if strings.Contains(msg, "page-timeout") || strings.Contains(msg, "Host is down") {
			return errors.New("Perangkat tidak merespons. Pastikan perangkat menyala dan dalam jangkauan.")
		}
	case "org.freedesktop.DBus.Error.NoReply":
		return errors.New("Waktu habis menunggu respons perangkat.")
	case "org.freedesktop.DBus.Error.ServiceUnknown":
		return errors.New("Layanan Bluetooth (bluetoothd) tidak berjalan.")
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

// asDBusError mengekstrak dbus.Error (godbus memakai bentuk nilai maupun pointer).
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
