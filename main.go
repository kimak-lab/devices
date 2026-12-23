package main

import (
	"embed"
	"fmt"
	"log"
	"os"
	"slices"

	"devices/internal/audio"
	"devices/internal/bluetooth"
	"devices/internal/network"
	"devices/internal/performance"
	"devices/internal/power"
	"devices/internal/settings"
	"devices/internal/update"
	"devices/internal/usb"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Registering events lets the binding generator emit typed TypeScript events.
	application.RegisterEvent[bluetooth.State](bluetooth.EventState)
	application.RegisterEvent[bluetooth.PairingPrompt](bluetooth.EventPairing)
	application.RegisterEvent[power.State](power.EventState)
	application.RegisterEvent[usb.State](usb.EventState)
	application.RegisterEvent[network.State](network.EventState)
	application.RegisterEvent[audio.State](audio.EventState)
	application.RegisterEvent[audio.StreamState](audio.EventStreams)
	application.RegisterEvent[update.State](update.EventState)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("devices", version)
		return
	}

	prefs := settings.New()
	desk := newDesktop(prefs, takeHandover())

	var app *application.App
	emit := func(name string, data any) {
		if app != nil {
			app.Event.Emit(name, data)
			desk.handle(data)
		}
	}

	s := services{
		bluetooth: bluetooth.New(emit),
		audio:     audio.New(emit),
		power:     power.New(emit),
		update:    update.New(emit, version, prefs.AutoUpdate),
	}
	app = application.New(application.Options{
		Name:        "Device Manager",
		Description: "Manage laptop peripherals: Bluetooth, network, battery, USB, and audio",
		Services: []application.Service{
			application.NewService(s.bluetooth),
			application.NewService(network.New(emit)),
			application.NewService(s.power),
			application.NewService(usb.New(emit)),
			application.NewService(s.audio),
			application.NewService(performance.New()),
			application.NewService(prefs),
			application.NewService(s.update),
		},
		SingleInstance: desk.singleInstance(),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Linux: application.LinuxOptions{
			// Desktops find the icon of a window by this ID, so it must match
			// StartupWMClass in the .desktop files.
			ApplicationID: appID,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// At login, open in the tray if that is also where closing the window leads.
	hidden := slices.Contains(os.Args[1:], settings.HiddenFlag) && prefs.CloseToTray() && desk.bus != nil
	desk.start(app, application.WebviewWindowOptions{
		Title:            "Device Manager",
		Width:            1100,
		Height:           720,
		MinWidth:         760,
		MinHeight:        520,
		BackgroundColour: application.NewRGB(16, 19, 28),
		URL:              "/",
	}, s, hidden)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	desk.handOver()
}
