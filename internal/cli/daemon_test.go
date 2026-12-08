package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
)

func TestDaemonCLIRecordingIsOptIn(t *testing.T) {
	for _, record := range []bool{false, true} {
		name := "snapshot only"
		if record {
			name = "record history"
		}
		t.Run(name, func(t *testing.T) {
			dir := prepareWatch(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			clock := &watchClock{now: time.Unix(1000, 0).UTC(), onWait: cancel}
			calls := 0
			source := sourceFunc(func(_ context.Context, query provider.Query) (provider.Result, error) {
				calls++
				if query.Identifier != "G-TEST" {
					t.Errorf("unexpected query: %+v", query)
				}
				snapshot := clock.Now()
				return provider.Result{Source: "fixture", RetrievedAt: snapshot, SnapshotAt: &snapshot}, nil
			})
			execute := func(ctx context.Context, args ...string) []byte {
				t.Helper()
				command := newWithClock(source, clock)
				command.SetArgs(append([]string{"daemon", "--data-dir", dir}, args...))
				var out bytes.Buffer
				command.SetOut(&out)
				if err := Execute(ctx, command); err != nil {
					t.Fatal(err)
				}
				return out.Bytes()
			}
			execute(context.Background(), "configure", "--max-requests", "1")
			args := []string{"run"}
			if record {
				args = append(args, "--record")
			}
			execute(ctx, args...)
			var status daemonStatus
			out := execute(context.Background(), "status", "--json")
			if err := json.Unmarshal(out, &status); err != nil || !status.Configured || status.Running || status.Remaining != 0 || calls != 1 {
				t.Fatalf("unexpected status after %d calls: %s (%v)", calls, out, err)
			}
			store, err := storage.OpenDaemon(context.Background(), dir)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			latest, err := store.LatestObservations(context.Background())
			if err != nil || len(latest) != 1 {
				t.Fatalf("latest observations: %d, %v", len(latest), err)
			}
			_, err = os.Stat(filepath.Join(dir, history.Filename))
			if record && err != nil || !record && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("history file with record=%t: %v", record, err)
			}
		})
	}
}
