package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

type fakeHost struct{}

func (fakeHost) Emit(string, ...any) bool                              { return true }
func (fakeHost) OnEvent(string, func(any)) func()                      { return func() {} }
func (fakeHost) OpenWindow(updater.WindowOptions) updater.WindowHandle { return nil }
func (fakeHost) Quit()                                                 {}

const newBinary = "new version"

func archive(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "devices", Mode: 0o755, Size: int64(len(newBinary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(newBinary)); err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// serveRelease fakes the GitHub API with a v1.1.0 release.
func serveRelease(t *testing.T, sums func(name string, data []byte) string) {
	t.Helper()
	name := fmt.Sprintf("devices-%s-%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	data := archive(t)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/repos/"+repository+"/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.1.0",
			"html_url": "https://example.com/v1.1.0",
			"assets": []map[string]any{
				{"name": fmt.Sprintf("devices-%s-%s.deb", runtime.GOOS, runtime.GOARCH), "url": srv.URL + "/deb"},
				{"name": name, "url": srv.URL + "/tar", "size": len(data)},
				{"name": "SHA256SUMS", "url": srv.URL + "/sums"},
			},
		})
	})
	mux.HandleFunc("/tar", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(data) })
	mux.HandleFunc("/sums", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, sums(name, data)) })

	apiBase = srv.URL
	t.Cleanup(func() { apiBase = "" })
}

func goodSums(name string, data []byte) string {
	return fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)
}

// newService returns a service for an old binary in a temporary home folder.
func newService(t *testing.T, version string) (*Service, *[]State) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	exe := filepath.Join(home, "devices")
	if err := os.WriteFile(exe, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	var events []State
	s := New(func(_ string, data any) { events = append(events, data.(State)) }, version)
	if err := s.init(updater.New(fakeHost{}), exe); err != nil {
		t.Fatal(err)
	}
	return s, &events
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInstallsOnQuit(t *testing.T) {
	serveRelease(t, goodSums)
	s, events := newService(t, "1.0.0")
	if err := s.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := State{Version: "1.1.0", Ready: true, URL: "https://example.com/v1.1.0"}
	if len(*events) != 1 || (*events)[0] != want {
		t.Fatalf("events = %+v, want one %+v", *events, want)
	}
	if got := content(t, s.exe); got != "old version" {
		t.Fatalf("binary replaced before quitting: %q", got)
	}
	staging := filepath.Dir(s.updater.DownloadedPath())
	if err := s.install(); err != nil {
		t.Fatal(err)
	}
	if got := content(t, s.exe); got != newBinary {
		t.Fatalf("binary = %q, want %q", got, newBinary)
	}
	if info, _ := os.Stat(s.exe); info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v, want 0755", info.Mode())
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatalf("staging folder was not removed: %v", err)
	}
}

func TestUpToDate(t *testing.T) {
	serveRelease(t, goodSums)
	s, events := newService(t, "1.1.0")
	if err := s.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(*events) != 0 || s.GetState() != (State{}) {
		t.Fatalf("unexpected update: %+v", s.GetState())
	}
}

func TestRejectsBadChecksums(t *testing.T) {
	for name, sums := range map[string]func(string, []byte) string{
		"mismatch": func(name string, _ []byte) string { return goodSums(name, []byte("other")) },
		"missing":  func(string, []byte) string { return "" },
	} {
		t.Run(name, func(t *testing.T) {
			serveRelease(t, sums)
			s, events := newService(t, "1.0.0")
			if err := s.check(context.Background()); err == nil {
				t.Fatal("check succeeded, want an error")
			}
			if err := s.install(); err != nil {
				t.Fatal(err)
			}
			if got := content(t, s.exe); got != "old version" || len(*events) != 0 {
				t.Fatalf("binary = %q, events = %+v", got, *events)
			}
		})
	}
}

func TestPackagedCopyOnlyNotifies(t *testing.T) {
	serveRelease(t, goodSums)
	s, _ := newService(t, "1.0.0")
	t.Setenv("HOME", t.TempDir()) // The binary is now outside the home folder.
	if err := s.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := s.GetState(); st.Version != "1.1.0" || st.Ready {
		t.Fatalf("state = %+v, want 1.1.0 and not ready", st)
	}
	if p := s.updater.DownloadedPath(); p != "" {
		t.Fatalf("downloaded %s for a packaged copy", p)
	}
}

func TestRemoveStale(t *testing.T) {
	dir := t.TempDir()
	old, recent := filepath.Join(dir, "wails-update-1"), filepath.Join(dir, "wails-update-2")
	for _, d := range []string{old, recent} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-2 * staleAfter)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	removeStale(dir)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("old download was kept")
	}
	if _, err := os.Stat(recent); err != nil {
		t.Error("recent download was removed")
	}
}
