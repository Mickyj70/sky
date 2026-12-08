package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

const (
	minReplaySpeed = 0.25
	maxReplaySpeed = 64.0
	replayTickRate = 100 * time.Millisecond
)

type replayPlayer struct {
	page       history.ReplayPage
	index      int
	panel      int
	speed      float64
	playing    bool
	generation int
	playhead   time.Time
	lastTick   time.Time
}

type replayTick struct {
	generation int
	at         time.Time
}

func playReplay(cmd *cobra.Command, page history.ReplayPage, speed float64) error {
	model := &replayPlayer{page: page, speed: speed}
	program := tea.NewProgram(model, tea.WithContext(cmd.Context()), tea.WithInput(cmd.InOrStdin()), tea.WithOutput(cmd.OutOrStdout()))
	_, err := program.Run()
	return terminalProgramError(cmd.Context(), err)
}

func (m *replayPlayer) Init() tea.Cmd { return nil }

func (m *replayPlayer) tick() tea.Cmd {
	generation := m.generation
	return tea.Tick(replayTickRate, func(at time.Time) tea.Msg { return replayTick{generation, at} })
}

func (m *replayPlayer) advance(now time.Time) {
	if now.Before(m.lastTick) {
		return
	}
	elapsed := now.Sub(m.lastTick)
	m.lastTick = now
	// Timer ticks are brief in normal use. Clamp after a machine sleeps to
	// keep conversion to a duration safe for arbitrary elapsed times.
	scaled := min(float64(elapsed)*m.speed, float64(time.Duration(1<<62)))
	m.playhead = m.playhead.Add(time.Duration(scaled))
	for m.index+1 < len(m.page.Frames) && !m.page.Frames[m.index+1].Observation.At.After(m.playhead) {
		m.index++
	}
	if m.index == len(m.page.Frames)-1 {
		m.playing = false
	}
}

func (m *replayPlayer) seek(index int, now time.Time) {
	m.index = max(0, min(index, len(m.page.Frames)-1))
	m.playhead = m.page.Frames[m.index].Observation.At
	m.lastTick = now
}

func (m *replayPlayer) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case replayTick:
		if m.playing && msg.generation == m.generation {
			m.advance(msg.at)
			if m.playing {
				return m, m.tick()
			}
		}
	case tea.KeyMsg:
		key := msg.String()
		if key == "q" || key == "esc" || key == "ctrl+c" {
			return m, tea.Quit
		}
		if len(m.page.Frames) == 0 {
			return m, nil
		}
		now := time.Now()
		switch key {
		case " ":
			m.generation++
			if m.playing {
				m.advance(now)
				m.playing = false
			} else if m.index+1 < len(m.page.Frames) {
				if m.playhead.IsZero() {
					m.seek(m.index, now)
				}
				m.lastTick = now
				m.playing = true
				return m, m.tick()
			}
		case "left", "h":
			m.seek(m.index-1, now)
		case "right", "l":
			m.seek(m.index+1, now)
		case "home":
			m.seek(0, now)
		case "end":
			m.seek(len(m.page.Frames)-1, now)
		case "+", "=":
			if m.playing {
				m.advance(now)
			}
			m.speed = min(maxReplaySpeed, m.speed*2)
		case "-":
			if m.playing {
				m.advance(now)
			}
			m.speed = max(minReplaySpeed, m.speed/2)
		case "tab":
			m.panel = (m.panel + 1) % 3
		}
		if m.index == len(m.page.Frames)-1 {
			m.playing = false
		}
	}
	return m, nil
}

func (m *replayPlayer) View() string {
	if len(m.page.Frames) == 0 {
		return "No locally recorded frames in this window.\nq quit\n"
	}
	var out strings.Builder
	frame := m.page.Frames[m.index]
	observation := frame.Observation
	playState := "Paused"
	if m.playing {
		playState = "Playing"
	}
	fmt.Fprintf(&out, "Sky replay · %s · frame %d/%d · %s at %gx\n", observation.Target.Identifier,
		m.index+1, len(m.page.Frames), playState, m.speed)
	fmt.Fprintf(&out, "Encounter %s · %s\n", observation.At.Format(time.RFC3339Nano), observation.State)
	if frame.GapBeforeSeconds != nil {
		fmt.Fprintf(&out, "Gap before this frame: %gs\n", *frame.GapBeforeSeconds)
	}
	source := history.SourceAttribution(observation.Result.Source)
	fmt.Fprintf(&out, "Source: %s (%s)\n", terminalText(source.Source), terminalText(source.License))
	switch m.panel {
	case 0:
		if observation.Result.SnapshotAt != nil {
			fmt.Fprintf(&out, "Provider snapshot: %s\n", observation.Result.SnapshotAt.Format(time.RFC3339Nano))
		}
		aircraft := replayAircraft(frame)
		if aircraft == nil {
			fmt.Fprintln(&out, "No unambiguous aircraft reading.")
		} else {
			fmt.Fprintf(&out, "Altitude: %s · Speed: %s kt · Track: %s°\n",
				replayAltitude(aircraft), terminalNumber(aircraft.Speed, 1), terminalNumber(aircraft.Track, 1))
			fmt.Fprintf(&out, "Latitude: %s · Longitude: %s\n",
				terminalNumber(aircraft.Latitude, 5), terminalNumber(aircraft.Longitude, 5))
		}
	case 1, 2:
		label := "Route · latitude, longitude"
		if m.panel == 2 {
			label = "Barometric altitude"
		}
		fmt.Fprintln(&out, label)
		for _, recent := range m.page.Frames[max(0, m.index-5) : m.index+1] {
			aircraft := replayAircraft(recent)
			value := "—"
			switch {
			case m.panel == 2:
				value = replayAltitude(aircraft)
			case aircraft != nil && aircraft.Latitude != nil && aircraft.Longitude != nil:
				value = terminalNumber(aircraft.Latitude, 5) + ", " + terminalNumber(aircraft.Longitude, 5)
			}
			gap := ""
			if recent.GapBeforeSeconds != nil {
				gap = " · gap"
			}
			fmt.Fprintf(&out, "  %s  %s · %s%s\n",
				recent.Observation.At.Format("15:04:05"), value, recent.Observation.State, gap)
		}
	}
	if m.index == len(m.page.Frames)-1 && m.page.NextOffset != nil {
		fmt.Fprintf(&out, "More recorded frames: run again with --offset %d.\n", *m.page.NextOffset)
	}
	fmt.Fprintln(&out, "\nSpace play/pause · ←/→ seek · +/- speed · Tab view · q quit")
	return out.String()
}

func replayAircraft(frame history.ReplayFrame) *provider.Aircraft {
	observation := frame.Observation
	var match *provider.Aircraft
	for i := range observation.Result.Aircraft {
		aircraft := &observation.Result.Aircraft[i]
		kind := storage.Kind(observation.Target.Kind)
		id := aircraft.Registration
		if kind == storage.Hex {
			id = aircraft.Hex
		}
		normalized, err := storage.Normalize(kind, id)
		if err != nil || normalized != observation.Target.Identifier {
			continue
		}
		if match != nil {
			return nil
		}
		match = aircraft
	}
	return match
}

func replayAltitude(aircraft *provider.Aircraft) string {
	if aircraft == nil {
		return "—"
	}
	if string(aircraft.Altitude) == `"ground"` {
		return "ground"
	}
	var feet *float64
	if json.Unmarshal(aircraft.Altitude, &feet) != nil || feet == nil {
		return "—"
	}
	return fmt.Sprintf("%g ft", *feet)
}
