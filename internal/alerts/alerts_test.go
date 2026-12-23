package alerts

import (
	"reflect"
	"testing"

	"devices/internal/bluetooth"
	"devices/internal/i18n"
	"devices/internal/power"
	"devices/internal/update"
)

const mac = "00:00:5E:00:53:01"

func newAlerts(enabled *bool) (*Alerts, *[]string) {
	var sent []string
	a := New(func(m Message) { sent = append(sent, m.Title+": "+m.Body) },
		func() (bool, int) { return *enabled, 15 },
		func() i18n.Language { return i18n.English })
	return a, &sent
}

func headset(percent int, connected bool) bluetooth.State {
	return bluetooth.State{Devices: []bluetooth.Device{{
		Address: mac, Name: "Headset", Connected: connected, Battery: &percent,
	}}}
}

func mouse(percent float64, state string) power.State {
	return power.State{Batteries: []power.Battery{{Path: "/mouse", Model: "Mouse", Percentage: percent, State: state}}}
}

func expect(t *testing.T, sent *[]string, want ...string) {
	t.Helper()
	if len(*sent) != len(want) || len(want) > 0 && !reflect.DeepEqual(*sent, want) {
		t.Errorf("sent %q, want %q", *sent, want)
	}
	*sent = nil
}

func TestWarnsOncePerDischarge(t *testing.T) {
	on := true
	a, sent := newAlerts(&on)
	a.Update(mouse(16, "discharging"))
	expect(t, sent)
	a.Update(mouse(15, "discharging"))
	expect(t, sent, "Mouse battery is low: 15% remaining")
	a.Update(mouse(12, "discharging"))
	a.Update(mouse(18, "discharging")) // Wavers, but was not charged.
	a.Update(mouse(12, "discharging"))
	expect(t, sent)
	a.Update(mouse(12, "charging"))
	a.Update(mouse(14, "discharging"))
	expect(t, sent, "Mouse battery is low: 14% remaining")
	a.Update(mouse(90, "discharging"))
	a.Update(mouse(10, "discharging"))
	expect(t, sent, "Mouse battery is low: 10% remaining")
}

func TestReconnectingDoesNotRepeat(t *testing.T) {
	on := true
	a, sent := newAlerts(&on)
	a.Update(headset(10, true))
	a.Update(headset(10, false))
	a.Update(headset(10, true))
	expect(t, sent, "Headset battery is low: 10% remaining")
}

// A device known to both BlueZ and UPower is reported once, by its own name.
func TestSameDeviceInBothSources(t *testing.T) {
	on := true
	a, sent := newAlerts(&on)
	up := power.State{Batteries: []power.Battery{{Path: "/hs", Model: "HS-1", Serial: mac, Percentage: 9, State: "discharging"}}}
	a.Update(headset(9, true))
	a.Update(up)
	expect(t, sent, "Headset battery is low: 9% remaining")
}

func TestIgnored(t *testing.T) {
	on := true
	a, sent := newAlerts(&on)
	a.Update(mouse(0, "unknown"))
	a.Update(mouse(5, "fully-charged"))
	a.Update(headset(5, false))
	a.Update(power.State{Batteries: []power.Battery{{Path: "/laptop", PowerSupply: true, Percentage: 3, State: "discharging"}}})
	a.Update("other")
	expect(t, sent)
}

func TestTurnedOff(t *testing.T) {
	on := false
	a, sent := newAlerts(&on)
	a.Update(mouse(5, "discharging"))
	expect(t, sent)
	on = true
	a.Update(mouse(5, "discharging"))
	expect(t, sent, "Mouse battery is low: 5% remaining")
}

func TestUpdateReady(t *testing.T) {
	on := false // The setting is only about batteries.
	a, sent := newAlerts(&on)
	a.Update(update.State{Version: "1.1.0"})
	expect(t, sent)
	a.Update(update.State{Version: "1.1.0", Ready: true})
	a.Update(update.State{Version: "1.1.0", Ready: true, CheckedAt: 1})
	expect(t, sent, "Version 1.1.0 is ready: It will be installed when you quit or restart Device Manager.")
}

func TestSetWarned(t *testing.T) {
	on := true
	old, sent := newAlerts(&on)
	old.Update(mouse(12, "discharging"))
	expect(t, sent, "Mouse battery is low: 12% remaining")

	a, sent := newAlerts(&on)
	a.SetWarned(old.Warned())
	a.Update(mouse(11, "discharging"))
	expect(t, sent)
	a.Update(mouse(50, "charging"))
	a.Update(mouse(10, "discharging"))
	expect(t, sent, "Mouse battery is low: 10% remaining")
}
