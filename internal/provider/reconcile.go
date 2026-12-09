package provider

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

type AircraftEvidence struct {
	Source      string     `json:"source"`
	RetrievedAt time.Time  `json:"retrieved_at"`
	SnapshotAt  *time.Time `json:"snapshot_at,omitempty"`
	Aircraft    Aircraft   `json:"aircraft"`
}

type AircraftIdentity struct {
	Hex       string             `json:"hex"`
	Preferred AircraftEvidence   `json:"preferred"`
	Evidence  []AircraftEvidence `json:"evidence"`
	Conflicts []string           `json:"conflicts,omitempty"`
}

type Reconciliation struct {
	Matched    []AircraftIdentity `json:"matched"`
	Unresolved []AircraftEvidence `json:"unresolved"`
}

// Reconcile groups supplied observations by confirmed ICAO hex. It retains
// provenance and competing evidence instead of blending measured positions.
func Reconcile(results []Result) (Reconciliation, error) {
	type entry struct {
		evidence AircraftEvidence
		wire     []byte
	}
	groups := map[string][]entry{}
	var unresolved []entry
	for _, result := range results {
		for _, aircraft := range result.Aircraft {
			wire, err := json.Marshal(aircraft)
			if err != nil {
				return Reconciliation{}, err
			}
			item := entry{AircraftEvidence{result.Source, result.RetrievedAt, result.SnapshotAt, aircraft}, wire}
			hex := strings.ToLower(strings.TrimSpace(aircraft.Hex))
			if !hexPattern.MatchString(hex) {
				unresolved = append(unresolved, item)
				continue
			}
			groups[hex] = append(groups[hex], item)
		}
	}
	sortEntries := func(items []entry) {
		sort.Slice(items, func(i, j int) bool {
			a, b := items[i], items[j]
			left, right := evidenceTime(a.evidence), evidenceTime(b.evidence)
			if !left.Equal(right) {
				return left.After(right)
			}
			if (a.evidence.SnapshotAt != nil) != (b.evidence.SnapshotAt != nil) {
				return a.evidence.SnapshotAt != nil
			}
			if !a.evidence.RetrievedAt.Equal(b.evidence.RetrievedAt) {
				return a.evidence.RetrievedAt.After(b.evidence.RetrievedAt)
			}
			if a.evidence.Source != b.evidence.Source {
				return a.evidence.Source < b.evidence.Source
			}
			return bytes.Compare(a.wire, b.wire) < 0
		})
	}
	out := Reconciliation{Matched: []AircraftIdentity{}, Unresolved: []AircraftEvidence{}}
	for hex, items := range groups {
		sortEntries(items)
		preferred := items[0].evidence
		match := AircraftIdentity{Hex: hex, Preferred: preferred}
		registrations := make(map[string]bool)
		var position *Aircraft
		positionConflict := false
		for _, item := range items {
			evidence := item.evidence
			match.Evidence = append(match.Evidence, evidence)
			if registration := strings.ToUpper(strings.TrimSpace(evidence.Aircraft.Registration)); registration != "" {
				registrations[registration] = true
			}
			if evidenceTime(evidence).Equal(evidenceTime(preferred)) && evidence.Aircraft.Latitude != nil && evidence.Aircraft.Longitude != nil {
				if position == nil {
					position = &evidence.Aircraft
				} else if *position.Latitude != *evidence.Aircraft.Latitude || *position.Longitude != *evidence.Aircraft.Longitude {
					positionConflict = true
				}
			}
		}
		if len(registrations) > 1 {
			match.Conflicts = append(match.Conflicts, "registration")
		}
		if positionConflict {
			match.Conflicts = append(match.Conflicts, "position_at_same_time")
		}
		out.Matched = append(out.Matched, match)
	}
	sort.Slice(out.Matched, func(i, j int) bool { return out.Matched[i].Hex < out.Matched[j].Hex })
	sortEntries(unresolved)
	for _, item := range unresolved {
		out.Unresolved = append(out.Unresolved, item.evidence)
	}
	return out, nil
}

func evidenceTime(e AircraftEvidence) time.Time {
	if e.SnapshotAt != nil {
		return *e.SnapshotAt
	}
	return e.RetrievedAt
}
