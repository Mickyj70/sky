package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
)

func TestDaemonDeliversRegionAndAltitudeAlerts(t *testing.T) {
	dir := prepareWatch(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock := &watchClock{now: time.Unix(1000, 0).UTC()}
	calls := 0
	clock.onWait = func() {
		if calls == 3 {
			cancel()
		}
	}
	source := sourceFunc(func(_ context.Context, query provider.Query) (provider.Result, error) {
		calls++
		if query.Identifier != "G-TEST" {
			t.Errorf("unexpected query: %+v", query)
		}
		now := clock.Now()
		zero, longitude, altitude := 0.0, 2.0, json.RawMessage("9000")
		if calls == 2 {
			longitude, altitude = 0, json.RawMessage("10000")
		}
		return provider.Result{Source: "fixture", RetrievedAt: now, SnapshotAt: &now, Aircraft: []provider.Aircraft{{
			Registration: "G-TEST", Latitude: &zero, Longitude: &longitude, Seen: &zero, PositionSeen: &zero, Altitude: altitude,
		}}}, nil
	})
	run := func(ctx context.Context, group string, args ...string) []byte {
		t.Helper()
		cmd := newWithClock(source, clock)
		cmd.SetArgs(append([]string{group, "--data-dir", dir, "--json"}, args...))
		var out bytes.Buffer
		cmd.SetOut(&out)
		if err := Execute(ctx, cmd); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	bg := context.Background()
	run(bg, "alert", "create", "Region", "--registration", "G-TEST", "--lat", "0", "--lon", "0", "--radius-km", "100")
	run(bg, "alert", "create", "Altitude", "--registration", "G-TEST", "--altitude-ft", "10000")
	run(bg, "daemon", "configure", "--interval", "1s", "--max-requests", "3")
	run(ctx, "daemon", "run")
	var events []storage.AlertEvent
	data := run(bg, "alert", "events")
	if err := json.Unmarshal(data, &events); err != nil || len(events) != 4 {
		t.Fatalf("inbox: %s (%v)", data, err)
	}
	want := []string{"region_entered", "altitude_at_or_above", "region_exited", "altitude_below"}
	for _, name := range want {
		count := 0
		for _, event := range events {
			if event.Type == name {
				count++
			}
		}
		if count != 1 {
			t.Errorf("expected one %q, got %s", name, data)
		}
	}
	if calls != 3 {
		t.Fatalf("expected exactly three provider calls, got %d", calls)
	}
	if out := run(bg, "alert", "list"); !strings.Contains(string(out), "Altitude") {
		t.Fatalf("unexpected rule list: %s", out)
	}
}
