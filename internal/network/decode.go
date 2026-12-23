package network

import (
	"context"
	"errors"
	"net/netip"
	"sort"
	"strings"

	"github.com/godbus/dbus/v5"
)

// Values of NetworkManager's enums and flags.
const (
	typeEthernet = 1
	typeWifi     = 2

	deviceFailed = 120

	activeActivated   = 2
	activeDeactivated = 4

	apPrivacy = 0x1 // NM80211ApFlags

	// NM80211ApSecurityFlags
	keyMgmtPSK    = 0x100
	keyMgmt8021X  = 0x200
	keyMgmtSAE    = 0x400
	keyMgmtOWE    = 0x800
	keyMgmtSuiteB = 0x2000
)

// accessPoint is one radio of a Wi-Fi network.
type accessPoint struct {
	path      dbus.ObjectPath
	ssid      []byte
	strength  uint8
	frequency uint32
	flags     uint32
	wpa       uint32
	rsn       uint32
}

func readAP(path dbus.ObjectPath, p map[string]dbus.Variant) accessPoint {
	ssid, _ := p["Ssid"].Value().([]byte)
	strength, _ := p["Strength"].Value().(byte)
	return accessPoint{
		path:      path,
		ssid:      ssid,
		strength:  strength,
		frequency: u32(p, "Frequency"),
		flags:     u32(p, "Flags"),
		wpa:       u32(p, "WpaFlags"),
		rsn:       u32(p, "RsnFlags"),
	}
}

// security returns how a network is protected: "open", "owe" (encrypted without
// a password), "wep", "wpa-psk", "sae" (WPA3 only) or "enterprise".
func security(flags, wpa, rsn uint32) string {
	keys := wpa | rsn
	switch {
	case keys&(keyMgmt8021X|keyMgmtSuiteB) != 0:
		return "enterprise"
	case keys&keyMgmtPSK != 0:
		return "wpa-psk"
	case keys&keyMgmtSAE != 0:
		return "sae"
	case keys&keyMgmtOWE != 0:
		return "owe"
	case flags&apPrivacy != 0:
		return "wep"
	}
	return "open"
}

// groupNetworks merges access points with the same name and security, keeping
// the one in use, or else the strongest. Hidden networks are left out.
func groupNetworks(aps []accessPoint, active dbus.ObjectPath, saved map[string][]dbus.ObjectPath) []Network {
	byKey := map[string]Network{}
	for _, ap := range aps {
		// Hidden networks send an empty name, or one made of zero bytes.
		if strings.Trim(string(ap.ssid), "\x00") == "" {
			continue
		}
		n := Network{
			ApPath:    string(ap.path),
			SSID:      strings.ToValidUTF8(string(ap.ssid), "\uFFFD"),
			Strength:  int(ap.strength),
			Frequency: int(ap.frequency),
			Security:  security(ap.flags, ap.wpa, ap.rsn),
			Saved:     len(saved[string(ap.ssid)]) > 0,
			Active:    ap.path == active,
		}
		key := string(ap.ssid) + "\x00" + n.Security
		old, ok := byKey[key]
		if !ok || n.Active || (!old.Active && n.Strength > old.Strength) {
			byKey[key] = n
		}
	}

	out := make([]Network, 0, len(byKey))
	for _, n := range byKey {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Active != b.Active {
			return a.Active
		}
		if a.Strength != b.Strength {
			return a.Strength > b.Strength
		}
		if a.SSID != b.SSID {
			return a.SSID < b.SSID
		}
		return a.Security < b.Security
	})
	return out
}

// devices returns the Ethernet and Wi-Fi adapters among NetworkManager's
// objects. Virtual interfaces (bridges, tunnels, veth) have other device types.
func devices(objs objects, saved map[string][]dbus.ObjectPath) []Device {
	out := []Device{}
	for path, ifaces := range objs {
		p, ok := ifaces[deviceIface]
		if !ok {
			continue
		}
		d := Device{
			Path:      string(path),
			Interface: str(p, "Interface"),
			State:     deviceState(u32(p, "State")),
			Driver:    str(p, "Driver"),
			HwAddress: str(p, "HwAddress"),
			Networks:  []Network{},
		}
		switch u32(p, "DeviceType") {
		case typeEthernet:
			d.Kind = "ethernet"
			d.SpeedMbps = int(u32(ifaces[wiredIface], "Speed"))
		case typeWifi:
			w := ifaces[wirelessIface]
			d.Kind = "wifi"
			d.SpeedMbps = int(u32(w, "Bitrate") / 1000) // Bitrate is in Kbit/s.
			d.LastScan, _ = w["LastScan"].Value().(int64)

			var aps []accessPoint
			paths, _ := w["AccessPoints"].Value().([]dbus.ObjectPath)
			for _, ap := range paths {
				if props, ok := objs[ap][apIface]; ok {
					aps = append(aps, readAP(ap, props))
				}
			}
			d.Networks = groupNetworks(aps, objPath(w, "ActiveAccessPoint"), saved)
		default:
			continue
		}

		d.ConnectionName = str(objs[objPath(p, "ActiveConnection")][activeIface], "Id")
		ip4 := objs[objPath(p, "Ip4Config")][ip4Iface]
		ip6 := objs[objPath(p, "Ip6Config")][ip6Iface]
		d.IPv4 = addresses(ip4)
		d.IPv6 = addresses(ip6)
		d.Gateway = firstNonEmpty(str(ip4, "Gateway"), str(ip6, "Gateway"))
		d.DNS = nameservers(ip4)
		out = append(out, d)
	}

	// Wi-Fi adapters first, then by interface name.
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Kind != b.Kind {
			return a.Kind == "wifi"
		}
		return a.Interface < b.Interface
	})
	return out
}

