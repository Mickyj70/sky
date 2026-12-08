package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/storage"
	"github.com/Mickyj70/sky/internal/tracking"
)

func TestTrackingToReplayEndToEnd(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "recorded data")
	var requests atomic.Int32
	var resumedAt atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/reg/G-TEST" {
			t.Errorf("unexpected lookup: %s", r.URL.Path)
		}
		now := time.Now()
		n := requests.Add(1)
		if n == 3 {
			w.Header().Set("Retry-After", "3")
			http.Error(w, "fixture rate limit", http.StatusTooManyRequests)
			return
		}
		if n == 4 {
			resumedAt.Store(now.UnixNano())
		}
		if n > 6 {
			t.Errorf("request budget exceeded: %d", n)
		}
		altitude, lon, age := 9000, 2, 0
		if n == 2 || n == 5 {
			altitude, lon = 12000, 0
		}
		if n == 4 {
			age = 120
		}
		fmt.Fprintf(w, `{"now":%d,"ac":[{"hex":"abc123","r":"G-TEST","flight":"BAW123","lat":0,"lon":%d,"alt_baro":%d,"seen":%d,"seen_pos":%d}]}`,
			now.UnixMilli(), lon, altitude, age, age)
	}))
	defer server.Close()
	endpoint := server.URL
	command := func(childCtx context.Context, data string, args ...string) *exec.Cmd {
		commandArgs := []string{"-test.run=^TestProcessHelper$", "--"}
		commandArgs = append(commandArgs, args...)
		commandArgs = append(commandArgs, "--data-dir", data)
		child := exec.CommandContext(childCtx, binary, commandArgs...)
		child.Env = append(os.Environ(), "SKY_PROCESS_HELPER=1", "SKY_TEST_URL="+endpoint, "GORACE=atexit_sleep_ms=0")
		return child
	}
	run := func(data string, args ...string) []byte {
		t.Helper()
		child := command(ctx, data, args...)
		var stderr bytes.Buffer
		child.Stderr = &stderr
		out, err := child.Output()
		if err != nil || stderr.Len() > 0 {
			t.Fatalf("%v: %v %s", args, err, &stderr)
		}
		return out
	}
	startDaemon := func() func() {
		t.Helper()
		childCtx, stop := context.WithCancel(ctx)
		child := command(childCtx, dir, "daemon", "run", "--record")
		var stderr bytes.Buffer
		child.Stderr = &stderr
		if err := child.Start(); err != nil {
			stop()
			t.Fatal(err)
		}
		stopped := false
		cleanup := func() {
			if !stopped {
				stopped = true
				stop()
				_ = child.Wait()
				if stderr.Len() > 0 {
					t.Errorf("daemon stderr: %s", &stderr)
				}
			}
		}
		t.Cleanup(cleanup)
		return cleanup
	}
	type status struct {
		Running   bool       `json:"running"`
		Remaining int        `json:"requests_remaining"`
		RetryAt   *time.Time `json:"retry_at"`
	}
	waitFor := func(accept func(status) bool) status {
		t.Helper()
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		for {
			var state status
			if err := json.Unmarshal(run(dir, "daemon", "status", "--json"), &state); err != nil {
				t.Fatal(err)
			}
			if accept(state) {
				return state
			}
			select {
			case <-ctx.Done():
				t.Fatalf("daemon state never reached: %+v", state)
			case <-ticker.C:
			}
		}
	}

	run(dir, "watch", "add", "--registration", "G-TEST", "--json")
	run(dir, "alert", "create", "Region", "--registration", "G-TEST", "--lat", "0", "--lon", "0", "--radius-km", "100")
	run(dir, "alert", "create", "Altitude", "--registration", "G-TEST", "--altitude-ft", "10000")
	run(dir, "daemon", "configure", "--max-requests", "6", "--interval", "80ms")

	stopFirst := startDaemon()
	limited := waitFor(func(s status) bool { return s.Running && s.Remaining == 3 && s.RetryAt != nil })
	stopFirst()
	stopSecond := startDaemon()
	waitFor(func(s status) bool {
		if !s.Running || s.Remaining != 0 || requests.Load() != 6 {
			return false
		}
		var page history.ReplayPage
		if err := json.Unmarshal(run(dir, "replay", "--registration", "G-TEST", "--json"), &page); err != nil {
			t.Fatal(err)
		}
		return len(page.Frames) == 5
	})
	if time.Unix(0, resumedAt.Load()).Before(*limited.RetryAt) {
		t.Fatalf("daemon resumed before persisted cooldown %s", limited.RetryAt)
	}

	// The dashboard process must attach to the existing tracker without polling.
	exerciseTerminal(t, command(ctx, dir, "dashboard", "--attach"),
		terminalStep{marker: "Tracker running · Remaining: 0"},
		terminalStep{marker: "G-TEST", keys: "q"})
	stopSecond()

	server.Close()
	endpoint = "http://127.0.0.1:1"
	var inbox []storage.AlertEvent
	if err := json.Unmarshal(run(dir, "alert", "events", "--json"), &inbox); err != nil || len(inbox) != 4 {
		t.Fatalf("expected four durable transitions: %+v (%v)", inbox, err)
	}
	for i, want := range []string{"region_entered", "altitude_at_or_above", "region_exited", "altitude_below"} {
		if inbox[i].Type != want || inbox[i].ID != int64(i+1) {
			t.Fatalf("unexpected inbox order: %+v", inbox)
		}
	}

	replay := func(data string) []byte {
		return run(data, "replay", "--registration", "G-TEST", "--gap-after", "1s", "--json")
	}
	var page history.ReplayPage
	if err := json.Unmarshal(replay(dir), &page); err != nil || len(page.Frames) != 5 ||
		page.Frames[2].GapBeforeSeconds == nil || page.Frames[2].Observation.State != tracking.Stale {
		t.Fatalf("offline replay lost observations, staleness, or the gap: %+v (%v)", page, err)
	}
	exerciseTerminal(t, command(ctx, dir, "replay", "--registration", "G-TEST", "--play", "--speed", "0.25"),
		terminalStep{marker: "Paused at 0.25x", keys: " "},
		terminalStep{marker: "Playing at 0.25x", keys: " "},
		terminalStep{marker: "Paused at 0.25x", keys: "\x1b[Hl"},
		terminalStep{marker: "frame 2/5", keys: "\t"},
		terminalStep{marker: "Route", keys: "\t"},
		terminalStep{marker: "Barometric altitude", keys: "q"})

	var summary history.Summary
	if err := json.Unmarshal(run(dir, "analytics", "--json"), &summary); err != nil ||
		summary.Records != 5 || summary.DistinctAircraft != 1 || summary.AircraftSamples != 5 ||
		summary.AltitudeBands["10000_to_19999"] != 2 || summary.CallsignPrefixes["BAW"] != 5 {
		t.Fatalf("unexpected offline analytics: %+v (%v)", summary, err)
	}
	backup := filepath.Join(t.TempDir(), "history backup.db")
	recovered := t.TempDir()
	run(dir, "history", "backup", backup)
	run(recovered, "history", "restore", backup)
	if got, want := replay(recovered), replay(dir); !bytes.Equal(got, want) {
		t.Fatalf("restored replay differs from original\n%s\n%s", got, want)
	}
	run(dir, "watch", "add", "--hex", "abc123")
	watchBackup := filepath.Join(t.TempDir(), "watch backup.db")
	run(dir, "watch", "backup", watchBackup)
	run(recovered, "watch", "restore", watchBackup)
	watchTargets := func(data string) []byte {
		var lists struct {
			Targets json.RawMessage `json:"targets"`
		}
		if err := json.Unmarshal(run(data, "watch", "list", "--json"), &lists); err != nil {
			t.Fatal(err)
		}
		return lists.Targets
	}
	if got, want := watchTargets(recovered), watchTargets(dir); !bytes.Equal(got, want) {
		t.Fatalf("restored watchlist differs from original: %s / %s", got, want)
	}
	if requests.Load() != 6 {
		t.Fatalf("expected exactly the reserved requests, got %d", requests.Load())
	}
}

