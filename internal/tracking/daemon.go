package tracking

import (
	"context"
	"errors"
	"fmt"

	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
)

// RunDaemon owns the tracker for one data directory until cancellation or a
// terminal error. The caller configures the allowance and supplies a provider
// with its request timeout before starting the runner.
func RunDaemon(ctx context.Context, dir string, source provider.Source, clock Clock, observe func(Attempt) error) (err error) {
	if source == nil {
		return fmt.Errorf("daemon requires a provider")
	}
	if clock == nil {
		clock = systemClock{}
	}
	unlock, err := storage.LockDaemon(ctx, dir)
	if err != nil {
		return err
	}
	defer func() {
		if releaseErr := unlock(); releaseErr != nil {
			err = errors.Join(err, releaseErr)
		}
	}()
	stateStore, err := storage.OpenDaemon(ctx, dir)
	if err != nil {
		return err
	}
	defer stateStore.Close()
	targets, err := storage.Open(ctx, dir)
	if err != nil {
		return err
	}
	defer targets.Close()

	for ctx.Err() == nil {
		state, err := stateStore.State(ctx)
		if err != nil {
			return fmt.Errorf("read daemon state: %w", err)
		}
		now := clock.Now()
		if state.Remaining == 0 {
			if err := clock.Wait(ctx, state.Interval); err != nil {
				return err
			}
			continue
		}
		due := state.NextPoll
		if state.RetryAt.After(due) {
			due = state.RetryAt
		}
		if due.After(now) {
			if err := clock.Wait(ctx, due.Sub(now)); err != nil {
				return err
			}
			continue
		}

		claimed, err := stateStore.BeginCycle(ctx, now)
		if err != nil {
			return fmt.Errorf("claim daemon cycle: %w", err)
		}
		if !claimed {
			continue
		}
		saved, err := targets.List(ctx)
		if err != nil {
			return fmt.Errorf("load daemon targets: %w", err)
		}
		if len(saved) == 0 {
			continue
		}
		scheduler, err := New(source, clock, Config{Interval: state.Interval, MaxRequests: state.Remaining}, saved)
		if err != nil {
			return err
		}
		cycleRequests := min(state.Remaining, len(scheduler.queries))
		scheduler.config.MaxRequests = cycleRequests
		if err := scheduler.run(ctx, func(attempt Attempt) error {
			if observe == nil {
				return nil
			}
			attempt.Budget.RequestsRemaining += state.Remaining - cycleRequests
			return observe(attempt)
		}, stateStore); err != nil {
			return err
		}
	}
	return ctx.Err()
}
