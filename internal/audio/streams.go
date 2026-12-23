package audio

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// EventStreams is emitted when an app starts, stops, or changes a stream.
const EventStreams = "audio:streams"

// Stream is the sound that an app plays.
type Stream struct {
	Index int `json:"index"`
	// App is the name of the app, and Title what it plays, if known.
	App    string `json:"app"`
	Title  string `json:"title"`
	Mute   bool   `json:"mute"`
	Volume int    `json:"volume"` // Percent, as in Node.
	// Paused reports whether the app has stopped the stream for now.
	Paused bool `json:"paused"`
	// Sink is the Index of the output it plays on.
	Sink int `json:"sink"`
}

// StreamState is a snapshot of the streams of all apps.
type StreamState struct {
	Error   string   `json:"error"`
	Streams []Stream `json:"streams"`
}

type jsonStream struct {
	Index      int               `json:"index"`
	Sink       int               `json:"sink"`
	Corked     bool              `json:"corked"`
	Mute       bool              `json:"mute"`
	Volume     jsonVolume        `json:"volume"`
	Properties map[string]string `json:"properties"`
}

// GetStreams returns the sound that apps are playing.
func (s *Service) GetStreams() StreamState {
	var list []jsonStream
	if err := pactlJSON(&list, "list", "sink-inputs"); err != nil {
		return StreamState{Error: fmt.Sprintf("Failed to read the sound of apps: %v", err), Streams: []Stream{}}
	}
	return StreamState{Streams: toStreams(list)}
}

func toStreams(list []jsonStream) []Stream {
	out := make([]Stream, 0, len(list))
	for _, j := range list {
		title := j.Properties["media.name"]
		app := firstNonEmpty(j.Properties["application.name"], j.Properties["application.process.binary"], title, "Unknown app")
		if title == app {
			title = ""
		}
		out = append(out, Stream{
			Index: j.Index, App: app, Title: title, Mute: j.Mute, Volume: avgVolume(j.Volume), Paused: j.Corked, Sink: j.Sink,
		})
	}
	slices.SortFunc(out, func(a, b Stream) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.App), strings.ToLower(b.App)), cmp.Compare(a.Index, b.Index))
	})
	return out
}

func (s *Service) SetStreamVolume(index, percent int) error {
	return s.actOnStream("set-sink-input-volume", index, volArg(percent))
}

func (s *Service) SetStreamMute(index int, mute bool) error {
	return s.actOnStream("set-sink-input-mute", index, boolArg(mute))
}

// MoveStream plays a stream on the output with the given name.
func (s *Service) MoveStream(index int, sink string) error {
	return s.actOnStream("move-sink-input", index, sink)
}

func (s *Service) actOnStream(command string, index int, value string) error {
	// Also after an error, because the stream may have ended.
	defer s.streams.Trigger()
	return pactl(command, strconv.Itoa(index), value)
}
