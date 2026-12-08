package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/storage"
	"github.com/spf13/cobra"
)

func replayCommand(asJSON *bool) *cobra.Command {
	var dataDir, registration, hex, since, until string
	var filter history.Filter
	var gapAfter time.Duration
	var play bool
	var speed float64
	cmd := &cobra.Command{Use: "replay", Short: "Inspect a saved aircraft's local observation timeline", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags := cmd.Flags()
			if flags.Changed("registration") == flags.Changed("hex") {
				return fmt.Errorf("set exactly one of --registration or --hex")
			}
			request := filter
			request.Kind, request.Identifier = storage.Registration, registration
			if flags.Changed("hex") {
				request.Kind, request.Identifier = storage.Hex, hex
			}
			if play && *asJSON {
				return fmt.Errorf("--play requires terminal output")
			}
			if !play && flags.Changed("speed") {
				return fmt.Errorf("--speed requires --play")
			}
			if !(speed >= minReplaySpeed && speed <= maxReplaySpeed) {
				return fmt.Errorf("speed must be between %g and %g", minReplaySpeed, maxReplaySpeed)
			}
			if gapAfter <= 0 {
				return fmt.Errorf("gap-after must be positive")
			}
			now := time.Now().UTC()
			var err error
			if flags.Changed("since") {
				request.Since, err = historyBound(since, now, true)
				if err != nil {
					return err
				}
			}
			if flags.Changed("until") {
				request.Until, err = historyBound(until, now, false)
				if err != nil {
					return err
				}
			}
			request, err = request.Validate()
			if err != nil {
				return err
			}
			dir, err := watchDirectory(cmd, dataDir)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			store, err := history.OpenReadOnly(ctx, dir)
			if errors.Is(err, os.ErrNotExist) {
				return &executionError{fmt.Errorf("no local history archive; record observations before replaying")}
			}
			if err != nil {
				return &executionError{err}
			}
			defer store.Close()
			page, err := store.Replay(ctx, request, gapAfter)
			if err != nil {
				return &executionError{err}
			}
			if play {
				return playReplay(cmd, page, speed)
			}
			var out bytes.Buffer
			if *asJSON {
				err = json.NewEncoder(&out).Encode(page)
			} else {
				err = replayTable(&out, page)
			}
			if err != nil {
				return &executionError{err}
			}
			if _, err := cmd.OutOrStdout().Write(out.Bytes()); err != nil {
				return &executionError{err}
			}
			return nil
		}}
	cmd.Flags().StringVar(&dataDir, "data-dir", "", "History data directory")
	cmd.Flags().StringVar(&registration, "registration", "", "Saved aircraft registration")
	cmd.Flags().StringVar(&hex, "hex", "", "Saved ICAO hexadecimal identifier")
	cmd.Flags().StringVar(&since, "since", "", "Inclusive encounter bound: RFC3339 or a positive duration")
	cmd.Flags().StringVar(&until, "until", "", "Exclusive encounter bound: RFC3339")
	cmd.Flags().DurationVar(&gapAfter, "gap-after", 10*time.Minute, "Mark longer intervals between frames as gaps")
	cmd.Flags().IntVar(&filter.Limit, "limit", 100, "Maximum frames to show")
	cmd.Flags().IntVar(&filter.Offset, "offset", 0, "Frames to skip in encounter order")
	cmd.Flags().BoolVar(&play, "play", false, "Open the interactive offline player")
	cmd.Flags().Float64Var(&speed, "speed", 1, "Initial playback multiplier (0.25–64) when using --play")
	return cmd
}

func replayTable(out *bytes.Buffer, page history.ReplayPage) error {
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "ENCOUNTER UTC\tSNAPSHOT UTC\tSTATE\tSOURCE\tGAP (S)")
	for _, frame := range page.Frames {
		observation := frame.Observation
		snapshot, gap := "—", "—"
		if observation.Result.SnapshotAt != nil {
			snapshot = observation.Result.SnapshotAt.Format(time.RFC3339Nano)
		}
		if frame.GapBeforeSeconds != nil {
			gap = fmt.Sprintf("%g", *frame.GapBeforeSeconds)
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", observation.At.Format(time.RFC3339Nano),
			snapshot, observation.State, terminalText(observation.Result.Source), gap)
	}
	if err := table.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(out, "%d locally recorded frame(s).\n", len(page.Frames))
	if page.NextOffset != nil {
		fmt.Fprintf(out, "Next page: --offset %d\n", *page.NextOffset)
	}
	for _, attribution := range page.Attribution {
		fmt.Fprintf(out, "Source: %s (%s) %s\n", terminalText(attribution.Source), terminalText(attribution.License), attribution.URL)
	}
	return nil
}
