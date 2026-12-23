package power

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func props(kv map[string]any) map[string]dbus.Variant {
	out := map[string]dbus.Variant{}
	for k, v := range kv {
		out[k] = dbus.MakeVariant(v)
	}
	return out
}

func TestReadBattery(t *testing.T) {
	got, ok := readBattery("/mouse", props(map[string]any{
		"Type": uint32(5), "State": uint32(2), "Percentage": 42.5, "IsPresent": true,
		"Model": "MX Master", "Serial": "00:00:5e:00:53:01", "UpdateTime": uint64(1700000000),
		"TimeToEmpty": int64(3600),
	}))
	want := Battery{
		Path: "/mouse", Model: "MX Master", Serial: "00:00:5e:00:53:01", Kind: "mouse",
		State: "discharging", Percentage: 42.5, TimeToEmpty: 3600, UpdatedAt: 1700000000,
	}
	if !ok || got != want {
		t.Errorf("battery = %+v, %v\nwant %+v", got, ok, want)
	}
}

func TestReadBatterySkips(t *testing.T) {
	for name, p := range map[string]map[string]any{
		"AC adapter": {"Type": uint32(1)},
		"empty slot": {"Type": uint32(2), "IsPresent": false},
	} {
		if b, ok := readBattery("/x", props(p)); ok {
			t.Errorf("%s: battery = %+v, want none", name, b)
		}
	}
}

func TestReadBatteryDefaultName(t *testing.T) {
	for _, c := range []struct {
		supply bool
		kind   uint32
		want   string
	}{
		{true, 2, "Laptop battery"},
		{false, 17, "Device (headset)"},
	} {
		b, ok := readBattery("/x", props(map[string]any{"Type": c.kind, "PowerSupply": c.supply}))
		if !ok || b.Model != c.want {
			t.Errorf("model = %q, %v, want %q", b.Model, ok, c.want)
		}
	}
}

// Properties of an unexpected type must not cause a panic.
func TestReadBatteryWrongTypes(t *testing.T) {
	b, ok := readBattery("/x", props(map[string]any{"Type": uint32(5), "Percentage": "full", "State": "x"}))
	if !ok || b.Percentage != 0 || b.State != "unknown" {
		t.Errorf("battery = %+v, %v", b, ok)
	}
}
