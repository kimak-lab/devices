package settings

import (
	"os"
	"path/filepath"
	"testing"

	"devices/internal/i18n"
)

// configDir points the service at an empty config folder.
func configDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return dir
}

func TestDefaults(t *testing.T) {
	configDir(t)
	if !New().AutoUpdate() {
		t.Error("automatic updates are off by default")
	}
}

func TestSavesAutoUpdate(t *testing.T) {
	dir := configDir(t)
	for _, want := range []bool{false, true} {
		s := New()
		if err := s.SetAutoUpdate(want); err != nil {
			t.Fatal(err)
		}
		if s.AutoUpdate() != want || New().AutoUpdate() != want {
			t.Errorf("AutoUpdate was not saved as %v", want)
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, "devices"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Errorf("unexpected files in the config folder: %v", entries)
	}
}

func TestDamagedFile(t *testing.T) {
	dir := configDir(t)
	path := filepath.Join(dir, "devices", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"", "{", `{"autoUpdate": "no"}`} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		s := New()
		if !s.AutoUpdate() {
			t.Errorf("%q: did not fall back to the defaults", content)
		}
		if err := s.SetAutoUpdate(false); err != nil {
			t.Errorf("%q: cannot replace the file: %v", content, err)
		}
	}
}

func TestFailedSaveKeepsTheOldValue(t *testing.T) {
	dir := configDir(t)
	// A file where the folder should be makes saving fail.
	if err := os.WriteFile(filepath.Join(dir, "devices"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s := New()
	if err := s.SetAutoUpdate(false); err == nil {
		t.Fatal("SetAutoUpdate succeeded, want an error")
	}
	if !s.AutoUpdate() {
		t.Error("the value changed although it was not saved")
	}
}

func TestOldFileKeepsNewDefaults(t *testing.T) {
	dir := configDir(t)
	path := filepath.Join(dir, "devices", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{`{"autoUpdate": false}`, `{"autoUpdate": false, "lowBattery": 900}`} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		s := New()
		alerts, low := s.BatteryAlerts()
		if s.AutoUpdate() || !s.CloseToTray() || !alerts || low != defaultLowBattery {
			t.Errorf("%s: preferences = %+v", content, s.current())
		}
	}
}

func TestSavesPreferences(t *testing.T) {
	configDir(t)
	s := New()
	for _, err := range []error{s.SetCloseToTray(false), s.SetBatteryAlerts(false), s.SetLowBattery(30)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetLowBattery(0); err == nil {
		t.Error("SetLowBattery(0) succeeded, want an error")
	}
	want := preferences{AutoUpdate: true, LowBattery: 30, Language: systemLanguage}
	if got := New().current(); got != want {
		t.Errorf("preferences = %+v, want %+v", got, want)
	}
}

func TestTrayHintIsShownOnce(t *testing.T) {
	configDir(t)
	if !New().TakeTrayHint() {
		t.Error("the first hint is missing")
	}
	if New().TakeTrayHint() {
		t.Error("the hint is shown again after a restart")
	}
}

func TestLanguage(t *testing.T) {
	configDir(t)
	t.Setenv("LC_ALL", "id_ID.UTF-8")
	s := New()
	if got := s.Locale(); got != i18n.Indonesian {
		t.Errorf("Locale = %q, want the language of the system", got)
	}
	calls := 0
	s.OnLanguageChange(func() { calls++ })
	if err := s.SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLanguage("xx"); err == nil {
		t.Error("SetLanguage(xx) succeeded, want an error")
	}
	if got := New().Locale(); got != i18n.English || calls != 1 {
		t.Errorf("Locale = %q after %d calls, want en after 1", got, calls)
	}
}
