package main

import (
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"devices/internal/settings"

	"github.com/godbus/dbus/v5"
)

// handoverEnv holds the handover, as JSON, in the environment of a new copy.
const handoverEnv = "DEVICES_HANDOVER"

// handoverTimeout is how long a new copy waits for the old one to exit.
const handoverTimeout = 5 * time.Second

// handover is what the app passes on when its window closes to the tray. A new
// copy without a window then takes over, because that is the only way to free the
// memory of the web view: WebKit keeps it even after the window is destroyed.
type handover struct {
	// Width and Height are the size of the window, or 0 for the default size.
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
	// Warned are the low batteries that the user already knows about.
	Warned []string `json:"warned"`
}

// takeHandover returns what the previous copy of the app passed on, or nil if the
// user started this one.
func takeHandover() *handover {
	data, ok := os.LookupEnv(handoverEnv)
	if !ok {
		return nil
	}
	os.Unsetenv(handoverEnv) // Not for the programs that this app starts.
	h := &handover{}
	if err := json.Unmarshal([]byte(data), h); err != nil {
		log.Printf("handover: %v", err)
	}
	return h
}

// start opens a copy of the app in the tray. This copy must exit right after.
func (h handover) start() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, settings.HiddenFlag)
	cmd.Env = append(handoverEnviron(os.Environ()), handoverEnv+"="+string(data))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Start()
}

// handoverEnviron leaves out the variables that belong to one launch of the app.
func handoverEnviron(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return name == handoverEnv || name == "DESKTOP_STARTUP_ID" || name == "XDG_ACTIVATION_TOKEN"
	})
}

// waitForName waits until no app owns a bus name. Until the old copy has exited,
// the new one would count as a second instance.
func waitForName(bus *dbus.Conn, name string) {
	for deadline := time.Now().Add(handoverTimeout); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		var owned bool
		if err := bus.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, name).Store(&owned); err != nil || !owned {
			return
		}
	}
}
