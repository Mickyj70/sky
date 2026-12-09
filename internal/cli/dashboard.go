package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
	"github.com/Mickyj70/sky/internal/tracking"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

type dashboard struct {
	targets       []tracking.Target
	latest        map[tracking.Target]*tracking.Observation
	live          bool
	selected      int
	status        watchEvent
	heading       lipgloss.Style
	refresh       tea.Cmd
	daemonRunning bool
	daemonError   error
}

type dashboardFailed struct{}

func dashboardCommand(asJSON *bool, source provider.Source, timeout *time.Duration, clock tracking.Clock) *cobra.Command {
	var dataDir string
	var attach bool
	cmd := watchRunCommand(asJSON, source, timeout, clock, func(ctx context.Context, cmd *cobra.Command) (*storage.Store, error) {
		return openWatchStore(ctx, cmd, dataDir)
	}, func(cmd *cobra.Command, args []string, run watchRunner) error {
		if *asJSON {
			return fmt.Errorf("dashboard requires terminal output")
		}
		if attach {
			if len(args) != 0 {
				return fmt.Errorf("--attach requires no capture file")
			}
			for _, name := range []string{"interval", "max-requests", "stale-after", "record", "history-retention", "timeout"} {
				if cmd.Flags().Changed(name) {
					return fmt.Errorf("--%s requires live mode", name)
				}
			}
			dir, err := watchDirectory(cmd, dataDir)
			if err != nil {
				return err
			}
			return attachDashboard(cmd, dir)
		}
		if len(args) == 0 {
			return runLiveDashboard(cmd, run)
		}
		for _, name := range []string{"data-dir", "interval", "max-requests", "stale-after", "record", "history-retention", "timeout"} {
			if cmd.Flags().Changed(name) {
				return fmt.Errorf("--%s requires live mode", name)
			}
		}
		file, err := os.Open(args[0])
		if err != nil {
			return &executionError{err}
		}
		defer file.Close()
		model, err := readDashboard(file)
		if err != nil {
			return &executionError{err}
		}
		_, err = dashboardProgram(cmd, model).Run()
		return terminalProgramError(cmd.Context(), err)
	})
	cmd.Use = "dashboard [watch.ndjson]"
	cmd.Short = "View live saved aircraft or inspect a watch capture"
	cmd.Args = cobra.MaximumNArgs(1)
	cmd.Example = "  sky dashboard --max-requests 10\n  sky dashboard watch.ndjson"
	cmd.Flags().StringVar(&dataDir, "data-dir", "", "Watchlist and daemon data directory")
	cmd.Flags().BoolVar(&attach, "attach", false, "Read the local daemon without making provider requests")
	return cmd
}

func dashboardProgram(cmd *cobra.Command, model *dashboard) *tea.Program {
	out := cmd.OutOrStdout()
	model.heading = lipgloss.NewRenderer(out).NewStyle().Bold(true)
	return terminalProgram(cmd, model)
}

func terminalProgram(cmd *cobra.Command, model tea.Model, options ...tea.ProgramOption) *tea.Program {
	input := cmd.InOrStdin()
	if file, ok := input.(term.File); runtime.GOOS == "windows" && ok && !term.IsTerminal(file.Fd()) {
		// Bubble Tea uses the Windows console reader for stdin file handles.
		// A redirected handle needs the generic stream reader.
		input = struct{ io.Reader }{input}
	}
	options = append(options, tea.WithContext(cmd.Context()), tea.WithInput(input), tea.WithOutput(cmd.OutOrStdout()))
	return tea.NewProgram(model, options...)
}

func runLiveDashboard(cmd *cobra.Command, run watchRunner) error {
	model := &dashboard{live: true, latest: make(map[tracking.Target]*tracking.Observation)}
	program := dashboardProgram(cmd, model)
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		err := run(ctx, func(event watchEvent) error {
			program.Send(event)
			return ctx.Err()
		})
		done <- err
		if err != nil && ctx.Err() == nil {
			program.Send(dashboardFailed{})
		}
	}()
	_, terminalErr := program.Run()
	cancel()
	watchErr := <-done
	if err := terminalProgramError(cmd.Context(), terminalErr); err != nil {
		return err
	}
	if errors.Is(watchErr, context.Canceled) {
		return nil
	}
	return watchErr
}

func terminalProgramError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return &executionError{ctx.Err()}
	}
	if err != nil {
		return &executionError{err}
	}
	return nil
}

