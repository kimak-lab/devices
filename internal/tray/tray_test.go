package tray

import (
	"reflect"
	"testing"

	"devices/internal/audio"
	"devices/internal/bluetooth"
	"devices/internal/i18n"
	"devices/internal/update"
)

func TestItems(t *testing.T) {
	bs := bluetooth.State{
		Adapters: []bluetooth.Adapter{{Powered: true}},
		Devices: []bluetooth.Device{
			{Path: "/mouse", Name: "Mouse", Paired: true, Connected: true},
			{Path: "/headset", Name: "headset", Paired: true},
			{Path: "/new", Name: "Not paired"},
			{Path: "/blocked", Name: "Blocked", Paired: true, Blocked: true},
		},
	}
	as := audio.State{Sinks: []audio.Node{
		{Name: "hdmi", Description: "HDMI"},
		{Name: "speaker", Description: "Speakers", IsDefault: true},
	}}
	got := items(i18n.English, bs, as, update.State{Version: "1.1.0", Ready: true})
	want := []item{
		{kind: show, label: "Open Device Manager"},
		{kind: separator},
		{kind: header, label: "Bluetooth"},
		{device, "headset", "/headset", false},
		{device, "Mouse", "/mouse", true},
		{kind: separator},
		{kind: header, label: "Sound output"},
		{output, "HDMI", "hdmi", false},
		{output, "Speakers", "speaker", true},
		{kind: separator},
		{kind: restart, label: "Restart to update to 1.1.0"},
		{kind: quit, label: "Quit"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("items = %+v\nwant %+v", got, want)
	}
}

func TestItemsWithoutDevices(t *testing.T) {
	want := []item{{kind: show, label: "Open Device Manager"}, {kind: separator}, {kind: quit, label: "Quit"}}
	// With Bluetooth off, paired devices cannot be connected.
	off := bluetooth.State{
		Adapters: []bluetooth.Adapter{{}},
		Devices:  []bluetooth.Device{{Path: "/mouse", Name: "Mouse", Paired: true}},
	}
	for _, bs := range []bluetooth.State{{}, off} {
		// An update that is not downloaded cannot be installed by a restart.
		if got := items(i18n.English, bs, audio.State{}, update.State{Version: "1.1.0"}); !reflect.DeepEqual(got, want) {
			t.Errorf("items = %+v, want %+v", got, want)
		}
	}
}

func TestUpdateNeverBlocks(t *testing.T) {
	tr := New(nil, Actions{})
	for range 3 {
		tr.Update(audio.State{})
	}
	tr.Update("other")
	if len(tr.changed) != 1 {
		t.Errorf("%d pending refreshes, want 1", len(tr.changed))
	}
}
