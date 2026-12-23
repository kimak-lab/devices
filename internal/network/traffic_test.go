package network

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadTraffic(t *testing.T) {
	dir := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("wlan0/device/uevent", "")
	write("wlan0/statistics/rx_bytes", "5000000000\n")
	write("wlan0/statistics/tx_bytes", "1200\n")
	// Virtual: no device.
	write("lo/statistics/rx_bytes", "10\n")
	write("lo/statistics/tx_bytes", "10\n")
	// Going away: no counters.
	write("eth0/device/uevent", "")

	want := []Traffic{{Interface: "wlan0", RxBytes: 5000000000, TxBytes: 1200}}
	if got := readTraffic(dir); !reflect.DeepEqual(got, want) {
		t.Errorf("readTraffic() = %+v, want %+v", got, want)
	}
	if got := readTraffic(filepath.Join(dir, "missing")); got == nil || len(got) != 0 {
		t.Errorf("readTraffic(missing) = %#v, want an empty slice", got)
	}
}
