// Package settings stores the user's preferences and controls whether the app
// opens at login.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"

	"devices/internal/i18n"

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
	// CloseToTray reports whether closing the window keeps the app running in
	// the system tray.
	CloseToTray bool `json:"closeToTray"`
	// BatteryAlerts reports whether to notify about devices with a low battery.
	BatteryAlerts bool `json:"batteryAlerts"`
	// LowBattery is the level, in percent, at which a battery counts as low.
	LowBattery int `json:"lowBattery"`
	// Language is the chosen language: "system", "en", or "id".
	Language string `json:"language"`
	// Locale is the language in use, which is never "system".
	Locale i18n.Language `json:"locale"`
}

// systemLanguage follows the language of the desktop.
const systemLanguage = "system"

const (
	defaultLowBattery = 15
	minLowBattery     = 5
	maxLowBattery     = 50
)

// HiddenFlag is the argument that opens the app in the tray at login.
const HiddenFlag = "--hidden"

// preferences is the content of the settings file. LaunchAtLogin is not in it:
// the autostart entry itself is the only record of that.
type preferences struct {
	AutoUpdate    bool   `json:"autoUpdate"`
	CloseToTray   bool   `json:"closeToTray"`
	BatteryAlerts bool   `json:"batteryAlerts"`
	LowBattery    int    `json:"lowBattery"`
	Language      string `json:"language"`
	// TrayHintShown reports whether the user was told that the app keeps
	// running after its window is closed.
	TrayHintShown bool `json:"trayHintShown"`
}

// Service exposes the settings to the frontend.
type Service struct {
	path string // "" if the user has no config folder.

	mu              sync.Mutex
	prefs           preferences
	languageChanged func() // May be nil.
}

// New returns a Service with the saved preferences, or the defaults if there
// are none.
func New() *Service {
	s := &Service{prefs: preferences{
		AutoUpdate:    true,
		CloseToTray:   true,
		BatteryAlerts: true,
		LowBattery:    defaultLowBattery,
		Language:      systemLanguage,
	}}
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
	if !validLowBattery(prefs.LowBattery) {
		prefs.LowBattery = defaultLowBattery
	}
	if !validLanguage(prefs.Language) {
		prefs.Language = systemLanguage
	}
	s.prefs = prefs
	return s
}

func validLowBattery(percent int) bool {
	return percent >= minLowBattery && percent <= maxLowBattery
}

func validLanguage(language string) bool {
	return language == systemLanguage || i18n.Supported(i18n.Language(language))
}

// GetState returns the current settings.
func (s *Service) GetState() State {
	login, err := application.Get().Autostart.IsEnabled()
	if err != nil {
		log.Printf("settings: %v", err)
	}
	prefs := s.current()
	return State{
		AutoUpdate:    prefs.AutoUpdate,
		LaunchAtLogin: login,
		CloseToTray:   prefs.CloseToTray,
		BatteryAlerts: prefs.BatteryAlerts,
		LowBattery:    prefs.LowBattery,
		Language:      prefs.Language,
		Locale:        s.Locale(),
	}
}

func (s *Service) current() preferences {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prefs
}

// change saves modified preferences. If that fails, the old ones stay in use.
func (s *Service) change(modify func(*preferences)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prefs := s.prefs
	modify(&prefs)
	if err := s.save(prefs); err != nil {
		return err
	}
	s.prefs = prefs
	return nil
}

// AutoUpdate reports whether new versions are downloaded without asking.
//
//wails:ignore
func (s *Service) AutoUpdate() bool { return s.current().AutoUpdate }

// CloseToTray reports whether closing the window keeps the app running.
//
//wails:ignore
func (s *Service) CloseToTray() bool { return s.current().CloseToTray }

// BatteryAlerts reports whether to notify about low batteries, and at which
// level in percent.
//
//wails:ignore
func (s *Service) BatteryAlerts() (enabled bool, lowBattery int) {
	prefs := s.current()
	return prefs.BatteryAlerts, prefs.LowBattery
}

// Locale returns the language to show text in.
//
//wails:ignore
func (s *Service) Locale() i18n.Language {
	if l := s.current().Language; l != systemLanguage {
		return i18n.Language(l)
	}
	return i18n.System()
}

// OnLanguageChange sets a function to call after another language is chosen.
//
//wails:ignore
func (s *Service) OnLanguageChange(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.languageChanged = f
}

// TakeTrayHint reports whether the user still has to be told that the app keeps
// running in the tray. It returns true only once.
//
//wails:ignore
func (s *Service) TakeTrayHint() bool {
	if s.current().TrayHintShown {
		return false
	}
	if err := s.change(func(p *preferences) { p.TrayHintShown = true }); err != nil {
		log.Printf("settings: %v", err)
	}
	return true
}

// SetAutoUpdate chooses whether new versions are downloaded without asking.
func (s *Service) SetAutoUpdate(enabled bool) error {
	return s.change(func(p *preferences) { p.AutoUpdate = enabled })
}

// SetCloseToTray chooses whether closing the window keeps the app running in the
// system tray.
func (s *Service) SetCloseToTray(enabled bool) error {
	return s.change(func(p *preferences) { p.CloseToTray = enabled })
}

// SetBatteryAlerts chooses whether to notify about devices with a low battery.
func (s *Service) SetBatteryAlerts(enabled bool) error {
	return s.change(func(p *preferences) { p.BatteryAlerts = enabled })
}

// SetLowBattery sets the level, in percent, at which a battery counts as low.
func (s *Service) SetLowBattery(percent int) error {
	if !validLowBattery(percent) {
		return fmt.Errorf("the level must be between %d%% and %d%%", minLowBattery, maxLowBattery)
	}
	return s.change(func(p *preferences) { p.LowBattery = percent })
}

// SetLanguage chooses the language: "system", "en", or "id".
func (s *Service) SetLanguage(language string) error {
	if !validLanguage(language) {
		return fmt.Errorf("unknown language %q", language)
	}
	if err := s.change(func(p *preferences) { p.Language = language }); err != nil {
		return err
	}
	s.mu.Lock()
	changed := s.languageChanged
	s.mu.Unlock()
	if changed != nil {
		changed()
	}
	return nil
}

// SetLaunchAtLogin chooses whether the app opens when the user logs in. It then
// starts in the tray, if closing the window would leave it there as well.
func (s *Service) SetLaunchAtLogin(enabled bool) error {
	autostart := application.Get().Autostart
	if enabled {
		return autostart.EnableWithOptions(application.AutostartOptions{
			Identifier: autostartID,
			Arguments:  []string{HiddenFlag},
		})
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
