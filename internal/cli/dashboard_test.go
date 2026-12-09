package cli

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
	"github.com/Mickyj70/sky/internal/tracking"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDashboardWatchCapture(t *testing.T) {
	capture := strings.NewReader(`{"type":"started","requests_remaining":3}
{"type":"observation","observation":{"at":"2026-12-07T12:00:00Z","target":{"kind":"registration","identifier":"G-VBEL"},"state":"observed","position_age_seconds":2,"result":{"source":"adsb.lol","aircraft":[{"hex":"4073ce","r":"G-VBEL","alt_baro":36000,"gs":450,"track":180,"lat":51.5,"lon":0}]}}}
{"type":"provider_error","observation":{"target":{"kind":"registration","identifier":"G-ZBKE"},"state":"unknown","failure":{"message":"rate limited"}}}
{"type":"stopped","reason":"budget_exhausted","requests_used":3,"requests_remaining":0}`)
	model, err := readDashboard(capture)
	if err != nil {
		t.Fatal(err)
	}
	view := model.View()
	for _, want := range []string{"G-VBEL", "36000", "2.0s", "Requests used: 3", "budget_exhausted"} {
		if !strings.Contains(view, want) {
			t.Errorf("first target view missing %q: %s", want, view)
		}
	}
	model.Update(tea.KeyMsg{Type: tea.KeyDown})
	if view := model.View(); !strings.Contains(view, "G-ZBKE") || !strings.Contains(view, "rate limited") {
		t.Errorf("second target view missing provider failure: %s", view)
	}
}

type dashboardOutput struct {
	marker  string
	stopped chan struct{}
}

func (w dashboardOutput) Write(data []byte) (int, error) {
	if strings.Contains(string(data), w.marker) {
		select {
		case w.stopped <- struct{}{}:
		default:
		}
	}
	return len(data), nil
}

func TestLiveDashboardSharesWatchBudget(t *testing.T) {
	dir := prepareWatch(t)
	calls := 0
	source := sourceFunc(func(ctx context.Context, query provider.Query) (provider.Result, error) {
		calls++
		if query.Kind != provider.ByRegistration || query.Identifier != "G-TEST" {
			t.Errorf("unexpected query: %+v", query)
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Error("request has no timeout")
		}
		return provider.Result{Source: "fixture"}, nil
	})
	command := newWithClock(source, &watchClock{now: time.Unix(1000, 0).UTC()})
	command.SetArgs([]string{"dashboard", "--data-dir", dir, "--max-requests", "2"})
	keys, sendKey := io.Pipe()
	defer keys.Close()
	defer sendKey.Close()
	command.SetIn(keys)
	output := dashboardOutput{marker: "Stopped: budget_exhausted", stopped: make(chan struct{}, 1)}
	command.SetOut(output)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- Execute(ctx, command) }()
	select {
	case <-output.stopped:
		if _, err := io.WriteString(sendKey, "q"); err != nil {
			t.Fatal(err)
		}
	case err := <-finished:
		t.Fatalf("dashboard exited before showing its final budget: %v", err)
	case <-ctx.Done():
		t.Fatal("dashboard did not show its final budget")
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("provider received %d requests, want 2", calls)
	}
}

func TestLiveDashboardQuitCancelsLookup(t *testing.T) {
	dir := prepareWatch(t)
	started := make(chan struct{}, 1)
	source := sourceFunc(func(ctx context.Context, _ provider.Query) (provider.Result, error) {
		started <- struct{}{}
		<-ctx.Done()
		return provider.Result{}, ctx.Err()
	})
	command := NewWithSource(source)
	command.SetArgs([]string{"dashboard", "--data-dir", dir, "--max-requests", "1"})
	keys, sendKey := io.Pipe()
	defer keys.Close()
	defer sendKey.Close()
	command.SetIn(keys)
	command.SetOut(io.Discard)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- Execute(ctx, command) }()
	select {
	case <-started:
	case err := <-finished:
		t.Fatalf("dashboard exited before its lookup began: %v", err)
	case <-ctx.Done():
		t.Fatal("dashboard did not start its lookup")
	}
	if _, err := io.WriteString(sendKey, "q"); err != nil {
		t.Fatal(err)
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
}

func TestDashboardAttachReadsLocalDaemon(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dir := prepareWatch(t)
	store, err := storage.OpenDaemon(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Configure(ctx, time.Minute, 3); err != nil {
		t.Fatal(err)
	}
	for _, identifier := range []string{"G-TEST", "G-REMOVED"} {
		observation := tracking.Observation{
			Target: tracking.Target{Kind: provider.ByRegistration, Identifier: identifier},
			At:     time.Now().UTC(), State: tracking.Observed,
		}
		payload, err := json.Marshal(observation)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SaveObservation(ctx, storage.Registration, identifier, payload); err != nil {
			t.Fatal(err)
		}
	}
	unlock, err := storage.LockDaemon(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	command := NewWithSource(sourceFunc(func(context.Context, provider.Query) (provider.Result, error) {
		t.Error("attachment attempted a provider lookup")
		return provider.Result{}, nil
	}))
	command.SetArgs([]string{"dashboard", "--attach", "--data-dir", dir})
	keys, sendKey := io.Pipe()
	defer keys.Close()
	defer sendKey.Close()
	command.SetIn(keys)
	output := dashboardOutput{marker: "Target 1/1 · registration G-TEST", stopped: make(chan struct{}, 1)}
	command.SetOut(output)
	finished := make(chan error, 1)
	go func() { finished <- Execute(ctx, command) }()
	select {
	case <-output.stopped:
		if _, err := io.WriteString(sendKey, "q"); err != nil {
			t.Fatal(err)
		}
	case err := <-finished:
		t.Fatalf("dashboard exited before showing the saved target: %v", err)
	case <-ctx.Done():
		t.Fatal("dashboard did not show the saved target")
	}
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	state, err := store.State(ctx)
	if err != nil || state.Remaining != 3 {
		t.Fatalf("attachment changed allowance: %+v, %v", state, err)
	}
}
