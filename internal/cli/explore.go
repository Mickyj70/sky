package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/provider"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

type exploreScreen int

const (
	exploreStates exploreScreen = iota
	exploreAircraft
	exploreHistory
)

type exploreResult struct {
	id      int
	entries []regionAircraft
	err     error
}

type explorer struct {
	ctx                                                    context.Context
	source                                                 provider.Source
	timeout                                                time.Duration
	regions                                                []region
	dir, day                                               string
	now                                                    func() time.Time
	screen                                                 exploreScreen
	stateIndex, aircraftIndex, selected, height, requestID int
	loading                                                bool
	err                                                    error
	entries, recent                                        []regionAircraft
}

func exploreCommand(asJSON *bool, source provider.Source, timeout *time.Duration) *cobra.Command {
	var dir, day string
	cmd := &cobra.Command{Use: "explore", Short: "Browse Nigerian states, aircraft and recorded history", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if *asJSON || *timeout <= 0 {
				return fmt.Errorf("explore requires terminal output and a positive timeout")
			}
			if cmd.Flags().Changed("date") {
				if _, _, err := dayBounds(day, "Africa/Lagos", time.Now()); err != nil {
					return err
				}
			}
			path, err := watchDirectory(cmd, dir)
			if err != nil {
				return err
			}
			regions, err := nigeriaRegions()
			if err != nil {
				return &executionError{err}
			}
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			model := &explorer{ctx: ctx, source: source, timeout: *timeout, regions: regions, dir: path, day: day, now: time.Now, height: 24}
			_, err = terminalProgram(cmd, model, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
			return terminalProgramError(cmd.Context(), err)
		}}
	cmd.Flags().StringVar(&dir, "data-dir", "", "History data directory")
	cmd.Flags().StringVar(&day, "date", "", "Browse locally recorded aircraft on YYYY-MM-DD or today")
	return cmd
}

func (m *explorer) Init() tea.Cmd { return nil }

func (m *explorer) open() tea.Cmd {
	if m.loading {
		return nil
	}
	m.requestID++
	id := m.requestID
	r := m.regions[m.stateIndex]
	ctx, source, timeout, dir, day, now := m.ctx, m.source, m.timeout, m.dir, m.day, m.now()
	if m.screen == exploreStates {
		m.stateIndex = m.selected
		r = m.regions[m.stateIndex]
		m.screen, m.selected, m.loading, m.err = exploreAircraft, 0, true, nil
		return func() tea.Msg {
			if day != "" {
				page, err := localRegionDay(ctx, dir, r, day, now)
				return exploreResult{id, page.Aircraft, err}
			}
			if source == nil {
				return exploreResult{id: id, err: fmt.Errorf("no live provider configured")}
			}
			request, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			result, err := source.Lookup(request, r.liveQuery())
			var entries []regionAircraft
			if err == nil {
				for _, a := range result.Aircraft {
					if inRegion(r, a) {
						entries = append(entries, regionAircraft{a, result.RetrievedAt, result.Source})
					}
				}
			}
			return exploreResult{id, entries, err}
		}
	}
	if m.screen == exploreAircraft && len(m.entries) > 0 {
		m.aircraftIndex = m.selected
		tail := m.entries[m.selected].Aircraft
		m.screen, m.selected, m.loading, m.err = exploreHistory, 0, true, nil
		return func() tea.Msg {
			items, err := recentAircraft(ctx, dir, day, tail, now)
			return exploreResult{id, items, err}
		}
	}
	return nil
}

