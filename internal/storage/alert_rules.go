package storage

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
)

type AlertCircle struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	RadiusKM  float64 `json:"radius_km"`
}

type AlertRule struct {
	Name       string        `json:"name"`
	Kind       Kind          `json:"target_kind"`
	Identifier string        `json:"target"`
	Circle     *AlertCircle  `json:"circle,omitempty"`
	AltitudeFT *float64      `json:"altitude_ft,omitempty"`
	MaxGap     time.Duration `json:"max_gap_ns"`
}

type SavedAlert struct {
	ID int64 `json:"id"`
	AlertRule
}

type AlertPosition struct {
	At                  time.Time
	Latitude, Longitude float64
}

type AlertAltitude struct {
	At   time.Time
	Feet float64
}

type AlertSample struct {
	At         time.Time
	Kind       Kind
	Identifier string
	Position   *AlertPosition
	Altitude   *AlertAltitude
}

func validNumber(value, low, high float64) bool {
	return value >= low && value <= high
}

func (r *AlertRule) Normalize() error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || len(r.Name) > 120 || strings.ContainsFunc(r.Name, unicode.IsControl) {
		return fmt.Errorf("alert name must contain 1 to 120 bytes of text")
	}
	identifier, err := Normalize(r.Kind, r.Identifier)
	if err != nil {
		return err
	}
	r.Identifier = identifier
	if r.MaxGap <= 0 {
		return fmt.Errorf("max-gap must be positive")
	}
	if (r.Circle == nil) == (r.AltitudeFT == nil) {
		return fmt.Errorf("set exactly one circle or altitude threshold")
	}
	if c := r.Circle; c != nil && (!validNumber(c.Latitude, -90, 90) ||
		!validNumber(c.Longitude, -180, 180) || !validNumber(c.RadiusKM, 0.001, 20000)) {
		return fmt.Errorf("circle requires valid coordinates and radius from 0.001 to 20000 km")
	}
	if a := r.AltitudeFT; a != nil && !validNumber(*a, -2000, 100000) {
		return fmt.Errorf("altitude threshold must be between -2000 and 100000 ft")
	}
	return nil
}

func (r AlertRule) evaluate(sample AlertSample) (bool, time.Time, string) {
	if c := r.Circle; c != nil {
		p := sample.Position
		if p == nil || !validNumber(p.Latitude, -90, 90) || !validNumber(p.Longitude, -180, 180) {
			return false, time.Time{}, ""
		}
		inside := distanceKM(c.Latitude, c.Longitude, p.Latitude, p.Longitude) <= c.RadiusKM
		if inside {
			return true, p.At, "region_entered"
		}
		return false, p.At, "region_exited"
	}
	a := sample.Altitude
	if a == nil || !validNumber(a.Feet, -2000, 100000) {
		return false, time.Time{}, ""
	}
	if a.Feet >= *r.AltitudeFT {
		return true, a.At, "altitude_at_or_above"
	}
	return false, a.At, "altitude_below"
}

// distanceKM computes great-circle distance, including across the antimeridian.
func distanceKM(lat1, lon1, lat2, lon2 float64) float64 {
	const radians = math.Pi / 180
	const earthRadiusKM = 6371.0088
	dlat, dlon := (lat2-lat1)*radians/2, (lon2-lon1)*radians/2
	a := math.Pow(math.Sin(dlat), 2) + math.Cos(lat1*radians)*math.Cos(lat2*radians)*math.Pow(math.Sin(dlon), 2)
	return 2 * earthRadiusKM * math.Asin(math.Sqrt(min(1, a)))
}
