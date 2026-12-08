package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/spf13/cobra"
)

func analyticsCommand(asJSON *bool) *cobra.Command {
	var dataDir, since, until string
	cmd := &cobra.Command{Use: "analytics", Short: "Summarize locally recorded traffic by position, altitude, and callsign prefix", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			now := time.Now().UTC()
			var start, end *time.Time
			var err error
			if cmd.Flags().Changed("since") {
				start, err = historyBound(since, now, true)
				if err != nil {
					return err
				}
			}
			if cmd.Flags().Changed("until") {
				end, err = historyBound(until, now, false)
				if err != nil {
					return err
				}
			}
			if start != nil && end != nil && !start.Before(*end) {
				return fmt.Errorf("since must be before until")
			}
			dir, err := watchDirectory(cmd, dataDir)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			store, err := history.OpenReadOnly(ctx, dir)
			if errors.Is(err, os.ErrNotExist) {
				return &executionError{fmt.Errorf("no local history archive; record observations before running analytics")}
			}
			if err != nil {
				return &executionError{err}
			}
			defer store.Close()
			summary, err := store.Summarize(ctx, start, end)
			if err != nil {
				return &executionError{err}
			}
			var out bytes.Buffer
			if *asJSON {
				if err := json.NewEncoder(&out).Encode(summary); err != nil {
					return &executionError{err}
				}
			} else {
				renderAnalytics(&out, summary)
			}
			if _, err := cmd.OutOrStdout().Write(out.Bytes()); err != nil {
				return &executionError{err}
			}
			return nil
		}}
	cmd.Flags().StringVar(&dataDir, "data-dir", "", "History data directory")
	cmd.Flags().StringVar(&since, "since", "", "Inclusive encounter bound: RFC3339 or a positive duration")
	cmd.Flags().StringVar(&until, "until", "", "Exclusive encounter bound: RFC3339")
	return cmd
}

func renderAnalytics(out *bytes.Buffer, summary history.Summary) {
	fmt.Fprintf(out, "%d local records · %d aircraft samples · %d distinct ICAO hex identifiers\n",
		summary.Records, summary.AircraftSamples, summary.DistinctAircraft)
	fmt.Fprintln(out, "\nRecorded positions by 1° cell (southwest corner)")
	for _, cell := range summary.PositionGrid[:min(10, len(summary.PositionGrid))] {
		fmt.Fprintf(out, "  %d°, %d°  %d\n", cell.LatitudeMin, cell.LongitudeMin, cell.Positions)
	}
	if len(summary.PositionGrid) > 10 {
		fmt.Fprintf(out, "  First 10 of %d cells; use --json for the full grid.\n", len(summary.PositionGrid))
	}
	fmt.Fprintln(out, "\nBarometric altitude bands (ft)")
	for _, key := range slices.Sorted(maps.Keys(summary.AltitudeBands)) {
		fmt.Fprintf(out, "  %s  %d\n", key, summary.AltitudeBands[key])
	}
	fmt.Fprintln(out, "\nObserved callsign prefixes")
	for _, key := range slices.Sorted(maps.Keys(summary.CallsignPrefixes)) {
		fmt.Fprintf(out, "  %s  %d\n", key, summary.CallsignPrefixes[key])
	}
	for _, attribution := range summary.Attribution {
		fmt.Fprintf(out, "Source: %s (%s) %s\n", terminalText(attribution.Source), terminalText(attribution.License), attribution.URL)
	}
}
