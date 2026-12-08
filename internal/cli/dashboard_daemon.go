package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
	"github.com/Mickyj70/sky/internal/tracking"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
)

type daemonDashboardSnapshot struct {
	observations []*tracking.Observation
	remaining    int
	running      bool
	err          error
}

func attachDashboard(cmd *cobra.Command, dir string) error {
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	status, err := readDaemonStatus(ctx, dir)
	if err != nil {
		return &executionError{err}
	}
	if !status.Configured {
		return fmt.Errorf("daemon is not configured; run sky daemon configure --max-requests N")
	}
	store, err := storage.OpenDaemon(ctx, dir)
	if err != nil {
		return &executionError{err}
	}
	defer store.Close()
	targets, err := storage.Open(ctx, dir)
	if err != nil {
		return &executionError{err}
	}
	defer targets.Close()
	load := func() daemonDashboardSnapshot { return loadDaemonDashboard(ctx, dir, store, targets) }
	model := &dashboard{refresh: func() tea.Msg { return load() }}
	model.setDaemonSnapshot(load())
	_, err = dashboardProgram(cmd, model).Run()
	return dashboardTerminalError(cmd.Context(), err)
}

func loadDaemonDashboard(ctx context.Context, dir string, store *storage.DaemonStore, targets *storage.Store) daemonDashboardSnapshot {
	state, err := store.State(ctx)
	if err != nil {
		return daemonDashboardSnapshot{err: err}
	}
	saved, err := targets.List(ctx)
	if err != nil {
		return daemonDashboardSnapshot{err: err}
	}
	current := make(map[tracking.Target]bool, len(saved))
	for _, target := range saved {
		current[tracking.Target{Kind: provider.QueryKind(target.Kind), Identifier: target.Identifier}] = true
	}
	payloads, err := store.LatestObservations(ctx)
	if err != nil {
		return daemonDashboardSnapshot{err: err}
	}
	snapshot := daemonDashboardSnapshot{remaining: state.Remaining}
	for _, payload := range payloads {
		var observation tracking.Observation
		if err := json.Unmarshal(payload, &observation); err != nil {
			return daemonDashboardSnapshot{err: fmt.Errorf("decode daemon observation: %w", err)}
		}
		if current[observation.Target] {
			snapshot.observations = append(snapshot.observations, &observation)
		}
	}
	snapshot.running, snapshot.err = storage.DaemonRunning(ctx, dir)
	return snapshot
}

func (m *dashboard) setDaemonSnapshot(snapshot daemonDashboardSnapshot) {
	m.daemonError = snapshot.err
	if snapshot.err != nil {
		return
	}
	var selected tracking.Target
	if len(m.targets) > 0 {
		selected = m.targets[m.selected]
	}
	m.targets = m.targets[:0]
	m.latest = make(map[tracking.Target]*tracking.Observation, len(snapshot.observations))
	m.selected = 0
	for _, observation := range snapshot.observations {
		if observation.Target == selected {
			m.selected = len(m.targets)
		}
		m.targets = append(m.targets, observation.Target)
		m.latest[observation.Target] = observation
	}
	m.status.RequestsRemaining = snapshot.remaining
	m.daemonRunning = snapshot.running
}

func (m *dashboard) refreshDaemon() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return m.refresh() })
}