func readDashboard(input io.Reader) (*dashboard, error) {
	model := &dashboard{latest: make(map[tracking.Target]*tracking.Observation)}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for line := 1; scanner.Scan(); line++ {
		var event watchEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return nil, fmt.Errorf("watch stream line %d: %w", line, err)
		}
		if err := model.apply(event); err != nil {
			return nil, fmt.Errorf("watch stream line %d: %w", line, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read watch stream: %w", err)
	}
	if model.status.Type == "" {
		return nil, fmt.Errorf("watch stream contains no recognized events")
	}
	model.selected = 0
	return model, nil
}

func (m *dashboard) apply(event watchEvent) error {
	switch event.Type {
	case "started":
		clear(m.latest)
		m.targets = m.targets[:0]
		m.selected = 0
	case "progress", "stopped":
	case "observation", "provider_error":
		if event.Observation == nil {
			return fmt.Errorf("missing observation")
		}
		target := event.Observation.Target
		if _, exists := m.latest[target]; !exists {
			index, _ := slices.BinarySearchFunc(m.targets, target, func(a, b tracking.Target) int {
				if order := strings.Compare(string(a.Kind), string(b.Kind)); order != 0 {
					return order
				}
				return strings.Compare(a.Identifier, b.Identifier)
			})
			if len(m.targets) > 0 && index <= m.selected {
				m.selected++
			}
			m.targets = slices.Insert(m.targets, index, target)
		}
		m.latest[target] = event.Observation
	default:
		return nil
	}
	m.status = event
	return nil
}

func (m *dashboard) Init() tea.Cmd {
	if m.refresh != nil {
		return m.refreshDaemon()
	}
	return nil
}

func (m *dashboard) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case daemonDashboardSnapshot:
		m.setDaemonSnapshot(msg)
		return m, m.refreshDaemon()
	case watchEvent:
		_ = m.apply(msg)
	case dashboardFailed:
		return m, tea.Quit
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			m.selected = max(0, m.selected-1)
		case "down", "j":
			m.selected = max(0, min(m.selected+1, len(m.targets)-1))
		}
	}
	return m, nil
}

func (m *dashboard) View() string {
	var view strings.Builder
	title := "Sky watch capture"
	if m.live {
		title = "Sky live tracking"
	}
	if m.refresh != nil {
		title = "Sky daemon"
	}
	fmt.Fprintln(&view, m.heading.Render(title))
	if m.refresh != nil {
		state := "stopped"
		if m.daemonRunning {
			state = "running"
		}
		if m.daemonError != nil {
			state = "unavailable"
			fmt.Fprintf(&view, "Daemon read failed: %s\n", dashboardText(m.daemonError.Error()))
		}
		fmt.Fprintf(&view, "Tracker %s · Remaining: %d", state, m.status.RequestsRemaining)
	} else {
		fmt.Fprintf(&view, "Requests used: %d · Remaining: %d", m.status.RequestsUsed, m.status.RequestsRemaining)
	}
	if m.status.Type == "stopped" {
		fmt.Fprintf(&view, " · Stopped: %s", dashboardText(m.status.Reason))
	}
	fmt.Fprintln(&view)
	if len(m.targets) == 0 {
		message := "\nNo observations yet."
		if !m.live && m.refresh == nil {
			message = "\nNo observations in this capture."
		}
		fmt.Fprintln(&view, message)
	} else {
		target := m.targets[m.selected]
		observation := m.latest[target]
		fmt.Fprintf(&view, "\nTarget %d/%d · %s %s · %s\n", m.selected+1, len(m.targets),
			dashboardText(string(target.Kind)), dashboardText(target.Identifier), dashboardText(string(observation.State)))
		fmt.Fprintf(&view, "Observed state at %s\n", observation.At.Format(time.RFC3339))
		if m.refresh != nil && !observation.At.IsZero() {
			fmt.Fprintf(&view, "Time since lookup: %s\n", max(0, time.Since(observation.At)).Round(time.Second))
		}
		if observation.PositionAgeSeconds != nil {
			fmt.Fprintf(&view, "Position age at lookup: %.1fs\n", *observation.PositionAgeSeconds)
		}
		if observation.Failure != nil {
			fmt.Fprintf(&view, "Provider error: %s\n", dashboardText(observation.Failure.Message))
		}
		if observation.Result != nil {
			result := observation.Result
			fmt.Fprintf(&view, "Source: %s\n", dashboardText(result.Source))
			if len(result.Aircraft) == 0 {
				fmt.Fprintln(&view, "No matching aircraft observed.")
			}
			for _, aircraft := range result.Aircraft {
				altitude := strings.Trim(string(aircraft.Altitude), `"`)
				switch altitude {
				case "", "null":
					altitude = "—"
				case "ground":
				default:
					altitude += " ft"
				}
				fmt.Fprintf(&view, "\n%s %s %s\n", dashboardText(aircraft.Hex), dashboardText(aircraft.Registration), dashboardText(aircraft.Callsign))
				fmt.Fprintf(&view, "Altitude: %s · Speed: %s kt · Track: %s°\n",
					dashboardText(altitude), terminalNumber(aircraft.Speed, 1), terminalNumber(aircraft.Track, 1))
				fmt.Fprintf(&view, "Latitude: %s · Longitude: %s\n",
					terminalNumber(aircraft.Latitude, 5), terminalNumber(aircraft.Longitude, 5))
			}
		}
	}
	fmt.Fprintln(&view, "\n↑/↓ select target · q quit")
	return view.String()
}

func dashboardText(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
}

func terminalNumber(value *float64, precision int) string {
	if value == nil {
		return "—"
	}
	return fmt.Sprintf("%.*f", precision, *value)
}
