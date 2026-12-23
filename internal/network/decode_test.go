package network

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestSecurity(t *testing.T) {
	for _, c := range []struct {
		name            string
		flags, wpa, rsn uint32
		want            string
	}{
		{"open", 0, 0, 0, "open"},
		{"OWE transition", 0, 0, 0x1000, "open"},
		{"OWE", apPrivacy, 0, keyMgmtOWE, "owe"},
		{"WEP", apPrivacy, 0, 0, "wep"},
		{"WPA", apPrivacy, keyMgmtPSK, 0, "wpa-psk"},
		{"WPA2 and WPA3", apPrivacy, 0, keyMgmtPSK | keyMgmtSAE, "wpa-psk"},
		{"WPA3", apPrivacy, 0, keyMgmtSAE, "sae"},
		{"enterprise", apPrivacy, 0, keyMgmt8021X, "enterprise"},
		{"enterprise Suite B", apPrivacy, 0, keyMgmtSuiteB, "enterprise"},
	} {
		if got := security(c.flags, c.wpa, c.rsn); got != c.want {
			t.Errorf("%s: security = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestGroupNetworks(t *testing.T) {
	ap := func(path, ssid string, strength uint8, rsn uint32) accessPoint {
		return accessPoint{path: dbus.ObjectPath(path), ssid: []byte(ssid), strength: strength, rsn: rsn}
	}
	got := groupNetworks([]accessPoint{
		ap("/1", "Home", 40, keyMgmtPSK),
		ap("/2", "Home", 90, keyMgmtPSK),
		ap("/3", "Office", 30, keyMgmtPSK),
		ap("/4", "Office", 80, keyMgmtPSK),
		ap("/5", "Home", 50, 0), // same name, but open
		ap("/6", "", 99, 0),
		ap("/7", "\x00\x00", 99, 0),
	}, "/3", map[string][]dbus.ObjectPath{"Office": {"/s/1"}})

	var summary []string
	for _, n := range got {
		summary = append(summary, n.ApPath+" "+n.SSID+" "+n.Security)
	}
	// The access point in use wins over a stronger one, and sorts first.
	want := []string{"/3 Office wpa-psk", "/2 Home wpa-psk", "/5 Home open"}
	if !reflect.DeepEqual(summary, want) {
		t.Fatalf("networks = %q, want %q", summary, want)
	}
	if !got[0].Active || !got[0].Saved || got[1].Saved {
		t.Fatalf("flags = %+v", got)
	}
}

func TestDevices(t *testing.T) {
	v := dbus.MakeVariant
	type props = map[string]dbus.Variant
	device := func(iface string, kind uint32) props {
		return props{
			"Interface": v(iface), "DeviceType": v(kind), "State": v(uint32(100)),
			"Ip4Config": v(dbus.ObjectPath("/ip4")), "Ip6Config": v(dbus.ObjectPath("/")),
			"ActiveConnection": v(dbus.ObjectPath("/active")),
		}
	}
	got := devices(objects{
		"/dev/eth":  {deviceIface: device("eno1", typeEthernet), wiredIface: {"Speed": v(uint32(1000))}},
		"/dev/veth": {deviceIface: device("veth0", 20)},
		"/dev/wifi": {
			deviceIface: device("wlan0", typeWifi),
			wirelessIface: {
				"Bitrate": v(uint32(866700)), "LastScan": v(int64(42)),
				"AccessPoints":      v([]dbus.ObjectPath{"/ap", "/gone"}),
				"ActiveAccessPoint": v(dbus.ObjectPath("/ap")),
			},
		},
		"/ap":     {apIface: {"Ssid": v([]byte("Home")), "Strength": v(byte(70)), "Frequency": v(uint32(5180))}},
		"/active": {activeIface: {"Id": v("Home profile")}},
		"/ip4": {ip4Iface: {
			"Gateway":        v("192.168.1.1"),
			"AddressData":    v([]props{{"address": v("192.168.1.5"), "prefix": v(uint32(24))}}),
			"NameserverData": v([]props{{"address": v("192.168.1.1")}}),
		}},
	}, nil)

	if len(got) != 2 || got[0].Interface != "wlan0" || got[1].Interface != "eno1" {
		t.Fatalf("devices = %+v, want wlan0 then eno1", got)
	}
	wifi := got[0]
	if wifi.SpeedMbps != 866 || wifi.LastScan != 42 || wifi.State != "connected" || wifi.ConnectionName != "Home profile" {
		t.Errorf("wifi = %+v", wifi)
	}
	if !reflect.DeepEqual(wifi.IPv4, []string{"192.168.1.5/24"}) || wifi.Gateway != "192.168.1.1" || len(wifi.DNS) != 1 {
		t.Errorf("wifi addresses = %+v", wifi)
	}
	want := []Network{{ApPath: "/ap", SSID: "Home", Strength: 70, Frequency: 5180, Security: "open", Active: true}}
	if !reflect.DeepEqual(wifi.Networks, want) {
		t.Errorf("networks = %+v, want %+v", wifi.Networks, want)
	}
	if got[1].SpeedMbps != 1000 {
		t.Errorf("ethernet speed = %d, want 1000", got[1].SpeedMbps)
	}
}

func TestWifiProfile(t *testing.T) {
	profile := func(kind, mode string) map[string]map[string]dbus.Variant {
		return map[string]map[string]dbus.Variant{
			"connection":      {"type": dbus.MakeVariant(kind), "timestamp": dbus.MakeVariant(uint64(7))},
			"802-11-wireless": {"ssid": dbus.MakeVariant([]byte("Home")), "mode": dbus.MakeVariant(mode)},
		}
	}
	if ssid, used, ok := wifiProfile(profile("802-11-wireless", "infrastructure")); !ok || ssid != "Home" || used != 7 {
		t.Errorf("Wi-Fi profile = %q, %d, %t", ssid, used, ok)
	}
	if _, _, ok := wifiProfile(profile("802-11-wireless", "ap")); ok {
		t.Error("a hotspot profile counts as a saved network")
	}
	if _, _, ok := wifiProfile(profile("802-3-ethernet", "")); ok {
		t.Error("an Ethernet profile counts as a saved network")
	}
}

func TestWifiSettings(t *testing.T) {
	const section = "802-11-wireless-security"
	for _, kind := range []string{"wpa-psk", "sae"} {
		s, err := wifiSettings(kind, "correct horse")
		if err != nil {
			t.Fatal(err)
		}
		if got := str(s[section], "key-mgmt"); got != kind {
			t.Errorf("key-mgmt = %q, want %q", got, kind)
		}
		if got := str(s[section], "psk"); got != "correct horse" {
			t.Errorf("psk = %q", got)
		}
	}
	if s, err := wifiSettings("open", ""); err != nil || len(s) != 0 {
		t.Errorf("open = %v, %v; want empty settings", s, err)
	}
	if s, err := wifiSettings("owe", ""); err != nil || str(s[section], "key-mgmt") != "owe" {
		t.Errorf("owe = %v, %v", s, err)
	}
	if _, err := wifiSettings("wpa-psk", strings.Repeat("a", 64)); err != nil {
		t.Errorf("64 hex digits rejected: %v", err)
	}
	for _, c := range [][2]string{
		{"wpa-psk", "short"}, {"wpa-psk", strings.Repeat("z", 64)}, {"wpa-psk", strings.Repeat("a", 65)},
		{"sae", ""}, {"wep", "password1"}, {"enterprise", "password1"},
	} {
		if _, err := wifiSettings(c[0], c[1]); err == nil {
			t.Errorf("wifiSettings(%q, %d characters) succeeded", c[0], len(c[1]))
		}
	}
}

func TestAwait(t *testing.T) {
	const device, active = dbus.ObjectPath("/dev"), dbus.ObjectPath("/active")
	activeState := func(path dbus.ObjectPath, state, reason uint32) *dbus.Signal {
		return &dbus.Signal{Path: path, Name: activeIface + ".StateChanged", Body: []any{state, reason}}
	}
	deviceState := func(state, reason uint32) *dbus.Signal {
		return &dbus.Signal{Path: device, Name: deviceIface + ".StateChanged", Body: []any{state, uint32(50), reason}}
	}
	for _, c := range []struct {
		name    string
		signals []*dbus.Signal
		want    string
	}{
		{"success", []*dbus.Signal{
			activeState("/other", activeDeactivated, 9),
			activeState(active, 1, 0),
			activeState(active, activeActivated, 0),
		}, ""},
		{"wrong password", []*dbus.Signal{
			deviceState(deviceFailed, 7),
			activeState(active, activeDeactivated, 3),
		}, "Wrong password, or no password was provided."},
		{"device reason arrives last", []*dbus.Signal{
			activeState(active, activeDeactivated, 3),
			deviceState(deviceFailed, 53),
		}, "The network is out of range."},
		{"no device reason", []*dbus.Signal{
			activeState(active, activeDeactivated, 9),
		}, "Wrong password, or no password was provided."},
		{"disconnected by the user", []*dbus.Signal{
			activeState(active, activeDeactivated, 2),
		}, "Connection canceled."},
	} {
		signals := make(chan *dbus.Signal, len(c.signals))
		for _, sig := range c.signals {
			signals <- sig
		}
		got := ""
		if err := await(context.Background(), signals, device, active); err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: error = %q, want %q", c.name, got, c.want)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := await(ctx, make(chan *dbus.Signal), device, active); err != errCanceled {
		t.Errorf("canceled: error = %v", err)
	}
}
