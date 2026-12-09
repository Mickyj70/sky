package history

import (
	"context"
	"fmt"
	"time"
)

type ReplayFrame struct {
	Record
	GapBeforeSeconds *float64 `json:"gap_before_seconds,omitempty"`
}

type ReplayPage struct {
	Collection  string        `json:"collection"`
	Since       *time.Time    `json:"since,omitempty"`
	Until       *time.Time    `json:"until,omitempty"`
	Frames      []ReplayFrame `json:"frames"`
	Attribution []Attribution `json:"attribution"`
	Limit       int           `json:"limit"`
	Offset      int           `json:"offset"`
	HasMore     bool          `json:"has_more"`
	NextOffset  *int          `json:"next_offset,omitempty"`
}

// Replay uses local encounter order and preserves the recorded observation
// unchanged. A gap is the elapsed time between two frames within the page.
func (s *Store) Replay(ctx context.Context, filter Filter, gapAfter time.Duration) (ReplayPage, error) {
	if filter.Kind == "" || filter.Identifier == "" || gapAfter <= 0 {
		return ReplayPage{}, fmt.Errorf("replay requires a saved target and positive gap threshold")
	}
	page, err := s.Query(ctx, filter)
	if err != nil {
		return ReplayPage{}, err
	}
	frames := make([]ReplayFrame, 0, len(page.Records))
	var previous time.Time
	for _, record := range page.Records {
		frame := ReplayFrame{Record: record}
		at := record.Observation.At
		if !previous.IsZero() && at.Sub(previous) > gapAfter {
			seconds := at.Sub(previous).Seconds()
			frame.GapBeforeSeconds = &seconds
		}
		frames = append(frames, frame)
		previous = at
	}
	return ReplayPage{
		Collection: page.Collection, Since: page.Since, Until: page.Until,
		Frames: frames, Attribution: page.Attribution, Limit: page.Limit,
		Offset: page.Offset, HasMore: page.HasMore, NextOffset: page.NextOffset,
	}, nil
}
