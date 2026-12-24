package main

import (
	_ "embed"
	"log"
	"sync/atomic"
	"time"

	"devices/internal/alerts"
	"devices/internal/audio"
	"devices/internal/bluetooth"
	"devices/internal/power"
	"devices/internal/settings"
	"devices/internal/tray"
	"devices/internal/update"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

//go:embed frontend/public/devices.png
var icon []byte

// appID identifies the app to the desktop. Only its last part may contain "-":
// xdg-desktop-portal 1.21 crashes on other IDs.
const appID = "io.github.kimak_lab.devices"

// trayTimeout is how long to wait for a tray before showing the window of an app
// that was started hidden. The tray can load after the app at login.
const trayTimeout = 10 * time.Second

// desktop connects the app to the user's session: the window, the tray, and
// notifications. Without a session bus, only the window works.
type desktop struct {
	prefs *settings.Service
	// previous is nil unless this copy took over from one that closed its window.
	previous *handover
	// next is set when the window closes to the tray.
	next atomic.Pointer[handover]

	// open creates the window. It is nil until start, and a second launch can ask
	// for the window before that.
	open atomic.Pointer[func()]
	// window is nil until the window is needed: in the tray, the app runs without
	// one to save memory.
	window atomic.Pointer[application.WebviewWindow]

	// The fields below are nil without a session bus.
	bus    *dbus.Conn
	tray   *tray.Tray
	alerts *alerts.Alerts

	// notifier is nil if notifications do not work. It is set before
	// notifierReady is closed.
	notifier      *notifications.NotificationService
	notifierReady chan struct{}
}

func newDesktop(prefs *settings.Service, previous *handover) *desktop {
	d := &desktop{prefs: prefs, previous: previous, notifierReady: make(chan struct{})}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		log.Printf("no tray, notifications, or single instance: %v", err)
		return d
	}
	d.bus = bus
	if previous != nil {
		waitForName(bus, instanceID()+".SingleInstance") // The name that Wails uses.
	}
	return d
}

// instanceID is shared by the copies of the app that cannot run side by side.
func instanceID() string {
	if version == "dev" {
		return appID + ".dev" // Runs next to an installed copy.
	}
	return appID
}

// singleInstance makes a second launch show the window of the first. It is nil
// without a session bus, because Wails would exit then.
func (d *desktop) singleInstance() *application.SingleInstanceOptions {
	if d.bus == nil {
		return nil
	}
	return &application.SingleInstanceOptions{
		UniqueID:               instanceID(),
		OnSecondInstanceLaunch: func(application.SecondInstanceData) { d.show() },
	}
}

// services are the parts of the app that the tray and the alerts use.
type services struct {
	bluetooth *bluetooth.Service
	audio     *audio.Service
	power     *power.Service
	update    *update.Service
}

// start sets up the window, tray, and notifications of a new app. If hidden is
// set, the window is only created once the user asks for it.
func (d *desktop) start(app *application.App, window application.WebviewWindowOptions, s services, hidden bool) {
	var opened atomic.Bool
	open := func() {
		// Not a sync.Once: creating the window needs the main thread, which must
		// not wait here for another caller.
		if opened.CompareAndSwap(false, true) {
			d.openWindow(app, window)
		}
	}
	d.open.Store(&open)
	if !hidden {
		open()
	}
	if d.bus == nil {
		return
	}
	notifier := notifications.New()
	notifier.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error == nil && r.Response.ActionIdentifier == notifications.DefaultActionIdentifier {
			d.show()
		}
	})
	d.alerts = alerts.New(d.notify, d.prefs.BatteryAlerts, d.prefs.Locale)
	if d.previous != nil {
		d.alerts.SetWarned(d.previous.Warned)
	}
	d.tray = tray.New(d.bus, tray.Actions{
		Show:    d.show,
		Quit:    app.Quit,
		Restart: s.update.Restart,
		SetConnected: func(path string, connected bool) error {
			if connected {
				return s.bluetooth.Connect(path)
			}
			return s.bluetooth.Disconnect(path)
		},
		SetOutput: s.audio.SetDefaultSink,
		Language:  d.prefs.Locale,
		Failed: func(err error) {
			d.notify(alerts.Message{ID: "error", Title: "Device Manager", Body: d.prefs.Locale().Message(err.Error())})
		},
	})

	d.prefs.OnLanguageChange(d.tray.Refresh)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		ctx := app.Context()
		go func() {
			defer close(d.notifierReady)
			// Not registered as a service: a failure would then stop the app.
			if err := notifier.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
				log.Printf("notifications: %v", err)
				return
			}
			d.notifier = notifier
		}()
		go d.tray.Run(ctx, app, icon)
		// The services only report changes, so read the first state here.
		go d.handle(s.bluetooth.GetState())
		go d.handle(s.audio.GetState())
		go d.handle(s.power.GetState())
		go d.handle(s.update.GetState())
		if hidden && !d.tray.WaitAvailable(trayTimeout) {
			d.show()
		}
	})

	if d.previous != nil && d.prefs.TakeTrayHint() {
		lang := d.prefs.Locale()
		d.notify(alerts.Message{
			ID:    "tray",
			Title: lang.T("Device Manager is still running"),
			Body:  lang.T("Open it from the system tray. You can change this in Settings."),
		})
	}
}

// openWindow creates the window, as large as it was before it closed to the tray.
func (d *desktop) openWindow(app *application.App, options application.WebviewWindowOptions) {
	if p := d.previous; p != nil {
		if p.Width > 0 && p.Height > 0 {
			options.Width, options.Height = p.Width, p.Height
		}
		if p.Maximised {
			options.StartState = application.WindowStateMaximised
		}
	}
	window := app.Window.NewWithOptions(options)
	// Closing the window always quits the app. If it should stay in the tray, a new
	// copy without a window takes over.
	window.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		if app.Context().Err() != nil {
			return // The user quit the app, which closes the window as well.
		}
		if d.tray == nil || !d.prefs.CloseToTray() || !d.tray.Available() {
			return
		}
		h := &handover{Maximised: window.IsMaximised(), Warned: d.alerts.Warned()}
		if !h.Maximised {
			h.Width, h.Height = window.Size()
		}
		d.next.Store(h)
	})
	d.window.Store(window)
}

// handOver starts the copy of the app that stays in the tray, if the window was
// closed for that. The app must have stopped, and must exit after this.
func (d *desktop) handOver() {
	if h := d.next.Load(); h != nil {
		if err := h.start(); err != nil {
			log.Printf("cannot stay in the tray: %v", err)
		}
	}
}

// handle passes the payload of a state event to the tray and the alerts.
func (d *desktop) handle(state any) {
	if d.tray != nil {
		d.tray.Update(state)
		d.alerts.Update(state)
	}
}

func (d *desktop) show() {
	open := d.open.Load()
	if open == nil {
		return // Still starting, so the window is about to open anyway.
	}
	window := d.window.Load()
	if window == nil {
		(*open)()
		return
	}
	window.Show()
	if window.IsMinimised() {
		window.UnMinimise()
	}
	window.Focus()
}

// notify shows a notification without waiting for it.
func (d *desktop) notify(m alerts.Message) {
	go func() {
		<-d.notifierReady
		if d.notifier == nil {
			return
		}
		err := d.notifier.SendNotification(notifications.NotificationOptions{ID: m.ID, Title: m.Title, Body: m.Body})
		if err != nil {
			log.Printf("notifications: %v", err)
		}
	}()
}
