package audio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fixture decodes output recorded from "pactl -f json list".
func fixture[T any](t *testing.T, name string) T {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestBuildState(t *testing.T) {
	info := jsonInfo{
		ServerName:    "PulseAudio (on PipeWire)",
		DefaultSink:   "alsa_output.pci.analog-stereo",
		DefaultSource: "alsa_input.pci.analog-stereo",
	}
	got := buildState(info, fixture[[]jsonNode](t, "sinks.json"), fixture[[]jsonNode](t, "sources.json"), fixture[[]jsonCard](t, "cards.json"))
	want := State{
		Available: true,
		Server:    "PulseAudio (on PipeWire)",
		Sinks: []Node{
			{
				Index: 58, Name: "alsa_output.pci.analog-stereo", Description: "Built-in Audio", State: "suspended",
				Volume: 56, IsDefault: true, Bus: "pci", Icon: "audio-card-analog", Card: "alsa_card.pci",
				ActivePort: "analog-output-speaker",
				Ports: []Port{
					{"analog-output-speaker", "Speakers", true},
					{"analog-output-headphones", "Headphones", false},
				},
			},
			{
				// Without a description, the name is shown.
				Index: 90, Name: "bluez_output.00_00_5E_00_53_01.1", Description: "bluez_output.00_00_5E_00_53_01.1",
				State: "running", Mute: true, Bus: "bluetooth", Card: "bluez_card.00_00_5E_00_53_01", Ports: []Port{},
			},
		},
		// The monitor of the output is left out.
		Sources: []Node{{
			Index: 59, Name: "alsa_input.pci.analog-stereo", Description: "Built-in Microphone", State: "idle",
			Volume: 100, IsDefault: true, Bus: "pci", Ports: []Port{},
		}},
		Cards: []Card{{
			Index: 47, Name: "bluez_card.00_00_5E_00_53_01", Description: "Headphones", Bus: "bluetooth",
			Address: "00:00:5E:00:53:01", ActiveProfile: "a2dp-sink",
			Profiles: []Profile{
				{"a2dp-sink", "High Fidelity Playback (A2DP Sink)", true, 1, 0, 40},
				{"headset-head-unit", "Headset Head Unit (HSP/HFP)", true, 1, 1, 10},
				{"off", "Off", true, 0, 0, 0},
			},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("state = %+v\nwant    %+v", got, want)
	}
}

func TestVolArg(t *testing.T) {
	for in, want := range map[int]string{-5: "0%", 0: "0%", 42: "42%", 150: "150%", 900: "150%"} {
		if got := volArg(in); got != want {
			t.Errorf("volArg(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestToStreams(t *testing.T) {
	got := toStreams(fixture[[]jsonStream](t, "sink-inputs.json"))
	want := []Stream{
		{Index: 12, App: "browser", Mute: true, Volume: 45, Paused: true, Sink: 90},
		{Index: 13, App: "game", Sink: 58},
		{Index: 3573, App: "Test Player", Title: "audiotest wave", Volume: 100, Sink: 58},
		{Index: 14, App: "Unknown app", Sink: 58},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("streams = %+v\nwant %+v", got, want)
	}
	if got := toStreams(nil); got == nil || len(got) != 0 {
		t.Errorf("streams of nil = %#v, want an empty list", got)
	}
}

func TestSubject(t *testing.T) {
	for line, want := range map[string]string{
		"Event 'change' on sink #52":       "sink",
		"Event 'new' on sink-input #3573":  "sink-input",
		"Event 'new' on source-output #12": "source-output",
		"Event 'change' on server #0":      "server",
		"":                                 "",
	} {
		if got := subject(line); got != want {
			t.Errorf("subject(%q) = %q, want %q", line, got, want)
		}
	}
}
