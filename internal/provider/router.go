package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

type Capabilities struct {
	Name    string      `json:"name"`
	Queries []QueryKind `json:"queries"`
	License string      `json:"license"`
	DataURL string      `json:"data_url,omitempty"`
}

type Adapter struct {
	Capabilities
	Source Source
}

type AdapterStatus struct {
	Capabilities
	Requests  int        `json:"requests"`
	Failures  int        `json:"failures"`
	LastError ErrorKind  `json:"last_error,omitempty"`
	RetryAt   *time.Time `json:"retry_at,omitempty"`
}

type routeState struct {
	adapter            Adapter
	requests, failures int
	lastError          ErrorKind
	retryAt            time.Time
}

type Router struct {
	mu        sync.Mutex
	adapters  []routeState
	preferred map[QueryKind]int
	now       func() time.Time
}

func NewRouter(adapters ...Adapter) (*Router, error) {
	if len(adapters) == 0 {
		return nil, fmt.Errorf("at least one provider adapter is required")
	}
	states := make([]routeState, 0, len(adapters))
	names := make(map[string]bool, len(adapters))
	for _, adapter := range adapters {
		adapter.Name = strings.TrimSpace(adapter.Name)
		if adapter.Name == "" || names[adapter.Name] || adapter.Source == nil || len(adapter.Queries) == 0 || strings.TrimSpace(adapter.License) == "" {
			return nil, fmt.Errorf("provider adapters require unique names, a source, supported queries and data terms")
		}
		names[adapter.Name] = true
		adapter.Queries = slices.Clone(adapter.Queries)
		for _, kind := range adapter.Queries {
			switch kind {
			case ByRegistration, ByHex, ByCallsign, Nearby:
			default:
				return nil, fmt.Errorf("unsupported query capability %q for %s", kind, adapter.Name)
			}
		}
		states = append(states, routeState{adapter: adapter})
	}
	return &Router{adapters: states, preferred: make(map[QueryKind]int), now: time.Now}, nil
}

// ADSBLolRouter configures the only live adapter bundled with Sky.
func ADSBLolRouter(client *Client) *Router {
	return &Router{
		adapters: []routeState{{adapter: Adapter{
			Capabilities: Capabilities{
				Name: "adsb.lol", Queries: []QueryKind{ByRegistration, ByHex, ByCallsign, Nearby},
				License: "ODbL 1.0", DataURL: "https://www.adsb.lol/docs/open-data/api",
			},
			Source: client,
		}}},
		preferred: make(map[QueryKind]int), now: time.Now,
	}
}

// Status reports local request accounting and cooldowns without network IO.
func (r *Router) Status() []AdapterStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	status := make([]AdapterStatus, 0, len(r.adapters))
	for _, state := range r.adapters {
		item := AdapterStatus{Capabilities: state.adapter.Capabilities, Requests: state.requests, Failures: state.failures, LastError: state.lastError}
		item.Queries = slices.Clone(item.Queries)
		if state.retryAt.After(r.now()) {
			retryAt := state.retryAt
			item.RetryAt = &retryAt
		}
		status = append(status, item)
	}
	return status
}

// Lookup dispatches at most once. A failed request rotates the next logical
// lookup to a compatible adapter; it never spends a second scheduler unit.
func (r *Router) Lookup(ctx context.Context, query Query) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	r.mu.Lock()
	now := r.now()
	start := r.preferred[query.Kind]
	selected, eligible := -1, 0
	var earliest time.Time
	for offset := range r.adapters {
		index := (start + offset) % len(r.adapters)
		state := &r.adapters[index]
		if !slices.Contains(state.adapter.Queries, query.Kind) {
			continue
		}
		eligible++
		if !state.retryAt.After(now) || len(r.adapters) == 1 {
			if selected < 0 {
				selected = index
			}
		} else if earliest.IsZero() || state.retryAt.Before(earliest) {
			earliest = state.retryAt
		}
	}
	if selected < 0 {
		r.mu.Unlock()
		if eligible == 0 {
			return Result{}, &Error{Kind: Rejected, Message: fmt.Sprintf("no configured provider supports %s lookup", query.Kind)}
		}
		return Result{}, &Error{Kind: RateLimited, RetryAt: &earliest, Message: "compatible providers are cooling down"}
	}
	state := &r.adapters[selected]
	state.requests++
	adapter := state.adapter
	r.preferred[query.Kind] = selected
	r.mu.Unlock()

	result, err := adapter.Source.Lookup(ctx, query)
	if err == nil && result.Source != adapter.Name {
		err = &Error{Kind: InvalidResponse, Message: fmt.Sprintf("%s returned an inconsistent source identity", adapter.Name)}
		result = Result{}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	state.lastError = ""
	if err == nil {
		return result, nil
	}
	state.failures++
	var failure *Error
	if !errors.As(err, &failure) {
		return result, err
	}
	state.lastError = failure.Kind
	if !failure.Retryable() {
		return result, err
	}
	completed := r.now()
	until := completed.Add(time.Second)
	if failure.RetryAt != nil && failure.RetryAt.After(until) {
		until = *failure.RetryAt
	}
	if until.After(state.retryAt) {
		state.retryAt = until
	}
	if eligible == 1 {
		return result, err
	}

	r.preferred[query.Kind] = (selected + 1) % len(r.adapters)
	// Keep the upstream deadline in provider health. Report the earliest
	// compatible deadline to the scheduler, or let it apply ordinary backoff
	// when another compatible adapter is already available.
	next := state.retryAt
	for index, candidate := range r.adapters {
		if index == selected || !slices.Contains(candidate.adapter.Queries, query.Kind) {
			continue
		}
		if !candidate.retryAt.After(completed) {
			next = time.Time{}
			break
		}
		if candidate.retryAt.Before(next) {
			next = candidate.retryAt
		}
	}
	if next.IsZero() && failure.RetryAt == nil || failure.RetryAt != nil && next.Equal(*failure.RetryAt) {
		return result, err
	}
	routed := *failure
	routed.RetryAt = nil
	if !next.IsZero() {
		routed.RetryAt = &next
	}
	routed.Cause = err
	return result, &routed
}
