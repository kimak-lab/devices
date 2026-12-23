package network

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// The methods in this file change the network state.

var errOutOfRange = errors.New("The network is no longer in range.")

// attempt is a connection being set up on a device.
type attempt struct{ cancel context.CancelFunc }

// Scan asks a Wi-Fi adapter to look for networks. The results arrive later, in
// state events.
func (s *Service) Scan(devicePath string) error {
	if err := s.ready(); err != nil {
		return err
	}
	err := s.call(dbus.ObjectPath(devicePath), wirelessIface+".RequestScan", map[string]dbus.Variant{}).Err
	// NetworkManager refuses a scan that follows another one too closely.
	if dErr, ok := asDBusError(err); ok && strings.HasSuffix(dErr.Name, ".NotAllowed") {
		return nil
	}
	return friendly(err)
}

// Connect joins the network of an access point and waits until it is up. The
// password is only used for a network that is not saved yet.
//
// Wails logs the arguments of this method, password included, if its LogLevel is
// ever set to debug.
func (s *Service) Connect(devicePath, apPath, password string) error {
	if err := s.ready(); err != nil {
		return err
	}
	device, point := dbus.ObjectPath(devicePath), dbus.ObjectPath(apPath)
	ap, err := s.accessPoint(point)
	if err != nil {
		return errOutOfRange
	}

	if saved := s.profiles()[string(ap.ssid)]; len(saved) > 0 {
		return s.activate(devicePath, func() (active, created dbus.ObjectPath, err error) {
			err = s.call(rootPath, nmIface+".ActivateConnection", saved[0], device, point).Store(&active)
			return active, "", err
		})
	}

	settings, err := wifiSettings(security(ap.flags, ap.wpa, ap.rsn), password)
	if err != nil {
		return err
	}
	return s.activate(devicePath, func() (active, created dbus.ObjectPath, err error) {
		err = s.call(rootPath, nmIface+".AddAndActivateConnection", settings, device, point).Store(&created, &active)
		return active, created, err
	})
}

// ActivateDevice connects an adapter with the best profile saved for it.
func (s *Service) ActivateDevice(devicePath string) error {
	if err := s.ready(); err != nil {
		return err
	}
	return s.activate(devicePath, func() (active, created dbus.ObjectPath, err error) {
		none := dbus.ObjectPath("/")
		err = s.call(rootPath, nmIface+".ActivateConnection", none, dbus.ObjectPath(devicePath), none).Store(&active)
		return active, "", err
	})
}

// CancelConnect stops a connection that this app is setting up on a device.
func (s *Service) CancelConnect(devicePath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a := s.attempts[devicePath]; a != nil {
		a.cancel()
	}
}

// Disconnect disconnects an adapter. It stays disconnected until the user
// connects it again.
func (s *Service) Disconnect(devicePath string) error {
	if err := s.ready(); err != nil {
		return err
	}
	return friendly(s.call(dbus.ObjectPath(devicePath), deviceIface+".Disconnect").Err)
}

// Forget deletes every saved profile for the network of an access point.
func (s *Service) Forget(apPath string) error {
	if err := s.ready(); err != nil {
		return err
	}
	ap, err := s.accessPoint(dbus.ObjectPath(apPath))
	if err != nil {
		return errOutOfRange
	}
	for _, profile := range s.profiles()[string(ap.ssid)] {
		if err := s.deleteProfile(profile); err != nil {
			return friendly(err)
		}
	}
	return nil
}

func (s *Service) SetWifiEnabled(enabled bool) error {
	if err := s.ready(); err != nil {
		return err
	}
	return friendly(s.call(rootPath, propsIface+".Set", nmIface, "WirelessEnabled", dbus.MakeVariant(enabled)).Err)
}

func (s *Service) accessPoint(path dbus.ObjectPath) (accessPoint, error) {
	var p map[string]dbus.Variant
	err := s.call(path, propsIface+".GetAll", apIface).Store(&p)
	return readAP(path, p), err
}

func (s *Service) deleteProfile(profile dbus.ObjectPath) error {
	return s.call(profile, profileIface+".Delete").Err
}

// activate starts a connection and waits until it is up. start returns the
// active connection, and the profile if it created one. A new profile that does
// not work is deleted again.
func (s *Service) activate(devicePath string, start func() (active, created dbus.ObjectPath, err error)) error {
	ctx, a := s.beginAttempt(devicePath)
	defer s.endAttempt(devicePath, a)

	// Listen before starting, so that no state change is missed.
	signals := make(chan *dbus.Signal, 256)
	s.conn.Signal(signals)
	defer s.conn.RemoveSignal(signals)

	active, created, err := start()
	if err != nil {
		return friendly(err)
	}
	err = await(ctx, signals, dbus.ObjectPath(devicePath), active)
	if err == nil {
		return nil
	}
	// Stop NetworkManager from trying on after a cancel or a timeout.
	if ctx.Err() != nil {
		_ = s.call(rootPath, nmIface+".DeactivateConnection", active).Err
	}
	if created != "" {
		if delErr := s.deleteProfile(created); delErr != nil {
			log.Printf("network: failed to delete the unused profile: %v", delErr)
		}
	}
	return err
}

// await blocks until the active connection is up or has failed.
func await(ctx context.Context, signals <-chan *dbus.Signal, device, active dbus.ObjectPath) error {
	var activeReason, deviceReason uint32
	// Set once the connection has failed, while the device's reason may still
	// be on its way.
	var failed <-chan time.Time
	for {
		if failed != nil && deviceReason != 0 {
			return failure(activeReason, deviceReason)
		}
		select {
		case <-failed:
			return failure(activeReason, deviceReason)
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.Canceled) {
				return errCanceled
			}
			return errors.New("Timed out while connecting.")
		case sig, ok := <-signals:
			if !ok {
				return errors.New("Lost the connection to D-Bus.")
			}
			switch {
			// Body: new state, old state, reason.
			case sig.Path == device && sig.Name == deviceIface+".StateChanged" && len(sig.Body) == 3:
				if state, _ := sig.Body[0].(uint32); state == deviceFailed {
					deviceReason, _ = sig.Body[2].(uint32)
				}
			// Body: state, reason.
			case sig.Path == active && sig.Name == activeIface+".StateChanged" && len(sig.Body) == 2:
				switch state, _ := sig.Body[0].(uint32); state {
				case activeActivated:
					return nil
				case activeDeactivated:
					activeReason, _ = sig.Body[1].(uint32)
					failed = time.After(500 * time.Millisecond)
				}
			}
		}
	}
}

// beginAttempt registers a connection attempt on a device, canceling the one it
// replaces.
func (s *Service) beginAttempt(devicePath string) (context.Context, *attempt) {
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	a := &attempt{cancel}
	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.attempts[devicePath]; old != nil {
		old.cancel()
	}
	s.attempts[devicePath] = a
	return ctx, a
}

func (s *Service) endAttempt(devicePath string, a *attempt) {
	a.cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.attempts[devicePath] == a {
		delete(s.attempts, devicePath)
	}
}
