package cli

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/tracking"
	tea "github.com/charmbracelet/bubbletea"
)

func TestNigeriaStateBrowserAndDatedNearby(t *testing.T) {
	regions, err := nigeriaRegions()
	if err != nil || len(regions) != 37 {
		t.Fatalf("boundaries: %d, %v", len(regions), err)
	}
	for _, r := range regions {
		if !validRadius(r.liveQuery().RadiusKM) {
			t.Fatalf("invalid search circle for %s", r.name)
		}
	}
	abuja, err := nigeriaRegion("Abuja", regions)
	if err != nil || !abuja.contains(9.0068, 7.2632) || abuja.contains(6.5774, 3.3212) {
		t.Fatalf("Abuja boundary: %v", err)
	}
	dir := t.TempDir()
	ctx := context.Background()
	store, err := history.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Date(2026, 12, 7, 23, 0, 0, 0, time.UTC)
	lat, lon, lagosLat, lagosLon := 9.0068, 7.2632, 6.5774, 3.3212
	inside := provider.Aircraft{Hex: "abc123", Callsign: "TEST1", Latitude: &lat, Longitude: &lon}
	outside := provider.Aircraft{Hex: "def456", Latitude: &lagosLat, Longitude: &lagosLon}
	o := tracking.Observation{At: at, Target: tracking.Target{Kind: provider.ByHex, Identifier: "abc123"}, State: tracking.Observed,
		Result: &provider.Result{Source: "fixture", RetrievedAt: at, SnapshotAt: &at, Aircraft: []provider.Aircraft{inside, outside}}}
	if _, err := store.Record(ctx, o, time.Hour); err != nil {
		t.Fatal(err)
	}
	out, err := runHistory(t, "nearby", "abuja", "2026-12-08", "--data-dir", dir, "--json")
	var day regionDay
	if err != nil || json.Unmarshal([]byte(out), &day) != nil || len(day.Aircraft) != 1 || day.Aircraft[0].Hex != "abc123" || !day.Since.Equal(at) {
		t.Fatalf("dated search %q: %v", out, err)
	}
	calls := 0
	model := &explorer{ctx: ctx, dir: dir, regions: []region{abuja}, now: func() time.Time { return at.Add(time.Hour) }, timeout: time.Second, height: 24,
		source: sourceFunc(func(context.Context, provider.Query) (provider.Result, error) { calls++; return *o.Result, nil })}
	_, load := model.Update(tea.MouseMsg{Y: 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if load == nil {
		t.Fatal("state click did not open aircraft")
	}
	model.Update(load())
	if calls != 1 || len(model.entries) != 1 {
		t.Fatalf("aircraft %d, calls %d", len(model.entries), calls)
	}
	_, load = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if load == nil {
		t.Fatal("aircraft selection did not open history")
	}
	model.Update(load())
	if calls != 1 || len(model.recent) != 1 || model.recent[0].Hex != "abc123" {
		t.Fatalf("history %+v, calls %d", model.recent, calls)
	}
}
