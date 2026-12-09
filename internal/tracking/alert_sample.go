package tracking

import (
	"encoding/json"
	"math"
	"time"

	"github.com/Mickyj70/sky/internal/storage"
)

// AlertSample interprets a single unambiguous saved-aircraft lookup. Position
// and barometric altitude each use the age of their underlying provider data.
func AlertSample(observation Observation, maxAge time.Duration) storage.AlertSample {
	sample := storage.AlertSample{
		At: observation.At, Kind: storage.Kind(observation.Target.Kind), Identifier: observation.Target.Identifier,
	}
	result := observation.Result
	if observation.Failure != nil || result == nil || result.SnapshotAt == nil ||
		result.SnapshotAt.After(sample.At.Add(time.Second)) {
		return sample
	}
	index := -1
	for i, aircraft := range result.Aircraft {
		identifier := aircraft.Registration
		if sample.Kind == storage.Hex {
			identifier = aircraft.Hex
		}
		normalized, err := storage.Normalize(sample.Kind, identifier)
		if err != nil || normalized != sample.Identifier {
			continue
		}
		if index >= 0 {
			return sample
		}
		index = i
	}
	if index < 0 {
		return sample
	}
	aircraft := result.Aircraft[index]
	snapshotAt := *result.SnapshotAt
	if snapshotAt.After(sample.At) {
		snapshotAt = sample.At
	}
	readingTime := func(age *float64) time.Time {
		if age == nil || math.IsNaN(*age) || *age < 0 || *age > maxAge.Seconds() {
			return time.Time{}
		}
		at := snapshotAt.Add(-time.Duration(*age * float64(time.Second)))
		if sample.At.Sub(at) > maxAge {
			return time.Time{}
		}
		return at
	}
	if at := readingTime(aircraft.PositionSeen); !at.IsZero() && aircraft.Latitude != nil && aircraft.Longitude != nil {
		sample.Position = &storage.AlertPosition{At: at, Latitude: *aircraft.Latitude, Longitude: *aircraft.Longitude}
	}
	if at := readingTime(aircraft.Seen); !at.IsZero() && len(aircraft.Altitude) != 0 {
		var altitude *float64
		if json.Unmarshal(aircraft.Altitude, &altitude) == nil && altitude != nil {
			sample.Altitude = &storage.AlertAltitude{At: at, Feet: *altitude}
		}
	}
	return sample
}
