package bluetooth

import (
	"fmt"
	"regexp"
	"strings"

	"devices/internal/hwids"
)

// The tables below decode the Class of Device field, as defined in the Bluetooth
// Assigned Numbers.

var majorClasses = map[uint32]string{
	0: "Miscellaneous", 1: "Computer", 2: "Phone", 3: "Network", 4: "Audio/Video",
	5: "Peripheral", 6: "Imaging", 7: "Wearable", 8: "Toy", 9: "Health",
	31: "Uncategorized",
}

var computerMinor = map[uint32]string{
	1: "Desktop", 2: "Server", 3: "Laptop", 4: "Handheld", 5: "Palm", 6: "Wearable", 7: "Tablet",
}

var phoneMinor = map[uint32]string{
	1: "Cellular", 2: "Cordless", 3: "Smartphone", 4: "Modem", 5: "ISDN",
}

var avMinor = map[uint32]string{
	1: "Headset", 2: "Hands-free", 4: "Microphone", 5: "Loudspeaker", 6: "Headphone",
	7: "Portable audio", 8: "Car audio", 9: "Set-top box", 10: "HiFi", 11: "VCR",
	12: "Video camera", 13: "Camcorder", 14: "Video monitor", 15: "Display + speaker",
	16: "Video conferencing", 18: "Gaming/toy",
}

var peripheralKind = map[uint32]string{1: "Keyboard", 2: "Pointing device", 3: "Keyboard + pointing"}

var peripheralSub = map[uint32]string{
	1: "Joystick", 2: "Gamepad", 3: "Remote control", 4: "Sensor", 5: "Tablet digitizer",
	6: "Card reader", 7: "Digital pen", 8: "Scanner", 9: "Gestural",
}

var wearableMinor = map[uint32]string{1: "Watch", 2: "Pager", 3: "Jacket", 4: "Helmet", 5: "Glasses"}

var serviceClassBits = []struct {
	bit  uint
	name string
}{
	{13, "Limited discoverable"}, {14, "LE Audio"}, {16, "Positioning"}, {17, "Networking"},
	{18, "Rendering"}, {19, "Capturing"}, {20, "Object transfer"}, {21, "Audio"},
	{22, "Telephony"}, {23, "Information"},
}

// decodeClass splits a Class of Device value into readable names.
func decodeClass(cls uint32) (major, minor string, services []string) {
	services = []string{}
	if cls == 0 {
		return "", "", services
	}
	m := (cls >> 8) & 0x1f
	sub := (cls >> 2) & 0x3f
	major = majorClasses[m]
	if major == "" {
		major = fmt.Sprintf("Class %d", m)
	}
	switch m {
	case 1:
		minor = computerMinor[sub]
	case 2:
		minor = phoneMinor[sub]
	case 4:
		minor = avMinor[sub]
	case 5:
		parts := []string{}
		if k := peripheralKind[(sub>>4)&0x3]; k != "" {
			parts = append(parts, k)
		}
		if s := peripheralSub[sub&0xf]; s != "" {
			parts = append(parts, s)
		}
		minor = strings.Join(parts, ", ")
	case 6:
		parts := []string{}
		for i, n := range []string{"Display", "Camera", "Scanner", "Printer"} {
			if sub&(1<<(2+i)) != 0 {
				parts = append(parts, n)
			}
		}
		minor = strings.Join(parts, ", ")
	case 7:
		minor = wearableMinor[sub]
	}
	for _, s := range serviceClassBits {
		if cls&(1<<s.bit) != 0 {
			services = append(services, s.name)
		}
	}
	return major, minor, services
}

// baseUUIDSuffix is shared by all UUIDs assigned by the Bluetooth SIG.
const baseUUIDSuffix = "-0000-1000-8000-00805f9b34fb"

