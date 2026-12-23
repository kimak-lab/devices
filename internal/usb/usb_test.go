package usb

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// sysfs creates a fake /sys/bus/usb/devices from files by path.
func sysfs(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestReadState(t *testing.T) {
	root := sysfs(t, map[string]string{
		"usb1/busnum": "1", "usb1/devnum": "1", "usb1/bDeviceClass": "09", "usb1/product": "xHCI Host Controller",
		"1-2/busnum": "1", "1-2/devnum": "5", "1-2/bDeviceClass": "00", "1-2/product": "Keyboard",
		"1-2/manufacturer": "ACME", "1-2/speed": "1.5", "1-2/bMaxPower": "100mA", "1-2/version": " 2.00",
		"1-2/removable":             "removable",
		"1-2:1.1/bInterfaceClass":   "ff",
		"1-2:1.0/bInterfaceClass":   "03",
		"1-2.3/busnum":              "1",
		"1-2.3/idVendor":            "zzzz",
		"1-2.3/idProduct":           "0001",
		"1-2.3/bDeviceClass":        "42",
		"1-2.3:1.0/bInterfaceClass": "08",
	})
	driver := filepath.Join(root, "1-2:1.0", "driver")
	if err := os.Symlink("../../drivers/usbhid", driver); err != nil {
		t.Fatal(err)
	}

	st := readState(root)
	if st.Error != "" || len(st.Devices) != 3 {
		t.Fatalf("state = %+v", st)
	}
	hub, kbd, child := st.Devices[0], st.Devices[1], st.Devices[2]
	if hub.ID != "usb1" || !hub.IsRootHub || !hub.IsHub || hub.Class != "Hub" {
		t.Errorf("root hub = %+v", hub)
	}
	want := Device{
		ID: "1-2", Bus: 1, Address: 5, Manufacturer: "ACME", Product: "Keyboard", SpeedMbps: 1.5,
		USBVersion: "2.00", Class: "HID", Removable: "removable", Parent: "usb1", MaxPowerMA: 100,
		Interfaces: []Interface{{"1.0", "HID", "usbhid"}, {"1.1", "Vendor specific", ""}},
	}
	if !reflect.DeepEqual(kbd, want) {
		t.Errorf("keyboard = %+v\nwant %+v", kbd, want)
	}
	// Without a name anywhere, the IDs are shown.
	if child.Product != "Device zzzz:0001" || child.Parent != "1-2" || child.Class != "Class 0x42" {
		t.Errorf("child = %+v", child)
	}
}

func TestReadStateWithoutSysfs(t *testing.T) {
	st := readState(filepath.Join(t.TempDir(), "missing"))
	if st.Error == "" || st.Devices == nil {
		t.Errorf("state = %+v, want an error and an empty list", st)
	}
}