func recentAircraft(ctx context.Context, dir, day string, tail provider.Aircraft, now time.Time) ([]regionAircraft, error) {
	id := aircraftID(tail)
	if id == "" {
		return nil, nil
	}
	store, err := history.OpenReadOnly(ctx, dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer store.Close()
	since := now.Add(-7 * 24 * time.Hour)
	until := now
	if day != "" {
		since, until, err = dayBounds(day, "Africa/Lagos", now)
		if err != nil {
			return nil, err
		}
	}
	const limit = 25
	items := make([]regionAircraft, 0, limit)
	total := 0
	err = store.Scan(ctx, &since, &until, func(record history.Record) error {
		o := record.Observation
		for _, a := range o.Result.Aircraft {
			if (tail.Hex != "" && aircraftID(a) == id && a.Hex != "") ||
				(tail.Hex == "" && strings.EqualFold(a.Registration, tail.Registration)) {
				if day != "" && o.Result.Source == archiveSource && tail.Callsign != "" && !strings.EqualFold(a.Callsign, tail.Callsign) {
					continue
				}
				item := regionAircraft{a, o.At, o.Result.Source}
				if day != "" || len(items) < limit {
					items = append(items, item)
				} else {
					items[total%limit] = item
				}
				total++
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	recent := make([]regionAircraft, len(items))
	for i := range recent {
		recent[i] = items[(total-1-i)%len(items)]
	}
	return recent, nil
}

func (m *explorer) count() int {
	switch m.screen {
	case exploreStates:
		return len(m.regions)
	case exploreAircraft:
		return len(m.entries)
	default:
		return len(m.recent)
	}
}

func (m *explorer) move(delta int) {
	m.selected = max(0, min(m.selected+delta, m.count()-1))
}

func (m *explorer) back() {
	if m.screen == exploreStates {
		return
	}
	m.requestID++
	m.err, m.loading = nil, false
	if m.screen == exploreHistory {
		m.screen, m.selected = exploreAircraft, m.aircraftIndex
	} else {
		m.screen, m.selected = exploreStates, m.stateIndex
	}
}

func (m *explorer) rows() (int, int) {
	limit := max(1, m.height-6)
	first := max(0, m.selected-limit+1)
	return first, min(first+limit, m.count())
}

func (m *explorer) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
	case exploreResult:
		if msg.id == m.requestID {
			m.err, m.loading = msg.err, false
			if m.screen == exploreAircraft {
				m.entries = msg.entries
			} else if m.screen == exploreHistory {
				m.recent = msg.entries
			}
		}
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "esc", "left", "backspace":
			m.back()
		case "up", "k":
			m.move(-1)
		case "down", "j":
			m.move(1)
		case "enter", "right":
			return m, m.open()
		}
	case tea.MouseMsg:
		if msg.Button == tea.MouseButtonWheelUp {
			m.move(-1)
		}
		if msg.Button == tea.MouseButtonWheelDown {
			m.move(1)
		}
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && !m.loading && m.err == nil {
			first, end := m.rows()
			index := first + msg.Y - 3
			if msg.Y >= 3 && index < end {
				m.selected = index
				return m, m.open()
			}
		}
	}
	return m, nil
}

func (m *explorer) View() string {
	var out strings.Builder
	fmt.Fprintln(&out, "Sky · Nigeria")
	switch m.screen {
	case exploreStates:
		fmt.Fprintln(&out, "Choose a state or Abuja (FCT)")
	case exploreAircraft:
		fmt.Fprintf(&out, "%s · aircraft\n", m.regions[m.stateIndex].name)
	case exploreHistory:
		tail := m.entries[m.aircraftIndex]
		fmt.Fprintf(&out, "%s · %s · altitude %s · track %s°\n", aircraftLabel(tail.Aircraft), terminalText(tail.Source), replayAltitude(&tail.Aircraft), terminalNumber(tail.Track, 1))
	}
	mode := "Live state lookups · one provider request per selection"
	if m.day != "" {
		mode = "Local history · " + m.day + " · Africa/Lagos"
	}
	if m.screen == exploreHistory && m.day == "" {
		mode = "Local history · newest 25 observations from the past seven days"
	}
	fmt.Fprintln(&out, mode)
	switch {
	case m.loading:
		fmt.Fprintln(&out, "Loading…")
	case m.err != nil:
		fmt.Fprintf(&out, "Unable to load: %s\n", terminalText(m.err.Error()))
	case m.count() == 0:
		if m.screen == exploreHistory || m.day != "" {
			fmt.Fprintln(&out, "No saved observations in this view.")
		} else {
			fmt.Fprintln(&out, "The live feed returned no observed aircraft in this state.")
		}
	default:
		first, end := m.rows()
		for i := first; i < end; i++ {
			cursor := "  "
			if i == m.selected {
				cursor = "› "
			}
			switch m.screen {
			case exploreStates:
				fmt.Fprintf(&out, "%s%s\n", cursor, m.regions[i].name)
			case exploreAircraft:
				fmt.Fprintf(&out, "%s%s · %s\n", cursor, aircraftLabel(m.entries[i].Aircraft), replayAltitude(&m.entries[i].Aircraft))
			case exploreHistory:
				a := m.recent[i]
				fmt.Fprintf(&out, "%s%s · %s · %s, %s · %s\n", cursor, a.EncounterAt.Format("2006-01-02 15:04:05Z"), replayAltitude(&a.Aircraft), terminalNumber(a.Latitude, 4), terminalNumber(a.Longitude, 4), terminalText(a.Source))
			}
		}
	}
	fmt.Fprintln(&out, "\n↑/↓ or wheel browse · Enter or click open · Esc back · q quit")
	return out.String()
}

func aircraftLabel(a provider.Aircraft) string {
	label := strings.TrimSpace(strings.Join([]string{a.Registration, a.Callsign, a.Hex}, " "))
	if label == "" {
		return "Unidentified aircraft"
	}
	return terminalText(label)
}
