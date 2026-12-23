package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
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

// serveRelease fakes the GitHub API with a signed v1.1.0 release.
func serveRelease(t *testing.T, sums func(name string, data []byte) string) {
	t.Helper()
	key := trustNewKey(t)
	serveSigned(t, sums, func(sums string) []byte { return sign(key, "v1.1.0", sums) })
}

// trustNewKey makes a new key the only one that may sign releases.
func trustNewKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := releaseKeys
	t.Cleanup(func() { releaseKeys = old })
	releaseKeys = encodeKey(t, pub)
	return key
}

func encodeKey(t *testing.T, pub ed25519.PublicKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func sign(key ed25519.PrivateKey, tag, sums string) []byte {
	return ed25519.Sign(key, []byte("devices "+tag+"\n"+sums))
}

// serveSigned is like serveRelease, with a custom signature. The release has none
// if signature returns nil.
func serveSigned(t *testing.T, sums func(name string, data []byte) string, signature func(sums string) []byte) {
	t.Helper()
	name := fmt.Sprintf("devices-%s-%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	data := archive(t)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	assets := []map[string]any{
		{"name": fmt.Sprintf("devices-%s-%s.deb", runtime.GOOS, runtime.GOARCH), "url": srv.URL + "/deb"},
		{"name": name, "url": srv.URL + "/tar", "size": len(data)},
		{"name": "SHA256SUMS", "url": srv.URL + "/sums"},
	}
	sig := signature(sums(name, data))
	if sig != nil {
		assets = append(assets, map[string]any{"name": "SHA256SUMS.sig", "url": srv.URL + "/sig"})
	}
	mux.HandleFunc("/sig", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(sig) })
	mux.HandleFunc("/repos/"+repository+"/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.1.0",
			"html_url": "https://example.com/v1.1.0",
			"assets":   assets,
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

func always() bool { return true }
func never() bool  { return false }

// newService returns a service for an old binary in a temporary home folder,
// with automatic updates on. The returned events start after the setup.
func newService(t *testing.T, version string) (*Service, *[]State) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	exe := filepath.Join(home, "devices")
	if err := os.WriteFile(exe, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	var events []State
	s := New(func(_ string, data any) { events = append(events, data.(State)) }, version, always)
	if err := s.init(updater.New(fakeHost{}), exe); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.cancel)
	events = nil
	return s, &events
}

// checkedNow verifies that the last check just succeeded, and returns the state
// without its time so that it can be compared.
func checkedNow(t *testing.T, st State) State {
	t.Helper()
	if age := time.Now().Unix() - st.CheckedAt; age < 0 || age > 60 {
		t.Errorf("CheckedAt = %d, want the current time", st.CheckedAt)
	}
	st.CheckedAt = 0
	return st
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
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	want := State{Version: "1.1.0", Ready: true, URL: "https://example.com/v1.1.0", Supported: true, SelfManaged: true}
	if got := checkedNow(t, s.GetState()); got != want {
		t.Fatalf("state = %+v, want %+v", got, want)
	}
	var busy []string
	for _, e := range *events {
		busy = append(busy, e.Busy)
	}
	if want := []string{"checking", "downloading", "downloading", ""}; !slices.Equal(busy, want) {
		t.Fatalf("busy = %q, want %q", busy, want)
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
	s, _ := newService(t, "1.1.0")
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	if got := checkedNow(t, s.GetState()); got != (State{Supported: true, SelfManaged: true}) {
		t.Fatalf("unexpected update: %+v", got)
	}
}

func TestRejectsBadChecksums(t *testing.T) {
	for name, sums := range map[string]func(string, []byte) string{
		"mismatch": func(name string, _ []byte) string { return goodSums(name, []byte("other")) },
		"missing":  func(string, []byte) string { return "" },
	} {
		t.Run(name, func(t *testing.T) {
			serveRelease(t, sums)
			s, _ := newService(t, "1.0.0")
			if err := s.Check(); err != errDownload {
				t.Fatalf("err = %v, want %v", err, errDownload)
			}
			if err := s.install(); err != nil {
				t.Fatal(err)
			}
			if got := content(t, s.exe); got != "old version" {
				t.Fatalf("binary = %q", got)
			}
			if st := s.GetState(); st.Ready || st.Busy != "" {
				t.Fatalf("state = %+v, want idle and not ready", st)
			}
		})
	}
}

// checkRejected verifies that the release is announced, but not installed.
func checkRejected(t *testing.T) {
	t.Helper()
	s, _ := newService(t, "1.0.0")
	if err := s.Check(); err != errDownload {
		t.Errorf("err = %v, want %v", err, errDownload)
	}
	if st := s.GetState(); st.Version != "1.1.0" || st.Ready || st.Busy != "" {
		t.Errorf("state = %+v, want 1.1.0, idle, and not ready", st)
	}
	if p := s.updater.DownloadedPath(); p != "" {
		t.Errorf("downloaded %s", p)
	}
}

func TestRejectsBadSignatures(t *testing.T) {
	_, stranger, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, signature := range map[string]func(key ed25519.PrivateKey, sums string) []byte{
		"unsigned":      func(ed25519.PrivateKey, string) []byte { return nil },
		"empty":         func(ed25519.PrivateKey, string) []byte { return []byte{} },
		"other key":     func(_ ed25519.PrivateKey, sums string) []byte { return sign(stranger, "v1.1.0", sums) },
		"other release": func(key ed25519.PrivateKey, sums string) []byte { return sign(key, "v1.0.0", sums) },
		"other content": func(key ed25519.PrivateKey, sums string) []byte { return sign(key, "v1.1.0", sums+"x") },
	} {
		t.Run(name, func(t *testing.T) {
			key := trustNewKey(t)
			serveSigned(t, goodSums, func(sums string) []byte { return signature(key, sums) })
			checkRejected(t)
		})
	}
}

// A build without keys must not accept anything.
func TestRejectsWithoutKeys(t *testing.T) {
	serveRelease(t, goodSums)
	releaseKeys = []byte("no keys yet")
	checkRejected(t)
}

func TestAcceptsAnyListedKey(t *testing.T) {
	old := trustNewKey(t)
	retired := releaseKeys
	current := trustNewKey(t)
	releaseKeys = append(append([]byte("Comment\n"), retired...), releaseKeys...)
	for name, key := range map[string]ed25519.PrivateKey{"first": old, "second": current} {
		serveSigned(t, goodSums, func(sums string) []byte { return sign(key, "v1.1.0", sums) })
		s, _ := newService(t, "1.0.0")
		if err := s.Check(); err != nil || !s.GetState().Ready {
			t.Errorf("%s key: err = %v, state = %+v", name, err, s.GetState())
		}
	}
}

func TestReleaseKeysAreValid(t *testing.T) {
	if _, err := parseKeys(releaseKeys); err != nil {
		t.Error(err)
	}
}

func TestPackagedCopyOnlyNotifies(t *testing.T) {
	serveRelease(t, goodSums)
	s, _ := newService(t, "1.0.0")
	t.Setenv("HOME", t.TempDir()) // The binary is now outside the home folder.
	s.setState(func(st *State) { st.SelfManaged = s.selfManaged() })
	// Not even a request may replace a file of the package manager.
	if err := s.Download(); err != nil {
		t.Fatal(err)
	}
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	if st := s.GetState(); st.Version != "1.1.0" || st.Ready || st.SelfManaged {
		t.Fatalf("state = %+v, want 1.1.0 and not ready", st)
	}
	if p := s.updater.DownloadedPath(); p != "" {
		t.Fatalf("downloaded %s for a packaged copy", p)
	}
}

func TestDownloadsOnRequest(t *testing.T) {
	serveRelease(t, goodSums)
	s, _ := newService(t, "1.0.0")
	s.autoUpdate = never
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	if st := s.GetState(); st.Version != "1.1.0" || st.Ready || st.Busy != "" {
		t.Fatalf("state = %+v, want 1.1.0, idle, and not ready", st)
	}
	if p := s.updater.DownloadedPath(); p != "" {
		t.Fatalf("downloaded %s without a request", p)
	}
	if err := s.Download(); err != nil {
		t.Fatal(err)
	}
	if st := s.GetState(); !st.Ready || st.Busy != "" {
		t.Fatalf("state = %+v, want idle and ready", st)
	}
	if err := s.install(); err != nil {
		t.Fatal(err)
	}
	if got := content(t, s.exe); got != newBinary {
		t.Fatalf("binary = %q, want %q", got, newBinary)
	}
}

func TestFailedCheck(t *testing.T) {
	apiBase = "http://127.0.0.1:0"
	t.Cleanup(func() { apiBase = "" })
	s, _ := newService(t, "1.0.0")
	if err := s.Check(); err != errCheck {
		t.Fatalf("err = %v, want %v", err, errCheck)
	}
	if st := s.GetState(); st.Busy != "" || st.CheckedAt != 0 {
		t.Fatalf("state = %+v, want idle and never checked", st)
	}
}

func TestOneCheckAtATime(t *testing.T) {
	serveRelease(t, goodSums)
	s, events := newService(t, "1.0.0")
	s.work.Lock()
	defer s.work.Unlock()
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	if len(*events) != 0 {
		t.Fatalf("a second check ran: %+v", *events)
	}
}

func TestUnsupportedBuild(t *testing.T) {
	s := New(func(string, any) {}, "dev", always)
	if err := s.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	if s.Check() == nil || s.Download() == nil {
		t.Error("a development build checked for updates")
	}
	if s.GetState().Supported {
		t.Error("a development build reports that it supports updates")
	}
	if err := s.ServiceShutdown(); err != nil {
		t.Fatal(err)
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
