package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Mickyj70/sky/internal/history"
)

func TestArchiveImportFeedsDatedBrowser(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := history.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	regions, err := nigeriaRegions()
	if err != nil {
		t.Fatal(err)
	}
	abuja, err := nigeriaRegion("Abuja", regions)
	if err != nil {
		t.Fatal(err)
	}
	lagos, err := nigeriaRegion("Lagos", regions)
	if err != nil {
		t.Fatal(err)
	}
	start, end, err := dayBounds("2026-12-09", "Africa/Lagos", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var payload bytes.Buffer
	z := gzip.NewWriter(&payload)
	_, err = fmt.Fprintf(z, `{"icao":"064abc","timestamp":%d,"trace":[[0,9.07,7.4,3000,180,180,0,null,{"flight":"TEST1"}],[60,6.55,3.32,1000,120,180,0,null,null],[86400,6.55,3.32,1000,120,180,0,null,null]]}`, start.Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	var input bytes.Buffer
	w := tar.NewWriter(&input)
	if err := w.WriteHeader(&tar.Header{Name: "traces/bc/trace_full_064abc.json", Size: int64(payload.Len()), Mode: 0600}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(payload.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{2, 0} {
		traces, points, err := importArchive(ctx, bytes.NewReader(input.Bytes()), store, []region{abuja, lagos}, start, end, end)
		if err != nil || traces != 1 || points != want {
			t.Fatalf("traces=%d points=%d want=%d error=%v", traces, points, want, err)
		}
	}
	for _, r := range []region{abuja, lagos} {
		page, err := localRegionDay(ctx, dir, r, "2026-12-09", end)
		if err != nil || len(page.Aircraft) != 1 || page.Aircraft[0].Source != archiveSource || page.Aircraft[0].Callsign != "TEST1" {
			t.Fatalf("%s: %+v error=%v", r.name, page, err)
		}
		points, err := recentAircraft(ctx, dir, "2026-12-09", page.Aircraft[0].Aircraft, end)
		if err != nil || len(points) != 2 {
			t.Fatalf("%s: %+v error=%v", r.name, points, err)
		}
	}
}
