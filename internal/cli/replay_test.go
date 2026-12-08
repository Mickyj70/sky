package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/tracking"
)

func TestReplayPreservesRecordedFramesAndGaps(t *testing.T) {
	dir, first := historyFixture(t)
	store, err := history.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	second := first
	second.At = first.At.Add(30 * time.Minute)
	second.State = tracking.Stale
	result := *first.Result
	result.RetrievedAt = second.At
	snapshot := second.At.Add(-2 * time.Minute)
	result.SnapshotAt = &snapshot
	second.Result = &result
	if _, err := store.Record(context.Background(), second, 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	out, err := runHistory(t, "replay", "--data-dir", dir, "--registration", "g-test", "--gap-after", "15m", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var page history.ReplayPage
	if err := json.Unmarshal([]byte(out), &page); err != nil || len(page.Frames) != 2 || len(page.Attribution) != 1 {
		t.Fatalf("unexpected replay: %s (%v)", out, err)
	}
	a, b := page.Frames[0], page.Frames[1]
	if !a.Observation.At.Equal(first.At) || a.GapBeforeSeconds != nil ||
		!b.Observation.At.Equal(second.At) || !b.Observation.Result.SnapshotAt.Equal(snapshot) ||
		b.Observation.State != tracking.Stale || b.GapBeforeSeconds == nil || *b.GapBeforeSeconds != 1800 ||
		page.Attribution[0].License != "ODbL 1.0" {
		t.Fatalf("replay lost order, freshness, or provenance: %s", out)
	}
}

func TestReplayDoesNotCreateHistoryArchive(t *testing.T) {
	dir := t.TempDir()
	_, err := runHistory(t, "replay", "--data-dir", dir, "--hex", "abc123")
	if err == nil || ExitCode(err) != 1 {
		t.Fatalf("expected a runtime failure for missing history, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, history.Filename)); !os.IsNotExist(err) {
		t.Fatalf("replay created a history archive: %v", err)
	}
}
