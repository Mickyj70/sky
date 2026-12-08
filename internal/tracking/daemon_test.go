package tracking

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
)

func TestDaemonResumesWithDurableCooldownAndReloadedTargets(t *testing.T) {
	dir := t.TempDir()
	parent := context.Background()
	state, err := storage.OpenDaemon(parent, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	if err := state.Configure(parent, time.Minute, 2); err != nil {
		t.Fatal(err)
	}
	targets, err := storage.Open(parent, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer targets.Close()
	if _, _, err := targets.Add(parent, storage.Registration, "G-OLD"); err != nil {
		t.Fatal(err)
	}

	start := time.Unix(1000, 0).UTC()
	retry := start.Add(2 * time.Minute)
	clock := &fakeClock{now: start}
	firstCtx, stopFirst := context.WithCancel(parent)
	defer stopFirst()
	first := lookupFunc(func(_ context.Context, query provider.Query) (provider.Result, error) {
		if query.Identifier != "G-OLD" {
			t.Fatalf("unexpected first target: %v", query)
		}
		current, err := state.State(parent)
		if err != nil || current.Remaining != 1 {
			t.Fatalf("reservation was not committed before lookup: %+v, %v", current, err)
		}
		stopFirst()
		unlock, err := storage.LockDaemon(parent, dir)
		if err == nil {
			unlock()
			t.Fatal("runner released its lock before the lookup returned")
		}
		if !strings.Contains(err.Error(), "acquire daemon lock") {
			t.Fatalf("unexpected lock error: %v", err)
		}
		return provider.Result{}, &provider.Error{Kind: provider.RateLimited, RetryAt: &retry}
	})
	if err := RunDaemon(firstCtx, dir, first, clock, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("first run: %v", err)
	}
	current, err := state.State(parent)
	if err != nil || current.Remaining != 1 || !current.RetryAt.Equal(retry) {
		t.Fatalf("state after interruption: %+v, %v", current, err)
	}
	if _, err := targets.Remove(parent, storage.Registration, "G-OLD"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := targets.Add(parent, storage.Registration, "G-NEW"); err != nil {
		t.Fatal(err)
	}

	secondCtx, stopSecond := context.WithCancel(parent)
	defer stopSecond()
	waits := 0
	clock.onWait = func() {
		waits++
		if waits == 2 {
			stopSecond()
		}
	}
	calls := 0
	second := lookupFunc(func(_ context.Context, query provider.Query) (provider.Result, error) {
		calls++
		if query.Identifier != "G-NEW" || !clock.Now().Equal(retry) {
			t.Fatalf("unexpected resumed lookup: %v at %v", query, clock.Now())
		}
		return provider.Result{}, nil
	})
	observations := 0
	err = RunDaemon(secondCtx, dir, second, clock, func(attempt Attempt) error {
		observations++
		if attempt.Budget.RequestsRemaining != 0 {
			t.Fatalf("incorrect remaining allowance: %+v", attempt.Budget)
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || calls != 1 || observations != 1 || waits != 2 {
		t.Fatalf("resumed run: calls=%d observations=%d waits=%d err=%v", calls, observations, waits, err)
	}
	current, err = state.State(parent)
	if err != nil || current.Remaining != 0 || !current.NextPoll.Equal(retry.Add(time.Minute)) {
		t.Fatalf("final state: %+v, %v", current, err)
	}
}
