// Package update keeps the app up to date from its GitHub releases.
//
// A copy in the user's home folder (see install.sh) updates itself: the new
// version is downloaded in the background, or on request if automatic updates
// are off, and replaces the binary when the app quits or restarts. Any other
// copy belongs to a package manager, so the user is only told about the new
// version.
package update

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	repository = "kimak-lab/devices"

	// EventState is emitted when State changes.
	EventState = "update:state"

	firstCheck    = 10 * time.Second
	checkInterval = 6 * time.Hour
	// downloadTimeout covers a whole request, so it must allow slow connections.
	downloadTimeout = 15 * time.Minute
	// staleAfter is the age at which an abandoned download is removed.
	staleAfter = 24 * time.Hour
)

// apiBase overrides the GitHub API address. It can only be set at build time
// (-ldflags "-X devices/internal/update.apiBase=..."), to test updates locally.
var apiBase string

// What the service is doing, for State.Busy.
const (
	busyChecking    = "checking"
	busyDownloading = "downloading"
)

// Shown to the user when a check they asked for fails. The log has the cause.
var (
	errCheck    = errors.New("Could not check for updates. Check your internet connection and try again.")
	errDownload = errors.New("Could not download the update. Try again later.")
)

// State describes the newer version, if there is one, and the update checks.
type State struct {
	// Version is the newer version, or "" if the app is up to date.
	Version string `json:"version"`
	// Ready reports whether the version is downloaded and will be installed
	// when the app quits. If false, the user has to install it.
	Ready bool `json:"ready"`
	// URL is the release page.
	URL string `json:"url"`
	// Supported reports whether this build checks for updates at all.
	Supported bool `json:"supported"`
	// SelfManaged reports whether this copy can install updates itself. If
	// false, it belongs to a package manager.
	SelfManaged bool `json:"selfManaged"`
	// Busy is "checking", "downloading", or "" when idle.
	Busy string `json:"busy"`
	// CheckedAt is the Unix time of the last successful check, or 0.
	CheckedAt int64 `json:"checkedAt"`
}

// Service checks for updates in the background.
type Service struct {
	emit       func(name string, data any)
	version    string
	autoUpdate func() bool
	exe        string
	updater    *updater.Updater
	ctx        context.Context // Ends when the app quits. Nil if not supported.
	cancel     context.CancelFunc
	done       chan struct{}

	// work is held during a check or download, so that only one runs at a time.
	work sync.Mutex

	mu         sync.Mutex
	state      State
	restarting bool
}

// New returns a Service for the given running version. It publishes state
// changes through emit, and asks autoUpdate whether it may download a new
// version without a request from the user.
func New(emit func(name string, data any), version string, autoUpdate func() bool) *Service {
	return &Service{emit: emit, version: version, autoUpdate: autoUpdate}
}

func (s *Service) ServiceStartup(context.Context, application.ServiceOptions) error {
	if s.version == "dev" || runtime.GOOS != "linux" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		log.Printf("update: cannot locate the executable: %v", err)
		return nil
	}
	if err := s.init(application.Get().Updater, exe); err != nil {
		log.Printf("update: %v", err)
		return nil
	}
	if s.selfManaged() {
		removeStale(filepath.Dir(exe))
	}

	s.done = make(chan struct{})
	go s.loop(s.ctx)
	return nil
}