// profileNames maps 16-bit service UUIDs to their names.
var profileNames = map[string]string{
	// Protocol UUIDs, which some devices advertise alongside their services.
	"0001": "SDP protocol",
	"0003": "RFCOMM protocol",
	"000f": "BNEP protocol",
	"0011": "HIDP protocol",
	"0017": "AVCTP protocol",
	"0019": "AVDTP protocol",
	"0100": "L2CAP protocol",
	"1000": "Service Discovery (SDP)",
	"1101": "Serial Port (SPP)",
	"1103": "Dial-up Networking",
	"1104": "IrMC Sync",
	"1105": "OBEX Object Push",
	"1106": "OBEX File Transfer",
	"1108": "Headset (HSP)",
	"110a": "Audio Source (A2DP)",
	"110b": "Audio Sink (A2DP)",
	"110c": "Remote Control Target (AVRCP)",
	"110d": "Advanced Audio Distribution (A2DP)",
	"110e": "Remote Control (AVRCP)",
	"110f": "Remote Control Controller (AVRCP)",
	"1112": "Headset Audio Gateway (HSP)",
	"1115": "Personal Area Network (PANU)",
	"1116": "Network Access Point (NAP)",
	"1117": "Group Network (GN)",
	"111e": "Handsfree (HFP)",
	"111f": "Handsfree Audio Gateway (HFP)",
	"112d": "SIM Access",
	"112f": "Phonebook Access (PBAP)",
	"1132": "Message Access (MAP)",
	"1124": "Human Interface Device (HID)",
	"1200": "PnP Information",
	"1203": "Generic Audio",
	"1800": "Generic Access (GAP)",
	"1801": "Generic Attribute (GATT)",
	"180a": "Device Information",
	"180f": "Battery Service",
	"1812": "HID over GATT (HOGP)",
	"1813": "Scan Parameters",
	"1844": "Volume Control (LE Audio)",
	"184e": "Audio Stream Control (LE Audio)",
	"184f": "Broadcast Audio Scan (LE Audio)",
	"1850": "Published Audio Capabilities (LE Audio)",
	"1853": "Common Audio (LE Audio)",
	"fe2c": "Google Fast Pair",
}

// Profile is a service or profile advertised by a device.
type Profile struct {
	UUID string `json:"uuid"`
	// Short is the 16-bit form of a standard UUID, e.g. "1124". It is empty for
	// vendor-specific UUIDs.
	Short string `json:"short"`
	Name  string `json:"name"`
}

func decodeUUIDs(uuids []string) []Profile {
	out := make([]Profile, 0, len(uuids))
	for _, u := range uuids {
		u = strings.ToLower(u)
		p := Profile{UUID: u}
		if strings.HasPrefix(u, "0000") && strings.HasSuffix(u, baseUUIDSuffix) && len(u) == 36 {
			p.Short = u[4:8]
			p.Name = profileNames[p.Short]
			if p.Name == "" {
				p.Name = "Service 0x" + strings.ToUpper(p.Short)
			}
		} else {
			p.Name = "Vendor-specific service"
		}
		out = append(out, p)
	}
	return out
}

var modaliasRe = regexp.MustCompile(`^(usb|bluetooth):v([0-9A-Fa-f]{4})p([0-9A-Fa-f]{4})d([0-9A-Fa-f]{4})$`)

// DeviceID identifies the vendor and product, decoded from the modalias.
type DeviceID struct {
	// Source is the registry that assigned VendorID: "usb" (USB-IF) or
	// "bluetooth" (Bluetooth SIG).
	Source      string `json:"source"`
	VendorID    string `json:"vendorId"`
	ProductID   string `json:"productId"`
	Version     string `json:"version"`
	VendorName  string `json:"vendorName"`
	ProductName string `json:"productName"`
}

func decodeModalias(m string) *DeviceID {
	g := modaliasRe.FindStringSubmatch(m)
	if g == nil {
		return nil
	}
	id := &DeviceID{
		Source:    g[1],
		VendorID:  strings.ToLower(g[2]),
		ProductID: strings.ToLower(g[3]),
		Version:   strings.ToLower(g[4]),
	}
	if id.Source == "usb" {
		id.VendorName, id.ProductName = hwids.LookupUSB(id.VendorID, id.ProductID)
	}
	return id
}
