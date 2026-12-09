package tracking

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/provider"
)

func TestAlertSampleRejectsStaleAmbiguousAndGroundReadings(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	snapshot := now.Add(-30 * time.Second)
	zero, stale, fresh := 0.0, 31.0, 5.0
	aircraft := provider.Aircraft{
		Registration: "G-TEST", Latitude: &zero, Longitude: &zero,
		PositionSeen: &stale, Seen: &fresh, Altitude: json.RawMessage(`"ground"`),
	}
	observation := Observation{
		At: now, Target: Target{Kind: provider.ByRegistration, Identifier: "G-TEST"},
		Result: &provider.Result{SnapshotAt: &snapshot, Aircraft: []provider.Aircraft{aircraft}},
	}
	sample := AlertSample(observation, time.Minute)
	if sample.Position != nil || sample.Altitude != nil {
		t.Fatalf("expected no stale position or numeric ground altitude: %+v", sample)
	}
	aircraft.PositionSeen, aircraft.Altitude = &fresh, json.RawMessage("0")
	observation.Result.Aircraft[0] = aircraft
	sample = AlertSample(observation, time.Minute)
	if sample.Position == nil || sample.Altitude == nil || sample.Altitude.Feet != 0 ||
		!sample.Position.At.Equal(now.Add(-35*time.Second)) {
		t.Fatalf("expected fresh readings including zero: %+v", sample)
	}
	observation.Result.Aircraft = append(observation.Result.Aircraft, aircraft)
	sample = AlertSample(observation, time.Minute)
	if sample.Position != nil || sample.Altitude != nil {
		t.Fatalf("expected no reading for an ambiguous identity: %+v", sample)
	}
}
