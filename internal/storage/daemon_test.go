package storage

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestDaemonStoreRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	open := func() *DaemonStore {
		t.Helper()
		store, err := OpenDaemon(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { store.Close() })
		return store
	}
	store := open()
	if _, err := store.State(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected unconfigured state, got %v", err)
	}
	now := time.Unix(1000, 0).UTC()
	if err := store.Configure(ctx, time.Minute, 2); err != nil {
		t.Fatal(err)
	}
	check := func(got bool, err error, want bool) {
		t.Helper()
		if got != want || err != nil {
			t.Fatalf("got (%t, %v), want (%t, nil)", got, err, want)
		}
	}
	claimed, err := store.BeginCycle(ctx, now)
	check(claimed, err, true)
	reserved, err := store.Reserve(ctx, now)
	check(reserved, err, true)
	retry := now.Add(2 * time.Minute)
	if err := store.RecordCooldown(ctx, retry); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordCooldown(ctx, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store = open()
	state, err := store.State(ctx)
	if err != nil || state.Remaining != 1 || !state.RetryAt.Equal(retry) || !state.NextPoll.Equal(now.Add(time.Minute)) {
		t.Fatalf("unexpected recovered state: %+v, %v", state, err)
	}
	claimed, err = store.BeginCycle(ctx, retry.Add(-time.Nanosecond))
	check(claimed, err, false)
	reserved, err = store.Reserve(ctx, retry.Add(-time.Nanosecond))
	check(reserved, err, false)
	claimed, err = store.BeginCycle(ctx, retry)
	check(claimed, err, true)
	claimed, err = store.BeginCycle(ctx, retry)
	check(claimed, err, false)
	reserved, err = store.Reserve(ctx, retry)
	check(reserved, err, true)
	reserved, err = store.Reserve(ctx, retry)
	check(reserved, err, false)
	if err := store.Configure(ctx, 2*time.Minute, 3); err != nil {
		t.Fatal(err)
	}
	state, err = store.State(ctx)
	if err != nil || state.Interval != 2*time.Minute || state.Remaining != 3 || !state.RetryAt.Equal(retry) || !state.NextPoll.Equal(retry.Add(time.Minute)) {
		t.Fatalf("unexpected reconfigured state: %+v, %v", state, err)
	}
}

func TestDaemonConcurrentReservations(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	const workers, allowance = 8, 3
	stores := make([]*DaemonStore, workers)
	for i := range stores {
		store, err := OpenDaemon(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { store.Close() })
		stores[i] = store
	}
	if err := stores[0].Configure(ctx, time.Minute, allowance); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0).UTC()
	if claimed, err := stores[0].BeginCycle(ctx, now); !claimed || err != nil {
		t.Fatalf("cycle claim: %t, %v", claimed, err)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	successes := make(chan struct{}, workers)
	for _, store := range stores {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			reserved, err := store.Reserve(ctx, now)
			if err != nil {
				t.Errorf("reserve: %v", err)
			}
			if reserved {
				successes <- struct{}{}
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := len(successes); got != allowance {
		t.Fatalf("reserved %d requests, want %d", got, allowance)
	}
	state, err := stores[0].State(ctx)
	if err != nil || state.Remaining != 0 {
		t.Fatalf("unexpected final state: %+v, %v", state, err)
	}
}
