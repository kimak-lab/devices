// Package update keeps the app up to date from its GitHub releases.
//
// A copy in the user's home folder (see install.sh) updates itself: the new
// version is downloaded in the background and replaces the binary when the app
// quits or restarts. Any other copy belongs to a package manager, so the user
// is only told about the new version.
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

	// EventState is emitted when a new version is found or ready to install.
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

// State describes the newer version, if there is one.
type State struct {
	// Version is the newer version, or "" if the app is up to date.
	Version string `json:"version"`
	// Ready reports whether the version is downloaded and will be installed
	// when the app quits. If false, the user has to install it.
	Ready bool `json:"ready"`
	// URL is the release page.
	URL string `json:"url"`
}

// Service checks for updates in the background.
type Service struct {
	emit    func(name string, data any)
	version string
	exe     string
	updater *updater.Updater
	cancel  context.CancelFunc
	done    chan struct{}

	mu         sync.Mutex
	state      State
	restarting bool
}

// New returns a Service for the given running version. It publishes state
// changes through emit.
func New(emit func(name string, data any), version string) *Service {
	return &Service{emit: emit, version: version}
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

	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.done = cancel, make(chan struct{})
	go s.loop(ctx)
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
	return u.Init(updater.Config{
		CurrentVersion: s.version,
		Providers:      []updater.Provider{provider},
		Window:         updater.WindowNone,
	})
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
		if err := s.check(ctx); err != nil && ctx.Err() == nil {
			log.Printf("update: %v", err)
		}
		t.Reset(checkInterval)
	}
}

// check looks for a newer version and, if this copy may update itself,
// downloads it.
func (s *Service) check(ctx context.Context) error {
	if s.GetState().Ready {
		return nil // Already waiting to be installed.
	}
	rel, err := s.updater.Check(ctx)
	if err != nil || rel == nil {
		return err
	}
	url, _ := rel.Metadata["github.release.htmlURL"].(string)
	st := State{Version: rel.Version, URL: url}
	if s.selfManaged() {
		// The updater installs releases without a checksum, so refuse them here.
		if rel.Verification == nil {
			return fmt.Errorf("release %s has no checksum for %s", rel.Version, rel.Artifact.Filename)
		}
		if err := s.updater.DownloadAndInstall(ctx); err != nil {
			return err
		}
		st.Ready = true
	}
	s.mu.Lock()
	s.state = st
	s.mu.Unlock()
	s.emit(EventState, st)
	return nil
}

func (s *Service) ServiceShutdown() error {
	if s.cancel == nil {
		return nil
	}
	s.cancel()
	<-s.done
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

// GetState returns the newer version, if one was found.
func (s *Service) GetState() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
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
