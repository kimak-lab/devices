package bluetooth

import (
	"fmt"
	"log"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

const (
	agentIface   = "org.bluez.Agent1"
	agentManager = "org.bluez.AgentManager1"
	agentPath    = dbus.ObjectPath("/com/tdf/devices/agent")
	// agentCapability tells BlueZ that we can both display and enter codes.
	agentCapability = "KeyboardDisplay"
	promptTimeout   = 60 * time.Second
)

// PairingPrompt asks the frontend to interact with the user during pairing.
//
// Kind is one of:
//   - "confirm": ask whether Code matches the one shown on the device
//   - "authorize": ask for permission to pair, without a code
//   - "display": show Code for the user to type on the device; needs no answer
//   - "enter-pin": ask for a PIN (text)
//   - "enter-passkey": ask for a passkey (0-999999)
//   - "close": close the pairing dialog
type PairingPrompt struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	DevicePath string `json:"devicePath"`
	DeviceName string `json:"deviceName"`
	Code       string `json:"code"`
}

type pairingAnswer struct {
	accept bool
	value  string
}

// agent implements org.bluez.Agent1. It is not registered as the default agent,
// so BlueZ only uses it for pairings started by this app.
type agent struct {
	s       *Service
	seq     atomic.Uint64
	mu      sync.Mutex
	pending map[string]chan pairingAnswer
}

func newAgent(s *Service) *agent {
	return &agent{s: s, pending: map[string]chan pairingAnswer{}}
}

var (
	errRejected = dbus.NewError("org.bluez.Error.Rejected", []any{"Rejected by user"})
	errCanceled = dbus.NewError("org.bluez.Error.Canceled", []any{"Canceled"})
)

func (a *agent) export(conn *dbus.Conn) error {
	if err := conn.Export(a, agentPath, agentIface); err != nil {
		return err
	}
	node := &introspect.Node{
		Name: string(agentPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			{Name: agentIface, Methods: introspect.Methods(a)},
		},
	}
	return conn.Export(introspect.NewIntrospectable(node), agentPath, "org.freedesktop.DBus.Introspectable")
}

func (a *agent) register() {
	if a.s.conn == nil {
		return
	}
	obj := a.s.conn.Object(busName, "/org/bluez")
	err := obj.Call(agentManager+".RegisterAgent", 0, agentPath, agentCapability).Err
	if err != nil {
		if dErr, ok := asDBusError(err); ok && dErr.Name == "org.bluez.Error.AlreadyExists" {
			return
		}
		log.Printf("bluetooth: failed to register pairing agent: %v", err)
	}
}

func (a *agent) unregister() {
	if a.s.conn == nil {
		return
	}
	_ = a.s.conn.Object(busName, "/org/bluez").Call(agentManager+".UnregisterAgent", 0, agentPath).Err
}

func (a *agent) deviceName(dev dbus.ObjectPath) string {
	var v dbus.Variant
	err := a.s.conn.Object(busName, dev).Call(propsIface+".Get", 0, deviceIface, "Alias").Store(&v)
	if err == nil {
		if n, ok := v.Value().(string); ok && n != "" {
			return n
		}
	}
	return string(dev)
}

func (a *agent) show(kind string, dev dbus.ObjectPath, code string) {
	a.s.emit(EventPairing, PairingPrompt{
		ID:         fmt.Sprintf("p%d", a.seq.Add(1)),
		Kind:       kind,
		DevicePath: string(dev),
		DeviceName: a.deviceName(dev),
		Code:       code,
	})
}

// ask prompts the user and waits for an answer, up to promptTimeout.
func (a *agent) ask(kind string, dev dbus.ObjectPath, code string) (pairingAnswer, *dbus.Error) {
	id := fmt.Sprintf("p%d", a.seq.Add(1))
	ch := make(chan pairingAnswer, 1)
	a.mu.Lock()
	a.pending[id] = ch
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.pending, id)
		a.mu.Unlock()
	}()

	a.s.emit(EventPairing, PairingPrompt{
		ID: id, Kind: kind, DevicePath: string(dev), DeviceName: a.deviceName(dev), Code: code,
	})

	select {
	case ans, ok := <-ch:
		if !ok {
			return ans, errCanceled
		}
		if !ans.accept {
			return ans, errRejected
		}
		return ans, nil
	case <-time.After(promptTimeout):
		a.closePrompt()
		return pairingAnswer{}, errCanceled
	}
}

func (a *agent) respond(id string, accept bool, value string) {
	// Hold the lock while sending, because cancelAll closes the channel.
	a.mu.Lock()
	defer a.mu.Unlock()
	if ch, ok := a.pending[id]; ok {
		select {
		case ch <- pairingAnswer{accept: accept, value: value}:
		default: // Already answered.
		}
	}
}

func (a *agent) cancelAll() {
	a.mu.Lock()
	for id, ch := range a.pending {
		close(ch)
		delete(a.pending, id)
	}
	a.mu.Unlock()
	a.closePrompt()
}

func (a *agent) closePrompt() {
	a.s.emit(EventPairing, PairingPrompt{Kind: "close"})
}

// The exported methods below are called by BlueZ over D-Bus.

func (a *agent) Release() *dbus.Error { return nil }

func (a *agent) RequestPinCode(dev dbus.ObjectPath) (string, *dbus.Error) {
	ans, err := a.ask("enter-pin", dev, "")
	if err != nil {
		return "", err
	}
	return ans.value, nil
}

func (a *agent) DisplayPinCode(dev dbus.ObjectPath, pin string) *dbus.Error {
	a.show("display", dev, pin)
	return nil
}

func (a *agent) RequestPasskey(dev dbus.ObjectPath) (uint32, *dbus.Error) {
	ans, err := a.ask("enter-passkey", dev, "")
	if err != nil {
		return 0, err
	}
	n, convErr := strconv.ParseUint(ans.value, 10, 32)
	if convErr != nil || n > 999999 {
		return 0, errRejected
	}
	return uint32(n), nil
}

func (a *agent) DisplayPasskey(dev dbus.ObjectPath, passkey uint32, entered uint16) *dbus.Error {
	a.show("display", dev, fmt.Sprintf("%06d", passkey))
	return nil
}

func (a *agent) RequestConfirmation(dev dbus.ObjectPath, passkey uint32) *dbus.Error {
	_, err := a.ask("confirm", dev, fmt.Sprintf("%06d", passkey))
	return err
}

func (a *agent) RequestAuthorization(dev dbus.ObjectPath) *dbus.Error {
	_, err := a.ask("authorize", dev, "")
	return err
}

func (a *agent) AuthorizeService(dev dbus.ObjectPath, uuid string) *dbus.Error {
	// Only paired devices may use services.
	var v dbus.Variant
	if err := a.s.conn.Object(busName, dev).Call(propsIface+".Get", 0, deviceIface, "Paired").Store(&v); err == nil {
		if paired, _ := v.Value().(bool); paired {
			return nil
		}
	}
	return errRejected
}

func (a *agent) Cancel() *dbus.Error {
	a.cancelAll()
	return nil
}
