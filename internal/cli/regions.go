package cli

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Mickyj70/sky/internal/provider"
)

//go:embed geodata/nigeria-adm1.json
var nigeriaBoundaryData []byte

type coordinate [2]float64
type polygon [][]coordinate

type region struct {
	name                           string
	polygons                       []polygon
	minLat, maxLat, minLon, maxLon float64
}

func nigeriaRegions() ([]region, error) {
	var geometry map[string][]polygon
	if err := json.Unmarshal(nigeriaBoundaryData, &geometry); err != nil {
		return nil, err
	}
	regions := make([]region, 0, len(geometry))
	for name, polygons := range geometry {
		r := region{name: name, polygons: polygons, minLat: 90, maxLat: -90, minLon: 180, maxLon: -180}
		for _, p := range polygons {
			for _, ring := range p {
				for _, c := range ring {
					r.minLat, r.maxLat = min(r.minLat, c[1]), max(r.maxLat, c[1])
					r.minLon, r.maxLon = min(r.minLon, c[0]), max(r.maxLon, c[0])
				}
			}
		}
		regions = append(regions, r)
	}
	sort.Slice(regions, func(i, j int) bool { return regions[i].name < regions[j].name })
	return regions, nil
}

func nigeriaRegion(name string, regions []region) (region, error) {
	query := strings.ToLower(strings.Join(strings.Fields(name), " "))
	switch query {
	case "abuja", "fct", "abv", "federal capital territory":
		query = "abuja (fct)"
	case "los":
		query = "lagos"
	}
	query = strings.TrimSuffix(query, " state")
	for _, r := range regions {
		if strings.EqualFold(r.name, query) {
			return r, nil
		}
	}
	return region{}, fmt.Errorf("unknown Nigerian state or FCT %q", name)
}

func (r region) contains(lat, lon float64) bool {
	if lat < r.minLat || lat > r.maxLat || lon < r.minLon || lon > r.maxLon {
		return false
	}
	for _, p := range r.polygons {
		if len(p) == 0 || !inRing(lat, lon, p[0]) {
			continue
		}
		inHole := false
		for _, hole := range p[1:] {
			if inRing(lat, lon, hole) {
				inHole = true
				break
			}
		}
		if !inHole {
			return true
		}
	}
	return false
}

func inRing(lat, lon float64, ring []coordinate) bool {
	inside := false
	for i, a := range ring {
		b := ring[(i+1)%len(ring)]
		cross := (lon-a[0])*(b[1]-a[1]) - (lat-a[1])*(b[0]-a[0])
		if math.Abs(cross) < 1e-10 && lon >= min(a[0], b[0]) && lon <= max(a[0], b[0]) &&
			lat >= min(a[1], b[1]) && lat <= max(a[1], b[1]) {
			return true
		}
		if (a[1] > lat) != (b[1] > lat) && lon < (b[0]-a[0])*(lat-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	return inside
}

func (r region) liveQuery() provider.Query {
	return provider.Query{Kind: provider.Nearby, Latitude: (r.minLat + r.maxLat) / 2, Longitude: (r.minLon + r.maxLon) / 2,
		RadiusKM: math.Ceil(112*math.Hypot(r.maxLat-r.minLat, r.maxLon-r.minLon)/2) + 1}
}