func deviceState(n uint32) string {
	switch {
	case n == 10:
		return "unmanaged"
	case n == 20:
		return "unavailable"
	case n == 30:
		return "disconnected"
	case n >= 40 && n <= 90:
		return "connecting"
	case n == 100:
		return "connected"
	case n == 110:
		return "disconnecting"
	case n == deviceFailed:
		return "failed"
	}
	return "unknown"
}

// addresses returns the addresses of an IP4Config or IP6Config, in CIDR form.
func addresses(cfg map[string]dbus.Variant) []string {
	out := []string{}
	data, _ := cfg["AddressData"].Value().([]map[string]dbus.Variant)
	for _, a := range data {
		ip, err := netip.ParseAddr(str(a, "address"))
		if err != nil || ip.IsLinkLocalUnicast() {
			continue
		}
		out = append(out, netip.PrefixFrom(ip, int(u32(a, "prefix"))).String())
	}
	return out
}

func nameservers(cfg map[string]dbus.Variant) []string {
	out := []string{}
	data, _ := cfg["NameserverData"].Value().([]map[string]dbus.Variant)
	for _, a := range data {
		if ip := str(a, "address"); ip != "" {
			out = append(out, ip)
		}
	}
	return out
}

// wifiProfile returns the network name of a saved connection profile and when it
// was last used. It reports false for other profiles, including this laptop's
// own hotspots.
func wifiProfile(settings map[string]map[string]dbus.Variant) (ssid string, used uint64, ok bool) {
	wifi := settings["802-11-wireless"]
	if str(settings["connection"], "type") != "802-11-wireless" || str(wifi, "mode") == "ap" {
		return "", 0, false
	}
	name, _ := wifi["ssid"].Value().([]byte)
	used, _ = settings["connection"]["timestamp"].Value().(uint64)
	return string(name), used, len(name) > 0
}

// wifiSettings returns the partial profile for a network that is not saved yet.
// NetworkManager fills in the rest from the access point.
func wifiSettings(security, password string) (map[string]map[string]dbus.Variant, error) {
	key := map[string]dbus.Variant{"key-mgmt": dbus.MakeVariant(security)}
	switch security {
	case "open":
		return map[string]map[string]dbus.Variant{}, nil
	case "owe":
	case "wpa-psk":
		// A passphrase of 8 to 63 characters, or the 64 hex digits of the key.
		if n := len(password); n < 8 || n > 64 || (n == 64 && strings.Trim(password, "0123456789abcdefABCDEF") != "") {
			return nil, errors.New("The password must be 8 to 63 characters.")
		}
		key["psk"] = dbus.MakeVariant(password)
	case "sae":
		if password == "" {
			return nil, errors.New("Enter the network password.")
		}
		key["psk"] = dbus.MakeVariant(password)
	default:
		return nil, errors.New("Set up this kind of network in your system settings first.")
	}
	return map[string]map[string]dbus.Variant{"802-11-wireless-security": key}, nil
}

var errCanceled = errors.New("Connection canceled.")

// failure explains why a connection did not come up, from the reason given by
// the active connection and the one given by the network device.
func failure(activeReason, deviceReason uint32) error {
	const wrongPassword = "Wrong password, or no password was provided."
	const noAddress = "The network did not assign an IP address."

	if activeReason == 2 { // the user disconnected
		return errCanceled
	}
	switch deviceReason { // NMDeviceStateReason
	case 7:
		return errors.New(wrongPassword)
	case 8, 9, 10, 11: // the Wi-Fi supplicant gave up
		return errors.New("Could not authenticate. Check the password and the signal strength.")
	case 5, 15, 16, 17:
		return errors.New(noAddress)
	case 53:
		return errors.New("The network is out of range.")
	}
	switch activeReason { // NMActiveConnectionStateReason
	case 5:
		return errors.New(noAddress)
	case 6:
		return errors.New("Timed out while connecting.")
	case 9:
		return errors.New(wrongPassword)
	case 10:
		return errors.New("Authentication failed.")
	}
	return errors.New("Could not connect to the network.")
}

// friendly turns common NetworkManager errors into messages suitable for users.
func friendly(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("NetworkManager did not respond in time.")
	}
	dErr, ok := asDBusError(err)
	if !ok {
		return err
	}
	if strings.HasSuffix(dErr.Name, ".PermissionDenied") || dErr.Name == "org.freedesktop.DBus.Error.AccessDenied" {
		return errors.New("You do not have permission to change network settings.")
	}
	if dErr.Name == "org.freedesktop.DBus.Error.ServiceUnknown" {
		return errors.New("NetworkManager is not running.")
	}
	if len(dErr.Body) > 0 {
		if msg, _ := dErr.Body[0].(string); msg != "" {
			return errors.New(msg)
		}
	}
	return errors.New(dErr.Name)
}
