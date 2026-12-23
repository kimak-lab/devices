// Package tray shows the app in the system tray, with a menu to connect
// Bluetooth devices and to choose the audio output.
package tray

import (
	"context"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"devices/internal/audio"
	"devices/internal/bluetooth"
	"devices/internal/i18n"
	"devices/internal/update"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// watcher is the bus name of the desktop's tray. GNOME only has one with the
// AppIndicator extension.
const watcher = "org.kde.StatusNotifierWatcher"

// Actions are the functions behind the menu items.
type Actions struct {
	Show    func()
	Quit    func()
	Restart func() error
	// SetConnected connects or disconnects a Bluetooth device.
	SetConnected func(path string, connected bool) error
	SetOutput    func(name string) error
	// Language returns the language of the menu.
	Language func() i18n.Language
	// Failed tells the user that an action did not work.
	Failed func(error)
}

// Tray is the app's icon in the system tray.
type Tray struct {
	conn    *dbus.Conn
	actions Actions
	changed chan struct{} // Holds a value if the menu may be out of date.

	mu        sync.Mutex
	bluetooth bluetooth.State
	audio     audio.State
	update    update.State
}

// New returns a Tray that uses the given session bus connection.
func New(conn *dbus.Conn, actions Actions) *Tray {
	return &Tray{conn: conn, actions: actions, changed: make(chan struct{}, 1)}
}

// Available reports whether the desktop shows tray icons at the moment.
func (t *Tray) Available() bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var owned bool
	err := t.conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, watcher).Store(&owned)
	return err == nil && owned
}

// WaitAvailable waits for the desktop to show tray icons, which can take a while
// after login. It reports false if that does not happen in time.
func (t *Tray) WaitAvailable(timeout time.Duration) bool {
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		if t.Available() {
			return true
		}
	}
	return false
}

// Run shows the icon and keeps the menu up to date. It must be called once the
// app has started, and only returns when ctx ends.
func (t *Tray) Run(ctx context.Context, app *application.App, icon []byte) {
	tray := app.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip(app.Config().Name)
	tray.OnClick(t.actions.Show)

	var menu *application.Menu
	var shown []item
	for {
		t.mu.Lock()
		items := items(t.actions.Language(), t.bluetooth, t.audio, t.update)
		t.mu.Unlock()
		// Replacing the menu can close it, so only do that if it is different.
		if menu == nil || !slices.Equal(items, shown) {
			old := menu
			menu, shown = t.build(items), items
			tray.SetMenu(menu)
			if old != nil {
				old.Destroy()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.changed:
		}
	}
}

// Update handles the payload of a state event. Other events are ignored. It
// never waits for the main thread, so it is safe to call during shutdown.
func (t *Tray) Update(state any) {
	t.mu.Lock()
	switch st := state.(type) {
	case bluetooth.State:
		t.bluetooth = st
	case audio.State:
		t.audio = st
	case update.State:
		t.update = st
	default:
		t.mu.Unlock()
		return
	}
	t.mu.Unlock()
	t.Refresh()
}

// Refresh updates the menu, such as after a change of the language.
func (t *Tray) Refresh() {
	select {
	case t.changed <- struct{}{}:
	default:
	}
}

type kind int

const (
	separator kind = iota
	header
	show
	device
	output
	restart
	quit
)

// item is a line of the menu.
type item struct {
	kind    kind
	label   string
	id      string // The device path or output name.
	checked bool
}

// items returns the content of the menu.
func items(lang i18n.Language, bs bluetooth.State, as audio.State, us update.State) []item {
	out := []item{{kind: show, label: lang.T("Open Device Manager")}}

	powered := slices.ContainsFunc(bs.Adapters, func(a bluetooth.Adapter) bool { return a.Powered })
	var devices []item
	for _, d := range bs.Devices {
		if powered && d.Paired && !d.Blocked {
			devices = append(devices, item{device, d.Name, d.Path, d.Connected})
		}
	}
	// Connected devices come first in the state. Sort by name instead, so that
	// they stay in place when they connect.
	slices.SortStableFunc(devices, func(a, b item) int { return strings.Compare(strings.ToLower(a.label), strings.ToLower(b.label)) })
	if len(devices) > 0 {
		out = append(out, item{kind: separator}, item{kind: header, label: "Bluetooth"})
		out = append(out, devices...)
	}

	if len(as.Sinks) > 0 {
		out = append(out, item{kind: separator}, item{kind: header, label: lang.T("Sound output")})
		for _, n := range as.Sinks {
			out = append(out, item{output, n.Description, n.Name, n.IsDefault})
		}
	}

	out = append(out, item{kind: separator})
	if us.Ready {
		out = append(out, item{kind: restart, label: lang.T("Restart to update to %s", us.Version)})
	}
	return append(out, item{kind: quit, label: lang.T("Quit")})
}

func (t *Tray) build(items []item) *application.Menu {
	menu := application.NewMenu()
	for _, i := range items {
		switch i.kind {
		case separator:
			menu.AddSeparator()
		case header:
			menu.Add(i.label).SetEnabled(false)
		case show:
			menu.Add(i.label).OnClick(func(*application.Context) { t.actions.Show() })
		case quit:
			menu.Add(i.label).OnClick(func(*application.Context) { t.actions.Quit() })
		case restart:
			menu.Add(i.label).OnClick(t.try(nil, t.actions.Restart))
		case device:
			m := menu.AddCheckbox(i.label, i.checked)
			m.OnClick(t.try(m, func() error { return t.actions.SetConnected(i.id, !i.checked) }))
		case output:
			// A checkbox, because radio items only accept a click on another
			// item, and cannot be undone if the change fails.
			m := menu.AddCheckbox(i.label, i.checked)
			m.OnClick(t.try(m, func() error { return t.actions.SetOutput(i.id) }))
		}
	}
	return menu
}

// try returns a click handler for an action that may fail. A click toggles the
// check mark right away, so it is set back to what the state says.
func (t *Tray) try(m *application.MenuItem, action func() error) func(*application.Context) {
	return func(*application.Context) {
		if m != nil {
			m.SetChecked(!m.Checked())
		}
		if err := action(); err != nil {
			log.Printf("tray: %v", err)
			t.actions.Failed(err)
		}
	}
}
