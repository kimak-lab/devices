// Package settings stores the user's preferences and controls whether the app
// opens at login.
package settings

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// autostartID names the entry in ~/.config/autostart. install.sh removes it by
// this name.
const autostartID = "devices"

// State holds the current settings.
type State struct {
	// AutoUpdate reports whether new versions are downloaded without asking.
	AutoUpdate bool `json:"autoUpdate"`
	// LaunchAtLogin reports whether the app opens when the user logs in.
	LaunchAtLogin bool `json:"launchAtLogin"`
}

// preferences is the content of the settings file. LaunchAtLogin is not in it:
// the autostart entry itself is the only record of that.
type preferences struct {
	AutoUpdate bool `json:"autoUpdate"`
}

// Service exposes the settings to the frontend.
type Service struct {
	path string // "" if the user has no config folder.

	mu    sync.Mutex
	prefs preferences
}

// New returns a Service with the saved preferences, or the defaults if there
// are none.
func New() *Service {
	s := &Service{prefs: preferences{AutoUpdate: true}}
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Printf("settings: %v", err)
		return s
	}
	s.path = filepath.Join(dir, "devices", "settings.json")
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s
	}
	// Decode into a copy, so that a damaged file leaves the defaults intact.
	prefs := s.prefs
	if err == nil {
		err = json.Unmarshal(data, &prefs)
	}
	if err != nil {
		log.Printf("settings: using the defaults: %v", err)
		return s
	}
	s.prefs = prefs
	return s
}

// GetState returns the current settings.
func (s *Service) GetState() State {
	login, err := application.Get().Autostart.IsEnabled()
	if err != nil {
		log.Printf("settings: %v", err)
	}
	return State{AutoUpdate: s.AutoUpdate(), LaunchAtLogin: login}
}

// AutoUpdate reports whether new versions are downloaded without asking.
//
//wails:ignore
func (s *Service) AutoUpdate() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prefs.AutoUpdate
}

// SetAutoUpdate chooses whether new versions are downloaded without asking.
func (s *Service) SetAutoUpdate(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prefs := s.prefs
	prefs.AutoUpdate = enabled
	if err := s.save(prefs); err != nil {
		return err
	}
	s.prefs = prefs
	return nil
}

// SetLaunchAtLogin chooses whether the app opens when the user logs in.
func (s *Service) SetLaunchAtLogin(enabled bool) error {
	autostart := application.Get().Autostart
	if enabled {
		return autostart.EnableWithOptions(application.AutostartOptions{Identifier: autostartID})
	}
	return autostart.Disable()
}

// save replaces the settings file in one step, so that a crash cannot leave
// half a file behind.
func (s *Service) save(prefs preferences) error {
	if s.path == "" {
		return errors.New("no config folder to save the settings in")
	}
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // Fails harmlessly after the rename.
	_, err = tmp.Write(append(data, '\n'))
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