type terminalStep struct {
	marker, keys string
}

type terminalChunks chan string

func (c terminalChunks) Write(p []byte) (int, error) {
	select {
	case c <- string(p):
	default:
	}
	return len(p), nil
}

func exerciseTerminal(t *testing.T, command *exec.Cmd, steps ...terminalStep) {
	t.Helper()
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	chunks := make(terminalChunks, 128)
	var stderr bytes.Buffer
	command.Stdout, command.Stderr = chunks, &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	pending := ""
	for _, step := range steps {
		for !strings.Contains(pending, step.marker) {
			select {
			case chunk := <-chunks:
				pending += chunk
			case err := <-done:
				t.Fatalf("terminal exited before %q: %v %s", step.marker, err, &stderr)
			case <-timer.C:
				_ = command.Process.Kill()
				<-done
				t.Fatalf("terminal did not display %q; output: %q", step.marker, pending)
			}
		}
		_, pending, _ = strings.Cut(pending, step.marker)
		if step.keys != "" {
			if _, err := fmt.Fprint(input, step.keys); err != nil {
				_ = command.Process.Kill()
				<-done
				t.Fatal(err)
			}
			pending = ""
		}
	}
	input.Close()
	select {
	case err := <-done:
		if err != nil || stderr.Len() > 0 {
			t.Fatalf("terminal exit: %v %s", err, &stderr)
		}
	case <-timer.C:
		_ = command.Process.Kill()
		<-done
		t.Fatal("terminal did not quit")
	}
}
