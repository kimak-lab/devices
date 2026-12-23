package bluetooth

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestDecodeClass(t *testing.T) {
	for _, c := range []struct {
		class        uint32
		major, minor string
		services     []string
	}{
		{0, "", "", []string{}},
		{0x240404, "Audio/Video", "Headset", []string{"Rendering", "Audio"}},
		{0x002580, "Peripheral", "Pointing device", []string{"Limited discoverable"}},
		{0x000508, "Peripheral", "Gamepad", []string{}},
		{0x5a020c, "Phone", "Smartphone", []string{"Networking", "Capturing", "Object transfer", "Telephony"}},
		{0x000680, "Imaging", "Printer", []string{}},
		{0x001e00, "Class 30", "", []string{}},
	} {
		major, minor, services := decodeClass(c.class)
		if major != c.major || minor != c.minor || !reflect.DeepEqual(services, c.services) {
			t.Errorf("%#06x = %q, %q, %q, want %q, %q, %q", c.class, major, minor, services, c.major, c.minor, c.services)
		}
	}
}

func TestDecodeUUIDs(t *testing.T) {
	got := decodeUUIDs([]string{
		"0000110B-0000-1000-8000-00805F9B34FB",
		"0000abcd-0000-1000-8000-00805f9b34fb",
		"12345678-0000-1000-8000-00805f9b34fb",
	})
	want := []Profile{
		{"0000110b-0000-1000-8000-00805f9b34fb", "110b", "Audio Sink (A2DP)"},
		{"0000abcd-0000-1000-8000-00805f9b34fb", "abcd", "Service 0xABCD"},
		{"12345678-0000-1000-8000-00805f9b34fb", "", "Vendor-specific service"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("profiles = %+v\nwant %+v", got, want)
	}
	if got := decodeUUIDs(nil); got == nil || len(got) != 0 {
		t.Errorf("profiles of nil = %#v, want an empty list", got)
	}
}

func TestDecodeModalias(t *testing.T) {
	got := decodeModalias("bluetooth:v004Cp200Ed0A1B")
	want := &DeviceID{Source: "bluetooth", VendorID: "004c", ProductID: "200e", Version: "0a1b"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("device ID = %+v, want %+v", got, want)
	}
	for _, m := range []string{"", "usb:v046D", "pci:v046DpB023d0001"} {
		if got := decodeModalias(m); got != nil {
			t.Errorf("%q = %+v, want nil", m, got)
		}
	}
}

func TestFriendly(t *testing.T) {
	dbusErr := func(name, msg string) error { return dbus.Error{Name: name, Body: []any{msg}} }
	for _, c := range []struct {
		err  error
		want string
	}{
		{context.DeadlineExceeded, "Timed out waiting for the device to respond."},
		{errors.New("other"), "other"},
		{dbusErr("org.bluez.Error.AuthenticationCanceled", "x"), "Pairing canceled."},
		{&dbus.Error{Name: "org.bluez.Error.DoesNotExist"}, "Device not found."},
		{dbusErr("org.bluez.Error.Failed", "br-connection-page-timeout"), "The device is not responding. Make sure it is turned on and in range."},
		{dbusErr("org.bluez.Error.Failed", "br-connection-unknown"), "br-connection-unknown (Failed)"},
		{dbus.Error{Name: "org.bluez.Error.Odd"}, "org.bluez.Error.Odd"},
	} {
		if got := friendly(c.err); got == nil || got.Error() != c.want {
			t.Errorf("friendly(%v) = %v, want %q", c.err, got, c.want)
		}
	}
	if err := friendly(nil); err != nil {
		t.Errorf("friendly(nil) = %v", err)
	}
}