func (s *Service) init(u *updater.Updater, exe string) error {
	provider, err := github.New(github.Config{
		Repository:    repository,
		BaseURL:       apiBase,
		ChecksumAsset: "SHA256SUMS",
		AssetMatcher:  matchAsset,
		HTTPClient:    &http.Client{Timeout: downloadTimeout},
	})
	if err != nil {
		return err
	}
	s.updater, s.exe = u, exe
	if err := u.Init(updater.Config{
		CurrentVersion: s.version,
		Providers:      []updater.Provider{provider},
		Window:         updater.WindowNone,
	}); err != nil {
		return err
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.setState(func(st *State) {
		st.Supported = true
		st.SelfManaged = s.selfManaged()
	})
	return nil
}

func (s *Service) loop(ctx context.Context) {
	defer close(s.done)
	t := time.NewTimer(firstCheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := s.check(ctx, s.autoUpdate); err != nil && ctx.Err() == nil {
			log.Printf("update: %v", err)
		}
		t.Reset(checkInterval)
	}
}

// failure is an error with a separate message for the user.
type failure struct {
	message error
	cause   error
}

func (f failure) Error() string { return f.cause.Error() }

// check looks for a newer version. If this copy may update itself and download
// returns true, it also downloads that version. It does nothing if another
// check is running.
func (s *Service) check(ctx context.Context, download func() bool) error {
	if !s.work.TryLock() {
		return nil
	}
	defer s.work.Unlock()
	st := s.GetState()
	if st.Ready {
		return nil // Already waiting to be installed.
	}

	s.setState(func(st *State) { st.Busy = busyChecking })
	defer s.setState(func(st *State) { st.Busy = "" })

	rel, err := s.updater.Check(ctx)
	if err != nil {
		return failure{errCheck, err}
	}
	now := time.Now().Unix()
	if rel == nil {
		s.setState(func(st *State) { st.Version, st.URL, st.CheckedAt = "", "", now })
		return nil
	}
	url, _ := rel.Metadata["github.release.htmlURL"].(string)
	// Ask only now, because the user may change the setting during the check.
	install := st.SelfManaged && download()
	s.setState(func(st *State) {
		st.Version, st.URL, st.CheckedAt = rel.Version, url, now
		if install {
			st.Busy = busyDownloading
		}
	})
	if !install {
		return nil
	}
	// The updater installs releases without a checksum, so refuse them here.
	if rel.Verification == nil {
		return failure{errDownload, fmt.Errorf("release %s has no checksum for %s", rel.Version, rel.Artifact.Filename)}
	}
	if err := s.updater.DownloadAndInstall(ctx); err != nil {
		return failure{errDownload, err}
	}
	s.setState(func(st *State) { st.Ready = true })
	return nil
}

// setState changes the state and publishes it if it is different.
func (s *Service) setState(change func(*State)) {
	s.mu.Lock()
	old := s.state
	change(&s.state)
	st := s.state
	s.mu.Unlock()
	if st != old {
		s.emit(EventState, st)
	}
}

func (s *Service) ServiceShutdown() error {
	if s.cancel == nil {
		return nil
	}
	s.cancel()
	<-s.done
	// Wait for a check started by the user, and keep new ones from starting.
	s.work.Lock()
	if err := s.install(); err != nil {
		log.Printf("update: cannot install the new version: %v", err)
	}
	return nil
}

// install replaces the binary with the downloaded version, if there is one.
// Linux allows this while the app is still running.
func (s *Service) install() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// During a restart, the updater's helper process replaces the binary.
	if !s.state.Ready || s.restarting {
		return nil
	}
	staged := s.updater.DownloadedPath()
	if err := os.Chmod(staged, 0o755); err != nil {
		return err
	}
	if err := os.Rename(staged, s.exe); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Dir(staged))
}

// Version returns the running version, or "dev" for a build from source.
func (s *Service) Version() string {
	return s.version
}

// GetState returns the newer version, if one was found, and the update status.
func (s *Service) GetState() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Check looks for a newer version now, and downloads it if automatic updates are
// on.
func (s *Service) Check() error {
	return s.checkNow(s.autoUpdate)
}

// Download looks for the newest version and downloads it, even if automatic
// updates are off.
func (s *Service) Download() error {
	return s.checkNow(func() bool { return true })
}

func (s *Service) checkNow(download func() bool) error {
	if s.ctx == nil {
		return errors.New("this build does not check for updates")
	}
	err := s.check(s.ctx, download)
	if f, ok := errors.AsType[failure](err); ok {
		log.Printf("update: %v", err)
		return f.message
	}
	return err
}

// Restart quits the app and starts the downloaded version.
func (s *Service) Restart() error {
	s.mu.Lock()
	if !s.state.Ready {
		s.mu.Unlock()
		return errors.New("no update is ready to install")
	}
	if s.restarting {
		s.mu.Unlock()
		return nil
	}
	s.restarting = true
	s.mu.Unlock()

	err := s.updater.Restart(context.Background())
	if err != nil {
		s.mu.Lock()
		s.restarting = false
		s.mu.Unlock()
	}
	return err
}

// selfManaged reports whether this copy lives in the user's home folder, and so
// is not owned by a package manager.
func (s *Service) selfManaged() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	// The path of a running executable has its symlinks resolved.
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	rel, err := filepath.Rel(home, s.exe)
	return err == nil && filepath.IsLocal(rel)
}

// matchAsset selects the archive that holds only the binary.
func matchAsset(req updater.CheckRequest, assets []github.ReleaseAsset) int {
	name := fmt.Sprintf("devices-%s-%s.tar.gz", req.Platform, req.Arch)
	for i, a := range assets {
		if a.Name == name {
			return i
		}
	}
	return -1
}

// removeStale deletes downloads left next to the binary by a crash. Recent ones
// may belong to another running instance.
func removeStale(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "wails-update-") {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > staleAfter {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}
