package main

import (
	"embed"
	"log"

	"devices/internal/audio"
	"devices/internal/bluetooth"
	"devices/internal/power"
	"devices/internal/usb"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Event bertipe: generator binding membuat API TypeScript yang strongly-typed.
	application.RegisterEvent[bluetooth.State](bluetooth.EventState)
	application.RegisterEvent[bluetooth.PairingPrompt](bluetooth.EventPairing)
	application.RegisterEvent[power.State](power.EventState)
	application.RegisterEvent[usb.State](usb.EventState)
	application.RegisterEvent[audio.State](audio.EventState)
}

func main() {
	var app *application.App
	emit := func(name string, data any) {
		if app != nil {
			app.Event.Emit(name, data)
		}
	}

	app = application.New(application.Options{
		Name:        "Device Manager",
		Description: "Kelola perangkat periferal laptop: Bluetooth, baterai, USB, dan audio",
		Services: []application.Service{
			application.NewService(bluetooth.New(emit)),
			application.NewService(power.New(emit)),
			application.NewService(usb.New(emit)),
			application.NewService(audio.New(emit)),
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
		BackgroundColour: application.NewRGB(20, 21, 26),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
