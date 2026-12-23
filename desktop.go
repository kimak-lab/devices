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

// trayTimeout is how long to wait for a tray before showing the window of an app
// that was started hidden. The tray can load after the app at login.
const trayTimeout = 10 * time.Second

// desktop connects the app to the user's session: the window, the tray, and
// notifications. Without a session bus, only the window works.
type desktop struct {
	prefs *settings.Service
	// window is nil until start. A second launch can ask for it before that.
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

func newDesktop(prefs *settings.Service) *desktop {
	d := &desktop{prefs: prefs, notifierReady: make(chan struct{})}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		log.Printf("no tray, notifications, or single instance: %v", err)
		return d
	}
	d.bus = bus
	return d
}

// singleInstance makes a second launch show the window of the first. It is nil
// without a session bus, because Wails would exit then.
func (d *desktop) singleInstance() *application.SingleInstanceOptions {
	if d.bus == nil {
		return nil
	}
	id := "io.github.kimak-lab.devices"
	if version == "dev" {
		id += ".dev" // Runs next to an installed copy.
	}
	return &application.SingleInstanceOptions{
		UniqueID:               id,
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

// start sets up the tray and notifications of a new app.
func (d *desktop) start(app *application.App, window *application.WebviewWindow, s services, hidden bool) {
	d.window.Store(window)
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

	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !d.prefs.CloseToTray() || !d.tray.Available() {
			return // Closes the window, which quits the app.
		}
		e.Cancel()
		window.Hide()
		if d.prefs.TakeTrayHint() {
			lang := d.prefs.Locale()
			d.notify(alerts.Message{
				ID:    "tray",
				Title: lang.T("Device Manager is still running"),
				Body:  lang.T("Open it from the system tray. You can change this in Settings."),
			})
		}
	})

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
}

// handle passes the payload of a state event to the tray and the alerts.
func (d *desktop) handle(state any) {
	if d.tray != nil {
		d.tray.Update(state)
		d.alerts.Update(state)
	}
}

func (d *desktop) show() {
	window := d.window.Load()
	if window == nil {
		return // Still starting, so the window is about to open anyway.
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
