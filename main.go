package main

import (
	"embed"
	"fmt"
	"log"
	"os"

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
	application.RegisterEvent[update.State](update.EventState)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("devices", version)
		return
	}

	var app *application.App
	emit := func(name string, data any) {
		if app != nil {
			app.Event.Emit(name, data)
		}
	}

	prefs := settings.New()
	app = application.New(application.Options{
		Name:        "Device Manager",
		Description: "Manage laptop peripherals: Bluetooth, network, battery, USB, and audio",
		Services: []application.Service{
			application.NewService(bluetooth.New(emit)),
			application.NewService(network.New(emit)),
			application.NewService(power.New(emit)),
			application.NewService(usb.New(emit)),
			application.NewService(audio.New(emit)),
			application.NewService(performance.New()),
			application.NewService(prefs),
			application.NewService(update.New(emit, version, prefs.AutoUpdate)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Linux: application.LinuxOptions{
			ProgramName: "devices",
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Device Manager",
		Width:            1100,
		Height:           720,
		MinWidth:         760,
		MinHeight:        520,
		BackgroundColour: application.NewRGB(16, 19, 28),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
