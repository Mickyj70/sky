package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
	"github.com/Mickyj70/sky/internal/tracking"
	"github.com/spf13/cobra"
)

type daemonStatus struct {
	Configured bool       `json:"configured"`
	Running    bool       `json:"running"`
	Interval   string     `json:"interval,omitempty"`
	Remaining  int        `json:"requests_remaining"`
	NextPoll   *time.Time `json:"next_poll,omitempty"`
	RetryAt    *time.Time `json:"retry_at,omitempty"`
}

func daemonCommand(asJSON *bool, source provider.Source, timeout *time.Duration, clock tracking.Clock) *cobra.Command {
	var dataDir string
	root := &cobra.Command{Use: "daemon", Short: "Manage persistent background tracking"}
	root.PersistentFlags().StringVar(&dataDir, "data-dir", "", "Daemon and watchlist data directory")
	resolve := func(cmd *cobra.Command) (string, error) { return watchDirectory(cmd, dataDir) }

	var interval time.Duration
	var allowance int
	configure := &cobra.Command{Use: "configure", Short: "Set an explicit request allowance while the tracker is stopped", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
			if interval <= 0 || allowance <= 0 {
				return fmt.Errorf("interval and max-requests must be positive")
			}
			dir, err := resolve(cmd)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			unlock, err := storage.LockDaemon(ctx, dir)
			if err != nil {
				return &executionError{err}
			}
			defer func() {
				if releaseErr := unlock(); releaseErr != nil {
					err = &executionError{errors.Join(err, releaseErr)}
				}
			}()
			store, err := storage.OpenDaemon(ctx, dir)
			if err != nil {
				return &executionError{err}
			}
			defer store.Close()
			if err := store.Configure(ctx, interval, allowance); err != nil {
				return &executionError{err}
			}
			return writeDaemonStatus(cmd, *asJSON, daemonStatus{Configured: true, Interval: interval.String(), Remaining: allowance})
		}}
	configure.Flags().DurationVar(&interval, "interval", 5*time.Minute, "Minimum time between polling cycles")
	configure.Flags().IntVar(&allowance, "max-requests", 0, "Request allowance across restarts")
	_ = configure.MarkFlagRequired("max-requests")

	status := &cobra.Command{Use: "status", Short: "Show local tracker state and remaining requests", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := resolve(cmd)
			if err != nil {
				return err
			}
			snapshot, err := readDaemonStatus(cmd.Context(), dir)
			if err != nil {
				return &executionError{err}
			}
			return writeDaemonStatus(cmd, *asJSON, snapshot)
		}}

	var runRecord bool
	run := &cobra.Command{Use: "run", Short: "Run the tracker in the foreground under a supervisor or terminal", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if *timeout <= 0 {
				return fmt.Errorf("timeout must be positive")
			}
			dir, err := resolve(cmd)
			if err != nil {
				return err
			}
			if source == nil {
				return &executionError{fmt.Errorf("daemon requires a provider")}
			}
			ctx := cmd.Context()
			state, err := storage.OpenDaemon(ctx, dir)
			if err != nil {
				return &executionError{err}
			}
			defer state.Close()
			var archive *history.Store
			if runRecord {
				archive, err = history.Open(ctx, dir)
				if err != nil {
					return &executionError{err}
				}
				defer archive.Close()
			}
			observer, err := tracking.NewObserver(time.Minute)
			if err != nil {
				return &executionError{err}
			}
			var alerts *storage.AlertStore
			defer func() {
				if alerts != nil {
					alerts.Close()
				}
			}()
			encoder := json.NewEncoder(cmd.OutOrStdout())
			observe := func(attempt tracking.Attempt) error {
				observation, changed, err := observer.Observe(attempt)
				if err != nil {
					return err
				}
				payload, err := json.Marshal(observation)
				if err != nil {
					return err
				}
				if err := state.SaveObservation(ctx, storage.Kind(observation.Target.Kind), observation.Target.Identifier, payload); err != nil {
					return err
				}
				if alerts == nil {
					alerts, err = storage.OpenAlerts(ctx, dir, false)
					if err != nil {
						return err
					}
				}
				if alerts != nil {
					if err := alerts.Apply(ctx, tracking.AlertSample(observation, time.Minute)); err != nil {
						return fmt.Errorf("evaluate alerts: %w", err)
					}
				}
				if archive != nil && observation.Failure == nil {
					if _, err := archive.Record(ctx, observation, 30*24*time.Hour); err != nil {
						return err
					}
				}
				if changed && *asJSON {
					return encoder.Encode(observation)
				}
				return nil
			}
			err = tracking.RunDaemon(ctx, dir, timedSource{source: source, timeout: *timeout}, clock, observe)
			if err == context.Canceled {
				return nil
			}
			if err != nil {
				return &executionError{err}
			}
			return nil
		}}
	run.Flags().BoolVar(&runRecord, "record", false, "Record successful observations in local history")

	var startRecord bool
	start := &cobra.Command{Use: "start", Short: "Start tracking under the macOS user supervisor", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if *timeout <= 0 {
				return fmt.Errorf("timeout must be positive")
			}
			dir, err := resolve(cmd)
			if err != nil {
				return err
			}
			if err := startDaemonAgent(cmd.Context(), dir, *timeout, startRecord); err != nil {
				return &executionError{err}
			}
			return nil
		}}
	start.Flags().BoolVar(&startRecord, "record", false, "Record successful observations in local history")
	stop := &cobra.Command{Use: "stop", Short: "Stop the macOS supervised tracker", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := resolve(cmd)
			if err != nil {
				return err
			}
			if err := stopDaemonAgent(cmd.Context(), dir); err != nil {
				return &executionError{err}
			}
			return nil
		}}
	root.AddCommand(configure, status, run, start, stop)
	return root
}

func readDaemonStatus(ctx context.Context, dir string) (daemonStatus, error) {
	if _, err := os.Stat(filepath.Join(dir, storage.DaemonFilename)); errors.Is(err, os.ErrNotExist) {
		return daemonStatus{}, nil
	} else if err != nil {
		return daemonStatus{}, err
	}
	store, err := storage.OpenDaemon(ctx, dir)
	if err != nil {
		return daemonStatus{}, err
	}
	defer store.Close()
	state, err := store.State(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return daemonStatus{}, nil
	}
	if err != nil {
		return daemonStatus{}, err
	}
	status := daemonStatus{Configured: true, Interval: state.Interval.String(), Remaining: state.Remaining}
	if !state.NextPoll.IsZero() {
		status.NextPoll = &state.NextPoll
	}
	if !state.RetryAt.IsZero() {
		status.RetryAt = &state.RetryAt
	}
	status.Running, err = daemonRunning(ctx, dir)
	return status, err
}

func daemonRunning(ctx context.Context, dir string) (bool, error) {
	unlock, err := storage.LockDaemon(ctx, dir)
	if errors.Is(err, storage.ErrDaemonLocked) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, unlock()
}

func writeDaemonStatus(cmd *cobra.Command, asJSON bool, status daemonStatus) error {
	out := cmd.OutOrStdout()
	var err error
	if asJSON {
		err = json.NewEncoder(out).Encode(status)
	} else if !status.Configured {
		_, err = fmt.Fprintln(out, "Daemon is not configured. Run sky daemon configure --max-requests N.")
	} else {
		state := "stopped"
		if status.Running {
			state = "running"
		}
		_, err = fmt.Fprintf(out, "Daemon %s. Interval: %s. Requests remaining: %d.\n", state, status.Interval, status.Remaining)
	}
	if err != nil {
		return &executionError{err}
	}
	return nil
}
