package cli

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"strings"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/provider"
	"github.com/Mickyj70/sky/internal/storage"
	"github.com/Mickyj70/sky/internal/tracking"
	"github.com/spf13/cobra"
)

const archiveSource = "adsb.lol archive"

func archiveImportCommand() *cobra.Command {
	var dataDir, day string
	var places []string
	cmd := &cobra.Command{
		Use: "import-archive", Short: "Import a streamed adsb.lol daily tar archive into local history",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			start, end, err := dayBounds(day, "Africa/Lagos", time.Now())
			if err != nil {
				return err
			}
			all, err := nigeriaRegions()
			if err != nil {
				return &executionError{err}
			}
			var regions []region
			for _, place := range places {
				r, err := nigeriaRegion(place, all)
				if err != nil {
					return err
				}
				regions = append(regions, r)
			}
			if len(regions) == 0 {
				return fmt.Errorf("select at least one state")
			}
			dir, err := storage.DataDir(dataDir)
			if err != nil {
				return &executionError{err}
			}
			store, err := history.Open(cmd.Context(), dir)
			if err != nil {
				return &executionError{err}
			}
			defer store.Close()
			traces, points, err := importArchive(cmd.Context(), cmd.InOrStdin(), store, regions, start, end, time.Now())
			if err != nil {
				return &executionError{fmt.Errorf("after saving %d new points: %w", points, err)}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Matched %d aircraft traces and saved %d new points for %s (Africa/Lagos).\n", traces, points, day)
			return nil
		},
	}
	cmd.Flags().StringVar(&dataDir, "data-dir", "", "History data directory")
	cmd.Flags().StringVar(&day, "date", "", "Nigeria local calendar day (YYYY-MM-DD)")
	cmd.Flags().StringSliceVar(&places, "state", nil, "Nigerian states to match (comma-separated or repeatable)")
	_ = cmd.MarkFlagRequired("date")
	_ = cmd.MarkFlagRequired("state")
	return cmd
}

func importArchive(ctx context.Context, input io.Reader, store *history.Store, regions []region, start, end, retrieved time.Time) (traces, points int, err error) {
	archive := tar.NewReader(input)
	seen := false
	for {
		if err := ctx.Err(); err != nil {
			return traces, points, err
		}
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			if !seen {
				return traces, points, fmt.Errorf("archive contains no readsb trace files")
			}
			return traces, points, nil
		}
		if err != nil {
			return traces, points, err
		}
		if header.Typeflag != tar.TypeReg || !strings.HasPrefix(path.Base(header.Name), "trace_full_") {
			continue
		}
		seen = true
		observations, err := readArchiveTrace(archive, regions, start, end, retrieved)
		if err != nil {
			return traces, points, fmt.Errorf("reading %s: %w", header.Name, err)
		}
		if len(observations) == 0 {
			continue
		}
		n, err := store.Import(ctx, observations)
		if err != nil {
			return traces, points, err
		}
		traces++
		points += n
	}
}

func readArchiveTrace(input io.Reader, regions []region, start, end, retrieved time.Time) ([]tracking.Observation, error) {
	z, err := gzip.NewReader(input)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	const maxTrace = 32 << 20
	limited := &io.LimitedReader{R: z, N: maxTrace + 1}
	var trace struct {
		ICAO         string              `json:"icao"`
		Registration string              `json:"r"`
		Type         string              `json:"t"`
		Timestamp    float64             `json:"timestamp"`
		Points       [][]json.RawMessage `json:"trace"`
	}
	decoder := json.NewDecoder(limited)
	if err := decoder.Decode(&trace); err != nil {
		return nil, err
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF || limited.N == 0 {
		return nil, fmt.Errorf("invalid or oversized trace payload")
	}
	hex, err := storage.Normalize(storage.Kind(provider.ByHex), trace.ICAO)
	if err != nil {
		return nil, nil // readsb also records non-ICAO addresses
	}
	matched := false
	var observations []tracking.Observation
	var callsign string
	for _, row := range trace.Points {
		if len(row) < 9 {
			return nil, fmt.Errorf("trace point has %d fields, expected at least 9", len(row))
		}
		if string(row[8]) != "null" {
			var detail struct {
				Callsign *string `json:"flight"`
			}
			if err := json.Unmarshal(row[8], &detail); err != nil {
				return nil, err
			}
			if detail.Callsign != nil {
				callsign = strings.TrimSpace(*detail.Callsign)
			}
		}
		var offset float64
		a := provider.Aircraft{Hex: hex, Registration: trace.Registration, Type: trace.Type, Callsign: callsign}
		for i, field := range []any{&offset, &a.Latitude, &a.Longitude} {
			if err := json.Unmarshal(row[i], field); err != nil {
				return nil, err
			}
		}
		seconds, fraction := math.Modf(trace.Timestamp + offset)
		at := time.Unix(int64(seconds), int64(math.Round(fraction*1e3))*int64(time.Millisecond)).UTC()
		if at.Before(start) || !at.Before(end) || a.Latitude == nil || a.Longitude == nil {
			continue
		}
		for _, r := range regions {
			if inRegion(r, a) {
				matched = true
				break
			}
		}
		a.Altitude = row[3]
		if err := json.Unmarshal(row[4], &a.Speed); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row[5], &a.Track); err != nil {
			return nil, err
		}
		observations = append(observations, tracking.Observation{
			At: at, Target: tracking.Target{Kind: provider.ByHex, Identifier: hex}, State: tracking.Observed,
			Result: &provider.Result{Source: archiveSource, RetrievedAt: retrieved, SnapshotAt: &at, Aircraft: []provider.Aircraft{a}},
		})
	}
	if !matched {
		return nil, nil
	}
	return observations, nil
}
