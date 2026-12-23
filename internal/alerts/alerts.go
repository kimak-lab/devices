// Package alerts decides when to show a desktop notification.
package alerts

import (
	"maps"
	"math"
	"slices"
	"strings"
	"sync"

	"devices/internal/bluetooth"
	"devices/internal/i18n"
	"devices/internal/power"
	"devices/internal/update"
)

// rearm is how far, in percent, a battery must rise above the limit before it is
// reported again. It keeps a level that wavers from causing several alerts.
const rearm = 5

// Message is a desktop notification. A new one replaces an older one with the
// same ID.
type Message struct {
	ID    string
	Title string
	Body  string
}

// Alerts watches state events for things the user should know while the window
// is closed.
type Alerts struct {
	send     func(Message)
	settings func() (enabled bool, lowBattery int)
	language func() i18n.Language

	mu        sync.Mutex
	power     power.State
	bluetooth bluetooth.State
	warned    map[string]bool // Batteries reported since they were last charged.
	ready     string          // The update version already reported.
}

// New returns Alerts that show messages through send, which must not block.
// settings returns whether to report batteries, and the level that is low.
func New(send func(Message), settings func() (enabled bool, lowBattery int), language func() i18n.Language) *Alerts {
	return &Alerts{send: send, settings: settings, language: language, warned: map[string]bool{}}
}

// Warned returns the batteries that were reported since they were last charged.
func (a *Alerts) Warned() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Sorted(maps.Keys(a.warned))
}

// SetWarned marks batteries as reported, so that they are not reported again
// until they were charged. It takes the result of Warned.
func (a *Alerts) SetWarned(batteries []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, key := range batteries {
		a.warned[key] = true
	}
}

// Update handles the payload of a state event. Other events are ignored.
func (a *Alerts) Update(state any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch st := state.(type) {
	case power.State:
		a.power = st
		a.checkBatteries()
	case bluetooth.State:
		a.bluetooth = st
		a.checkBatteries()
	case update.State:
		if st.Ready && st.Version != a.ready {
			a.ready = st.Version
			lang := a.language()
			a.send(Message{
				ID:    "update",
				Title: lang.T("Version %s is ready", st.Version),
				Body:  lang.T("It will be installed when you quit or restart Device Manager."),
			})
		}
	}
}

func (a *Alerts) checkBatteries() {
	enabled, limit := a.settings()
	if !enabled {
		return
	}
	lang := a.language()
	for _, b := range batteries(a.power, a.bluetooth) {
		switch {
		case b.charging || b.percent > limit+rearm:
			delete(a.warned, b.key)
		case b.percent <= limit && !a.warned[b.key]:
			a.warned[b.key] = true
			a.send(Message{
				ID:    "battery " + b.key,
				Title: lang.T("%s battery is low", b.name),
				Body:  lang.T("%d%% remaining", b.percent),
			})
		}
	}
}

type battery struct {
	key      string
	name     string
	percent  int
	charging bool
}

// batteries lists the batteries of connected devices. The laptop's own battery
// is left out, because desktops already warn about it.
func batteries(ps power.State, bs bluetooth.State) []battery {
	var out []battery
	listed := map[string]bool{}
	for _, d := range bs.Devices {
		// UPower often knows the battery of a device that BlueZ does not report.
		up := findBattery(ps.Batteries, d.Address)
		if up != nil {
			listed[up.Path] = true
		}
		if !d.Connected {
			continue
		}
		b := battery{key: strings.ToLower(d.Address), name: d.Name}
		switch {
		case d.Battery != nil:
			b.percent = *d.Battery
		case up != nil && known(*up):
			b.percent = int(math.Round(up.Percentage))
		default:
			continue
		}
		b.charging = up != nil && charging(*up)
		out = append(out, b)
	}
	for _, p := range ps.Batteries {
		if p.PowerSupply || listed[p.Path] || !known(p) {
			continue
		}
		out = append(out, battery{
			key: p.Path, name: p.Model, percent: int(math.Round(p.Percentage)), charging: charging(p),
		})
	}
	return out
}

// findBattery returns the UPower battery of a Bluetooth device. Keep in sync
// with upowerBattery in frontend/src/lib/bt.ts.
func findBattery(list []power.Battery, address string) *power.Battery {
	mac := strings.ToLower(address)
	for i, b := range list {
		if strings.ToLower(b.Serial) == mac || strings.Contains(strings.ToLower(b.NativePath), mac) {
			return &list[i]
		}
	}
	return nil
}

func charging(b power.Battery) bool {
	return b.State == "charging" || b.State == "fully-charged"
}

// known reports whether UPower has read the level. Until a wireless device
// answers, it shows up as 0% in an unknown state.
func known(b power.Battery) bool {
	return b.Percentage > 0 || b.State != "unknown"
}
