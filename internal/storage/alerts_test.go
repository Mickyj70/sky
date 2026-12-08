package storage

import (
	"context"
	"testing"
	"time"
)

func TestAlertInboxPersistsRulesAndDeduplicatesTransitions(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := OpenAlerts(ctx, dir, true)
	if err != nil {
		t.Fatal(err)
	}
	circle := &AlertCircle{Latitude: 0, Longitude: 179.9, RadiusKM: 30}
	rule, err := store.Create(ctx, AlertRule{Name: "Date line", Kind: Registration, Identifier: "g-test", Circle: circle, MaxGap: 5 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Unix(10000, 0).UTC()
	apply := func(poll time.Time, position *AlertPosition) {
		t.Helper()
		if err := store.Apply(ctx, AlertSample{At: poll, Kind: Registration, Identifier: "G-TEST", Position: position}); err != nil {
			t.Fatal(err)
		}
	}
	point := func(seconds int, lon float64) *AlertPosition {
		return &AlertPosition{At: start.Add(time.Duration(seconds) * time.Second), Longitude: lon}
	}
	apply(start, point(0, 179))
	apply(start.Add(time.Second), point(1, -179.9))
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = OpenAlerts(ctx, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	apply(start.Add(2*time.Second), point(1, 179)) // Duplicate reading with conflicting coordinates.
	apply(start.Add(3*time.Second), nil)           // A gap invalidates the last baseline.
	apply(start.Add(4*time.Second), point(4, 179))
	apply(start.Add(5*time.Second), point(5, -179.9))
	apply(start.Add(6*time.Minute), point(360, 179)) // A long gap also resets the baseline.
	events, err := store.Events(ctx, 0, 10)
	if err != nil || len(events) != 2 {
		t.Fatalf("inbox: %+v, %v", events, err)
	}
	for i, seconds := range []int{1, 5} {
		event := events[i]
		if event.RuleID != rule.ID || event.Type != "region_entered" ||
			!event.ObservedAt.Equal(start.Add(time.Duration(seconds)*time.Second)) {
			t.Fatalf("unexpected event: %+v", event)
		}
	}
	if removed, err := store.Remove(ctx, rule.ID); !removed || err != nil {
		t.Fatalf("remove: %t, %v", removed, err)
	}
	page, err := store.Events(ctx, events[0].ID, 1)
	if err != nil || len(page) != 1 || page[0] != events[1] {
		t.Fatalf("retained inbox: %+v, %v", page, err)
	}
	if rules, err := store.List(ctx); err != nil || len(rules) != 0 {
		t.Fatalf("rules: %+v, %v", rules, err)
	}
}

func TestAlertDeliveryFailureRollsBackWatermark(t *testing.T) {
	ctx := context.Background()
	store, err := OpenAlerts(ctx, t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	threshold := 10000.0
	if _, err := store.Create(ctx, AlertRule{Name: "Threshold", Kind: Hex, Identifier: "abc123", AltitudeFT: &threshold, MaxGap: time.Minute}); err != nil {
		t.Fatal(err)
	}
	start := time.Unix(10000, 0)
	sample := AlertSample{At: start, Kind: Hex, Identifier: "abc123", Altitude: &AlertAltitude{At: start, Feet: 9999}}
	if err := store.Apply(ctx, sample); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `CREATE TRIGGER reject_alert BEFORE INSERT ON alert_inbox
		BEGIN SELECT RAISE(ABORT, 'fixture delivery failure'); END`); err != nil {
		t.Fatal(err)
	}
	sample.At = start.Add(time.Second)
	sample.Altitude = &AlertAltitude{At: sample.At, Feet: threshold}
	if err := store.Apply(ctx, sample); err == nil {
		t.Fatal("expected the injected delivery failure")
	}
	if _, err := store.db.ExecContext(ctx, "DROP TRIGGER reject_alert"); err != nil {
		t.Fatal(err)
	}
	if err := store.Apply(ctx, sample); err != nil {
		t.Fatal(err)
	}
	if err := store.Apply(ctx, sample); err != nil {
		t.Fatal(err)
	}
	events, err := store.Events(ctx, 0, 10)
	if err != nil || len(events) != 1 || events[0].Type != "altitude_at_or_above" {
		t.Fatalf("expected exactly one event after retry: %+v, %v", events, err)
	}
}
