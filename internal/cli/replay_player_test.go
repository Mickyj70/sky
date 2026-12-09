package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/tracking"
	tea "github.com/charmbracelet/bubbletea"
)

func TestReplayPlayerPlaybackControlsAndViews(t *testing.T) {
	start := time.Unix(1000, 0).UTC()
	latitude, longitude, gap := 0.0, -0.45, 60.0
	frames := make([]history.ReplayFrame, 3)
	for i, offset := range []time.Duration{0, time.Second, 61 * time.Second} {
		frames[i].Observation = tracking.Observation{
			Target: tracking.Target{Kind: provider.ByRegistration, Identifier: "G-TEST"},
			At:     start.Add(offset), State: tracking.Observed,
			Result: &provider.Result{Source: "adsb.lol", Aircraft: []provider.Aircraft{{
				Registration: "G-TEST", Latitude: &latitude, Longitude: &longitude, Altitude: json.RawMessage("12000"),
			}}},
		}
	}
	frames[2].GapBeforeSeconds = &gap
	m := &replayPlayer{page: history.ReplayPage{Frames: frames}, speed: 1}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'+'}})
	if m.speed != 2 {
		t.Fatalf("speed: %g", m.speed)
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd == nil || !m.playing {
		t.Fatal("play did not schedule a tick")
	}
	m.Update(replayTick{m.generation, m.lastTick.Add(500 * time.Millisecond)})
	if m.index != 1 {
		t.Fatalf("2x playback at 500ms showed frame %d", m.index)
	}
	generation := m.generation
	m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m.Update(replayTick{generation, m.lastTick.Add(time.Minute)})
	if m.playing || m.index != 1 {
		t.Fatal("an outstanding tick advanced playback after pause")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if view := m.View(); !strings.Contains(view, "Gap before this frame: 60s") || !strings.Contains(view, "0.00000, -0.45000") {
		t.Fatalf("route view lost the coordinates or gap: %s", view)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if view := m.View(); !strings.Contains(view, "Barometric altitude") || !strings.Contains(view, "12000 ft") {
		t.Fatalf("altitude view lost the readings: %s", view)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyHome})
	if m.index != 0 || !m.playhead.Equal(start) {
		t.Fatalf("home did not seek to first frame: %d, %v", m.index, m.playhead)
	}
}
