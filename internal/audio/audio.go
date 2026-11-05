// Package audio membaca dan mengatur perangkat audio PipeWire/PulseAudio
// melalui pactl (antarmuka pipewire-pulse).
package audio

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"devices/internal/debounce"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	// EventState dikirim setiap kali sink/source/card berubah.
	EventState = "audio:state"
	maxVolume  = 150
)

type Port struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Available   bool   `json:"available"`
}

// Node adalah sink (output) atau source (input).
type Node struct {
	Index       int    `json:"index"`
	Name        string `json:"name"`
	Description string `json:"description"`
	State       string `json:"state"`
	Mute        bool   `json:"mute"`
	// Volume rata-rata semua kanal, dalam persen.
	Volume     int    `json:"volume"`
	IsDefault  bool   `json:"isDefault"`
	Bus        string `json:"bus"`
	Icon       string `json:"icon"`
	Card       string `json:"card"`
	ActivePort string `json:"activePort"`
	Ports      []Port `json:"ports"`
}

type Profile struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Available   bool   `json:"available"`
	Sinks       int    `json:"sinks"`
	Sources     int    `json:"sources"`
	Priority    int    `json:"priority"`
}

type Card struct {
	Index       int    `json:"index"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Bus         string `json:"bus"`
	// Alamat MAC perangkat Bluetooth pemilik card; kosong untuk card lain.
	Address       string    `json:"address"`
	ActiveProfile string    `json:"activeProfile"`
	Profiles      []Profile `json:"profiles"`
}

type State struct {
	Available bool   `json:"available"`
	Error     string `json:"error"`
	Server    string `json:"server"`
	Sinks     []Node `json:"sinks"`
	Sources   []Node `json:"sources"`
	Cards     []Card `json:"cards"`
}

type Service struct {
	emit    func(name string, data any)
	refresh *debounce.Debouncer
	ctx     context.Context
	cancel  context.CancelFunc
}

func New(emit func(name string, data any)) *Service {
	s := &Service{emit: emit}
	s.refresh = debounce.New(150*time.Millisecond, func() { s.emit(EventState, s.GetState()) })
	return s
}

func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.ctx, s.cancel = context.WithCancel(context.Background())
	go s.subscribe()
	return nil
}

func (s *Service) ServiceShutdown() error {
	if s.cancel != nil {
		s.cancel()
	}
	s.refresh.Stop()
	return nil
}

// subscribe menjalankan "pactl subscribe" dan memicu refresh pada setiap
// perubahan sink/source/card/server. Dijalankan ulang jika prosesnya berhenti
// (mis. PipeWire di-restart).
func (s *Service) subscribe() {
	backoff := time.Second
	for s.ctx.Err() == nil {
		cmd := exec.CommandContext(s.ctx, "pactl", "subscribe")
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err != nil {
			log.Printf("audio: pactl subscribe gagal: %v", err)
		} else {
			started := time.Now()
			sc := bufio.NewScanner(out)
			for sc.Scan() {
				line := sc.Text()
				// Contoh: "Event 'change' on sink #52". sink-input/source-output
				// (stream aplikasi) sangat sering berubah dan tidak relevan.
				if strings.Contains(line, "sink-input") || strings.Contains(line, "source-output") {
					continue
				}
				if strings.Contains(line, " sink ") || strings.Contains(line, " source ") ||
					strings.Contains(line, " card ") || strings.Contains(line, " server") {
					s.refresh.Trigger()
				}
			}
			if err := sc.Err(); err != nil {
				log.Printf("audio: membaca pactl subscribe: %v", err)
			}
			_ = cmd.Wait()
			if time.Since(started) > 30*time.Second {
				backoff = time.Second
			}
			// Server mungkin baru restart; segarkan state.
			s.refresh.Trigger()
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

// ---- format JSON pactl ----

type jsonVolume map[string]struct {
	Value        int    `json:"value"`
	ValuePercent string `json:"value_percent"`
}

type jsonNode struct {
	Index       int               `json:"index"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	State       string            `json:"state"`
	Mute        bool              `json:"mute"`
	Volume      jsonVolume        `json:"volume"`
	ActivePort  string            `json:"active_port"`
	Properties  map[string]string `json:"properties"`
	Ports       []struct {
		Name         string `json:"name"`
		Description  string `json:"description"`
		Availability string `json:"availability"`
	} `json:"ports"`
}

type jsonCard struct {
	Index         int               `json:"index"`
	Name          string            `json:"name"`
	ActiveProfile string            `json:"active_profile"`
	Properties    map[string]string `json:"properties"`
	Profiles      map[string]struct {
		Description string `json:"description"`
		Sinks       int    `json:"sinks"`
		Sources     int    `json:"sources"`
		Priority    int    `json:"priority"`
		Available   bool   `json:"available"`
	} `json:"profiles"`
}

type jsonInfo struct {
	ServerName    string `json:"server_name"`
	DefaultSink   string `json:"default_sink_name"`
	DefaultSource string `json:"default_source_name"`
}

