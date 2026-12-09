package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Mickyj70/sky/internal/history"
	"github.com/Mickyj70/sky/internal/provider"
	"github.com/spf13/cobra"
)

type regionAircraft struct {
	provider.Aircraft
	EncounterAt time.Time `json:"encounter_at"`
	Source      string    `json:"source"`
}

type regionDay struct {
	Region     string           `json:"region"`
	Date       string           `json:"date"`
	Timezone   string           `json:"timezone"`
	Since      time.Time        `json:"since"`
	Until      time.Time        `json:"until"`
	Collection string           `json:"collection"`
	Aircraft   []regionAircraft `json:"aircraft"`
}

func aircraftID(a provider.Aircraft) string {
	if a.Hex != "" {
		return strings.ToLower(a.Hex)
	}
	return strings.ToUpper(strings.TrimSpace(a.Registration))
}

func localRegionDay(ctx context.Context, dir string, r region, day string, now time.Time) (regionDay, error) {
	const zone = "Africa/Lagos"
	start, end, err := dayBounds(day, zone, now)
	if err != nil {
		return regionDay{}, err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return regionDay{}, err
	}
	page := regionDay{Region: r.name, Date: start.In(location).Format(time.DateOnly), Timezone: zone, Since: start, Until: end,
		Collection: "local", Aircraft: []regionAircraft{}}
	store, err := history.OpenReadOnly(ctx, dir)
	if errors.Is(err, os.ErrNotExist) {
		return page, nil
	}
	if err != nil {
		return page, err
	}
	defer store.Close()
	type key struct{ identity, callsign string }
	latest := map[key]regionAircraft{}
	err = store.Scan(ctx, &start, &end, func(record history.Record) error {
		o := record.Observation
		for _, a := range o.Result.Aircraft {
			id := aircraftID(a)
			if id == "" || !inRegion(r, a) {
				continue
			}
			k := key{id, strings.ToUpper(strings.TrimSpace(a.Callsign))}
			latest[k] = regionAircraft{a, o.At, o.Result.Source}
		}
		return nil
	})
	if err != nil {
		return page, err
	}
	for _, a := range latest {
		page.Aircraft = append(page.Aircraft, a)
	}
	slices.SortFunc(page.Aircraft, func(a, b regionAircraft) int {
		if cmp := b.EncounterAt.Compare(a.EncounterAt); cmp != 0 {
			return cmp
		}
		if cmp := strings.Compare(aircraftID(a.Aircraft), aircraftID(b.Aircraft)); cmp != 0 {
			return cmp
		}
		return strings.Compare(strings.ToUpper(a.Callsign), strings.ToUpper(b.Callsign))
	})
	return page, nil
}

func inRegion(r region, a provider.Aircraft) bool {
	return a.Latitude != nil && a.Longitude != nil && r.contains(*a.Latitude, *a.Longitude)
}

func nearbyDate(cmd *cobra.Command, asJSON bool, name, day, dataDir string, now time.Time) error {
	regions, err := nigeriaRegions()
	if err != nil {
		return &executionError{err}
	}
	r, err := nigeriaRegion(name, regions)
	if err != nil {
		return err
	}
	if _, _, err := dayBounds(day, "Africa/Lagos", now); err != nil {
		return err
	}
	dir, err := watchDirectory(cmd, dataDir)
	if err != nil {
		return err
	}
	page, err := localRegionDay(cmd.Context(), dir, r, day, now)
	if err != nil {
		return &executionError{err}
	}
	out := cmd.OutOrStdout()
	if asJSON {
		err = json.NewEncoder(out).Encode(page)
	} else {
		_, err = fmt.Fprintf(out, "%s · %s (%s) · local history\n", page.Region, page.Date, page.Timezone)
		if err == nil && len(page.Aircraft) == 0 {
			_, err = fmt.Fprintln(out, "No saved observations for this state and date. This archive contains only observations previously recorded on this machine.")
		}
		if err == nil && len(page.Aircraft) > 0 {
			for _, a := range page.Aircraft {
				if _, err = fmt.Fprintf(out, "%s  %s  %s  %s  %s\n", a.EncounterAt.Format(time.RFC3339), terminalText(a.Registration), terminalText(a.Hex), terminalText(a.Callsign), terminalText(a.Source)); err != nil {
					break
				}
			}
		}
	}
	if err != nil {
		return &executionError{err}
	}
	return nil
}
