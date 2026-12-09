package cli

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/tracking"
)

func TestAnalyticsDeduplicatesAliasedProviderSnapshots(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := history.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Unix(10000, 0).UTC()
	lat, lon := 51.5, -0.45
	result := provider.Result{
		Source: "adsb.lol", SnapshotAt: &at, RetrievedAt: at,
		Aircraft: []provider.Aircraft{
			{Hex: "abc123", Registration: "G-TEST", Callsign: "BAW123", Altitude: json.RawMessage("12000"), Latitude: &lat, Longitude: &lon},
			{Hex: "def456", Callsign: "N12345", Altitude: json.RawMessage(`"ground"`)},
			{Hex: "~123456", Callsign: "ABC999"},
		},
	}
	for _, target := range []tracking.Target{
		{Kind: provider.ByRegistration, Identifier: "G-TEST"},
		{Kind: provider.ByHex, Identifier: "abc123"},
	} {
		observation := tracking.Observation{At: at, Target: target, State: tracking.Observed, Result: &result}
		if _, err := store.Record(ctx, observation, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	out, err := runHistory(t, "analytics", "--data-dir", dir, "--since", at.Format(time.RFC3339), "--json")
	if err != nil {
		t.Fatal(err)
	}
	var summary history.Summary
	if err := json.Unmarshal([]byte(out), &summary); err != nil || summary.Records != 2 ||
		summary.AircraftSamples != 2 || summary.DistinctAircraft != 2 ||
		len(summary.PositionGrid) != 1 || summary.PositionGrid[0] != (history.PositionCell{LatitudeMin: 51, LongitudeMin: -1, Positions: 1}) ||
		summary.AltitudeBands["ground"] != 1 || summary.AltitudeBands["10000_to_19999"] != 1 ||
		summary.CallsignPrefixes["BAW"] != 1 || summary.CallsignPrefixes["unknown"] != 1 ||
		len(summary.Attribution) != 1 || summary.Attribution[0].License != "ODbL 1.0" {
		t.Fatalf("unexpected analytics summary: %s (%v)", out, err)
	}
}