func pactlJSON(v any, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pactl", append([]string{"-f", "json"}, args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	return json.Unmarshal(out, v)
}

func pactl(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pactl", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

// GetState mengembalikan output, input, dan card audio saat ini.
func (s *Service) GetState() State {
	st := State{Sinks: []Node{}, Sources: []Node{}, Cards: []Card{}}
	if _, err := exec.LookPath("pactl"); err != nil {
		st.Error = "pactl tidak ditemukan. Pasang paket pulseaudio-utils."
		return st
	}
	var info jsonInfo
	if err := pactlJSON(&info, "info"); err != nil {
		st.Error = "Tidak bisa terhubung ke server audio (PipeWire/PulseAudio)."
		return st
	}
	st.Available = true
	st.Server = info.ServerName

	var sinks, sources []jsonNode
	var cards []jsonCard
	if err := pactlJSON(&sinks, "list", "sinks"); err != nil {
		st.Error = fmt.Sprintf("Gagal membaca output audio: %v", err)
	}
	if err := pactlJSON(&sources, "list", "sources"); err != nil {
		st.Error = fmt.Sprintf("Gagal membaca input audio: %v", err)
	}
	if err := pactlJSON(&cards, "list", "cards"); err != nil {
		st.Error = fmt.Sprintf("Gagal membaca kartu audio: %v", err)
	}

	for _, n := range sinks {
		st.Sinks = append(st.Sinks, toNode(n, info.DefaultSink))
	}
	for _, n := range sources {
		if n.Properties["device.class"] == "monitor" {
			continue // monitor dari sink, bukan mikrofon
		}
		st.Sources = append(st.Sources, toNode(n, info.DefaultSource))
	}
	for _, c := range cards {
		card := Card{
			Index:         c.Index,
			Name:          c.Name,
			Description:   firstNonEmpty(c.Properties["device.description"], c.Name),
			Bus:           c.Properties["device.bus"],
			Address:       c.Properties["api.bluez5.address"],
			ActiveProfile: c.ActiveProfile,
			Profiles:      []Profile{},
		}
		for name, p := range c.Profiles {
			card.Profiles = append(card.Profiles, Profile{
				Name: name, Description: p.Description, Available: p.Available,
				Sinks: p.Sinks, Sources: p.Sources, Priority: p.Priority,
			})
		}
		sort.Slice(card.Profiles, func(i, j int) bool {
			return card.Profiles[i].Priority > card.Profiles[j].Priority
		})
		st.Cards = append(st.Cards, card)
	}
	return st
}

func toNode(n jsonNode, defaultName string) Node {
	node := Node{
		Index:       n.Index,
		Name:        n.Name,
		Description: firstNonEmpty(n.Description, n.Name),
		State:       strings.ToLower(n.State),
		Mute:        n.Mute,
		Volume:      avgVolume(n.Volume),
		IsDefault:   n.Name == defaultName,
		Bus:         n.Properties["device.bus"],
		Icon:        n.Properties["device.icon_name"],
		Card:        n.Properties["device.name"],
		ActivePort:  n.ActivePort,
		Ports:       []Port{},
	}
	for _, p := range n.Ports {
		node.Ports = append(node.Ports, Port{
			Name: p.Name, Description: p.Description,
			Available: p.Availability != "not available",
		})
	}
	return node
}

func avgVolume(v jsonVolume) int {
	if len(v) == 0 {
		return 0
	}
	total := 0
	for _, ch := range v {
		n, _ := strconv.Atoi(strings.TrimSuffix(ch.ValuePercent, "%"))
		total += n
	}
	return total / len(v)
}

// ---- aksi ----

func (s *Service) SetDefaultSink(name string) error   { return s.act("set-default-sink", name) }
func (s *Service) SetDefaultSource(name string) error { return s.act("set-default-source", name) }

func (s *Service) SetSinkVolume(name string, percent int) error {
	return s.act("set-sink-volume", name, volArg(percent))
}

func (s *Service) SetSourceVolume(name string, percent int) error {
	return s.act("set-source-volume", name, volArg(percent))
}

func (s *Service) SetSinkMute(name string, mute bool) error {
	return s.act("set-sink-mute", name, boolArg(mute))
}

func (s *Service) SetSourceMute(name string, mute bool) error {
	return s.act("set-source-mute", name, boolArg(mute))
}

func (s *Service) SetSinkPort(name, port string) error { return s.act("set-sink-port", name, port) }

func (s *Service) SetSourcePort(name, port string) error {
	return s.act("set-source-port", name, port)
}

// SetCardProfile mengganti profil card, mis. A2DP (kualitas tinggi) ↔ HFP (dengan mikrofon).
func (s *Service) SetCardProfile(card, profile string) error {
	return s.act("set-card-profile", card, profile)
}

func (s *Service) act(args ...string) error {
	if err := pactl(args...); err != nil {
		return err
	}
	s.refresh.Trigger()
	return nil
}

func volArg(percent int) string {
	return strconv.Itoa(max(0, min(maxVolume, percent))) + "%"
}

func boolArg(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
