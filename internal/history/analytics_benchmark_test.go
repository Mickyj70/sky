package history

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/tracking"
)

func BenchmarkSummary10000Records(b *testing.B) {
	const records = 10000
	ctx := context.Background()
	store, err := Open(ctx, b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	insert, err := tx.PrepareContext(ctx, "INSERT INTO observations (key, kind, identifier, source, at_ns, payload) VALUES (?, ?, ?, ?, ?, ?)")
	if err != nil {
		b.Fatal(err)
	}
	defer insert.Close()
	latitude, longitude := 51.5, -0.4
	for i := range records {
		at := time.Unix(100000+int64(i), 0).UTC()
		hex := fmt.Sprintf("%06x", i%100)
		observation := tracking.Observation{
			At: at, Target: tracking.Target{Kind: provider.ByHex, Identifier: hex}, State: tracking.Observed,
			Result: &provider.Result{
				Source: "fixture", SnapshotAt: &at, RetrievedAt: at,
				Aircraft: []provider.Aircraft{{Hex: hex, Latitude: &latitude, Longitude: &longitude, Callsign: "BAW123"}},
			},
		}
		_, key, payload, err := encode(observation)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := insert.ExecContext(ctx, key, observation.Target.Kind, hex, observation.Result.Source, at.UnixNano(), string(payload)); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		summary, err := store.Summarize(ctx, nil, nil)
		if err != nil || summary.AircraftSamples != records {
			b.Fatalf("summary returned %d samples: %v", summary.AircraftSamples, err)
		}
	}
}
