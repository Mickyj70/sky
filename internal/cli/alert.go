package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/Mickyj70/sky/internal/storage"
	"github.com/spf13/cobra"
)

func alertCommand(asJSON *bool) *cobra.Command {
	var dataDir string
	root := &cobra.Command{Use: "alert", Short: "Manage observed geofence and altitude alerts"}
	root.PersistentFlags().StringVar(&dataDir, "data-dir", "", "Alert and daemon data directory")
	open := func(cmd *cobra.Command, create bool) (*storage.AlertStore, error) {
		dir, err := watchDirectory(cmd, dataDir)
		if err != nil {
			return nil, err
		}
		store, err := storage.OpenAlerts(cmd.Context(), dir, create)
		if err != nil {
			return nil, &executionError{err}
		}
		return store, nil
	}
	output := func(cmd *cobra.Command, value any, plain func() error) error {
		var err error
		if *asJSON {
			err = json.NewEncoder(cmd.OutOrStdout()).Encode(value)
		} else {
			err = plain()
		}
		if err != nil {
			return &executionError{err}
		}
		return nil
	}

	var registration, hex string
	var circle storage.AlertCircle
	var altitude float64
	var maxGap time.Duration
	create := &cobra.Command{Use: "create NAME", Short: "Save a circular geofence or altitude threshold", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			rule := storage.AlertRule{Name: args[0], Kind: storage.Registration, Identifier: registration, MaxGap: maxGap}
			if flags.Changed("registration") == flags.Changed("hex") {
				return fmt.Errorf("set exactly one of --registration or --hex")
			}
			if flags.Changed("hex") {
				rule.Kind, rule.Identifier = storage.Hex, hex
			}
			if flags.Changed("lat") || flags.Changed("lon") || flags.Changed("radius-km") {
				if !flags.Changed("lat") || !flags.Changed("lon") || !flags.Changed("radius-km") {
					return fmt.Errorf("a circle requires --lat, --lon and --radius-km")
				}
				rule.Circle = &circle
			}
			if flags.Changed("altitude-ft") {
				rule.AltitudeFT = &altitude
			}
			if err := rule.Normalize(); err != nil {
				return err
			}
			store, err := open(cmd, true)
			if err != nil {
				return err
			}
			defer store.Close()
			saved, err := store.Create(cmd.Context(), rule)
			if err != nil {
				return &executionError{err}
			}
			return output(cmd, saved, func() error {
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "Saved alert %d: %s\n", saved.ID, saved.Name)
				return err
			})
		}}
	create.Flags().StringVar(&registration, "registration", "", "Saved aircraft registration")
	create.Flags().StringVar(&hex, "hex", "", "Saved ICAO hexadecimal identifier")
	create.Flags().Float64Var(&circle.Latitude, "lat", 0, "Circle center latitude in degrees")
	create.Flags().Float64Var(&circle.Longitude, "lon", 0, "Circle center longitude in degrees")
	create.Flags().Float64Var(&circle.RadiusKM, "radius-km", 0, "Circle radius in kilometres")
	create.Flags().Float64Var(&altitude, "altitude-ft", 0, "Barometric altitude threshold in feet")
	create.Flags().DurationVar(&maxGap, "max-gap", 10*time.Minute, "Maximum time between readings that can establish a transition")

	list := &cobra.Command{Use: "list", Short: "List saved alert rules", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rules := []storage.SavedAlert{}
			store, err := open(cmd, false)
			if err != nil {
				return err
			}
			if store != nil {
				defer store.Close()
				rules, err = store.List(cmd.Context())
				if err != nil {
					return &executionError{err}
				}
			}
			return output(cmd, rules, func() error {
				if len(rules) == 0 {
					_, err := fmt.Fprintln(cmd.OutOrStdout(), "No alert rules saved.")
					return err
				}
				for _, rule := range rules {
					condition := ""
					if rule.Circle != nil {
						condition = fmt.Sprintf("%.3g km from %.5f, %.5f", rule.Circle.RadiusKM, rule.Circle.Latitude, rule.Circle.Longitude)
					} else {
						condition = fmt.Sprintf("altitude threshold %g ft", *rule.AltitudeFT)
					}
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%d  %s  %s  %s\n", rule.ID, rule.Name, rule.Identifier, condition); err != nil {
						return err
					}
				}
				return nil
			})
		}}

	remove := &cobra.Command{Use: "remove ID", Short: "Remove an alert rule and retain its inbox events", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil || id <= 0 {
				return fmt.Errorf("alert ID must be a positive integer")
			}
			store, err := open(cmd, false)
			if err != nil {
				return err
			}
			var removed bool
			if store != nil {
				defer store.Close()
				removed, err = store.Remove(cmd.Context(), id)
				if err != nil {
					return &executionError{err}
				}
			}
			return output(cmd, map[string]any{"id": id, "removed": removed}, func() error {
				message := "Alert rule already absent."
				if removed {
					message = "Alert rule removed."
				}
				_, err := fmt.Fprintln(cmd.OutOrStdout(), message)
				return err
			})
		}}

	var after int64
	var limit int
	events := &cobra.Command{Use: "events", Short: "Read the local alert inbox in delivery order", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if after < 0 || limit < 1 || limit > 1000 {
				return fmt.Errorf("after must be nonnegative and limit must be between 1 and 1000")
			}
			inbox := []storage.AlertEvent{}
			store, err := open(cmd, false)
			if err != nil {
				return err
			}
			if store != nil {
				defer store.Close()
				inbox, err = store.Events(cmd.Context(), after, limit)
				if err != nil {
					return &executionError{err}
				}
			}
			return output(cmd, inbox, func() error {
				if len(inbox) == 0 {
					_, err := fmt.Fprintln(cmd.OutOrStdout(), "No alert events.")
					return err
				}
				for _, event := range inbox {
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%d  %s  %s  %s  %s\n", event.ID, event.ObservedAt.Format(time.RFC3339), event.Identifier, event.Type, event.RuleName); err != nil {
						return err
					}
				}
				return nil
			})
		}}
	events.Flags().Int64Var(&after, "after", 0, "Return events after this inbox ID")
	events.Flags().IntVar(&limit, "limit", 100, "Maximum events to return")
	root.AddCommand(create, list, remove, events)
	return root
}
