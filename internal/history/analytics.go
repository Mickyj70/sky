package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Mickyj70/sky/internal/storage"
)

const maxSummaryRecords = 50000
const maxSummarySamples = 200000

var operatorPrefix = regexp.MustCompile(`^[A-Z]{3}[0-9]`)

type PositionCell struct {
	LatitudeMin  int `json:"latitude_min"`
	LongitudeMin int `json:"longitude_min"`
	Positions    int `json:"positions"`
}

type Summary struct {
	Collection       string         `json:"collection"`
	Since            *time.Time     `json:"since,omitempty"`
	Until            *time.Time     `json:"until,omitempty"`
	Records          int            `json:"records"`
	AircraftSamples  int            `json:"aircraft_samples"`
	DistinctAircraft int            `json:"distinct_aircraft"`
	PositionGrid     []PositionCell `json:"position_grid"`
	AltitudeBands    map[string]int `json:"altitude_bands"`
	CallsignPrefixes map[string]int `json:"callsign_prefixes"`
	Attribution      []Attribution  `json:"attribution"`
}

// Summarize aggregates a consistent local encounter window. Repeated captures
// of a provider snapshot and ICAO hex contribute one aircraft sample.
func (s *Store) Summarize(ctx context.Context, since, until *time.Time) (Summary, error) {
	filter, err := (Filter{Since: since, Until: until, Limit: 1}).Validate()
	if err != nil {
		return Summary{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Summary{}, err
	}
	defer tx.Rollback()
	if err := validate(ctx, tx); err != nil {
		return Summary{}, err
	}
	where, args := filter.where()
	args = append(args, maxSummaryRecords+1)
	rows, err := tx.QueryContext(ctx, "SELECT key,kind,identifier,source,at_ns,payload FROM observations"+where+" ORDER BY at_ns,key LIMIT ?", args...)
	if err != nil {
		return Summary{}, err
	}
	defer rows.Close()

	summary := Summary{
		Collection: "local", Since: since, Until: until, PositionGrid: []PositionCell{},
		AltitudeBands: make(map[string]int), CallsignPrefixes: make(map[string]int), Attribution: []Attribution{},
	}
	type sampleKey struct {
		source, hex string
		stamp       time.Time
	}
	type cell struct{ latitude, longitude int }
	seen := make(map[sampleKey]bool)
	aircraftSeen := make(map[string]bool)
	cells := make(map[cell]int)
	sources := make(map[string]bool)
	for rows.Next() {
		summary.Records++
		if summary.Records > maxSummaryRecords {
			return Summary{}, fmt.Errorf("analytics window contains more than %d records; narrow --since or --until", maxSummaryRecords)
		}
		record, _, err := scanRecord(rows)
		if err != nil {
			return Summary{}, err
		}
		result := record.Observation.Result
		stamp := result.RetrievedAt.UTC()
		if result.SnapshotAt != nil {
			stamp = result.SnapshotAt.UTC()
		}
		sources[result.Source] = true
		for _, aircraft := range result.Aircraft {
			hex, err := storage.Normalize(storage.Hex, aircraft.Hex)
			if err != nil {
				continue
			}
			key := sampleKey{result.Source, hex, stamp}
			if seen[key] {
				continue
			}
			if len(seen) >= maxSummarySamples {
				return Summary{}, fmt.Errorf("analytics window contains more than %d unique samples; narrow --since or --until", maxSummarySamples)
			}
			seen[key], aircraftSeen[hex] = true, true
			if lat, lon := aircraft.Latitude, aircraft.Longitude; lat != nil && lon != nil &&
				*lat >= -90 && *lat <= 90 && *lon >= -180 && *lon <= 180 {
				cells[cell{min(89, int(math.Floor(*lat))), min(179, int(math.Floor(*lon)))}]++
			}
			summary.AltitudeBands[altitudeBand(aircraft.Altitude)]++
			prefix := "unknown"
			callsign := strings.ToUpper(strings.TrimSpace(aircraft.Callsign))
			if operatorPrefix.MatchString(callsign) {
				prefix = callsign[:3]
			}
			summary.CallsignPrefixes[prefix]++
		}
	}
	if err := rows.Err(); err != nil {
		return Summary{}, err
	}
	if err := rows.Close(); err != nil {
		return Summary{}, err
	}
	if err := tx.Commit(); err != nil {
		return Summary{}, err
	}
	summary.AircraftSamples, summary.DistinctAircraft = len(seen), len(aircraftSeen)
	for origin, positions := range cells {
		summary.PositionGrid = append(summary.PositionGrid, PositionCell{origin.latitude, origin.longitude, positions})
	}
	sort.Slice(summary.PositionGrid, func(i, j int) bool {
		a, b := summary.PositionGrid[i], summary.PositionGrid[j]
		if a.Positions != b.Positions {
			return a.Positions > b.Positions
		}
		if a.LatitudeMin != b.LatitudeMin {
			return a.LatitudeMin < b.LatitudeMin
		}
		return a.LongitudeMin < b.LongitudeMin
	})
	for source := range sources {
		summary.Attribution = append(summary.Attribution, SourceAttribution(source))
	}
	sort.Slice(summary.Attribution, func(i, j int) bool {
		return summary.Attribution[i].Source < summary.Attribution[j].Source
	})
	return summary, nil
}

func altitudeBand(raw json.RawMessage) string {
	if string(raw) == `"ground"` {
		return "ground"
	}
	var feet *float64
	if json.Unmarshal(raw, &feet) != nil || feet == nil {
		return "unknown"
	}
	switch {
	case *feet < 0:
		return "below_0"
	case *feet < 10000:
		return "0_to_9999"
	case *feet < 20000:
		return "10000_to_19999"
	case *feet < 30000:
		return "20000_to_29999"
	case *feet < 40000:
		return "30000_to_39999"
	default:
		return "40000_or_above"
	}
}
