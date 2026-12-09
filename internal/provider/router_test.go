package provider

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

type fixtureSource func(context.Context, Query) (Result, error)

func (f fixtureSource) Lookup(ctx context.Context, q Query) (Result, error) {
	return f(ctx, q)
}

func TestRouterFailsOverWithoutExtraRequests(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	retryA := now.Add(time.Minute)
	retryB := now.Add(30 * time.Second)
	firstCalls, secondCalls := 0, 0
	first := Adapter{Capabilities: Capabilities{Name: "fixture-a", Queries: []QueryKind{ByHex}, License: "synthetic"},
		Source: fixtureSource(func(context.Context, Query) (Result, error) {
			firstCalls++
			if firstCalls == 1 {
				return Result{}, &Error{Kind: RateLimited, RetryAt: &retryA}
			}
			return Result{Source: "fixture-a"}, nil
		})}
	second := Adapter{Capabilities: Capabilities{Name: "fixture-b", Queries: []QueryKind{ByHex, ByRegistration}, License: "synthetic"},
		Source: fixtureSource(func(context.Context, Query) (Result, error) {
			secondCalls++
			if secondCalls == 1 {
				return Result{}, &Error{Kind: RateLimited, RetryAt: &retryB}
			}
			return Result{Source: "fixture-b"}, nil
		})}
	router, err := NewRouter(first, second)
	if err != nil {
		t.Fatal(err)
	}
	router.now = func() time.Time { return now }
	ctx := context.Background()
	query := Query{Kind: ByHex, Identifier: "abc123"}
	_, err = router.Lookup(ctx, query)
	var failure *Error
	if !errors.As(err, &failure) || failure.RetryAt != nil || firstCalls != 1 || secondCalls != 0 {
		t.Fatalf("first attempt changed budget or aggregate deadline: %v %+v", err, failure)
	}
	_, err = router.Lookup(ctx, query)
	if !errors.As(err, &failure) || failure.RetryAt == nil || !failure.RetryAt.Equal(retryB) {
		t.Fatalf("second attempt lost its deadline: %v %+v", err, failure)
	}
	_, err = router.Lookup(ctx, query)
	if !errors.As(err, &failure) || failure.RetryAt == nil || !failure.RetryAt.Equal(retryB) ||
		firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("cooling adapters made a request: %v %+v", err, failure)
	}
	now = retryB
	result, err := router.Lookup(ctx, Query{Kind: ByRegistration, Identifier: "G-TEST"})
	if err != nil || result.Source != "fixture-b" || secondCalls != 2 {
		t.Fatalf("wrong compatible provider after cooldown: %+v %v", result, err)
	}
	now = retryA
	result, err = router.Lookup(ctx, query)
	if err != nil || result.Source != "fixture-a" || firstCalls != 2 {
		t.Fatalf("wrong recovered provider: %+v %v", result, err)
	}
	status := router.Status()
	if len(status) != 2 || status[0].Requests != 2 || status[0].Failures != 1 || status[1].Requests != 2 {
		t.Fatalf("incorrect provider accounting: %+v", status)
	}
}

func TestReconcilePreservesProvenanceAndConflicts(t *testing.T) {
	old := time.Unix(1000, 0).UTC()
	now := old.Add(time.Second)
	zero, one := 0.0, 1.0
	a := Result{Source: "fixture-a", RetrievedAt: now, SnapshotAt: &now, Aircraft: []Aircraft{
		{Hex: "ABC123", Registration: "G-AAA", Latitude: &zero, Longitude: &zero},
	}}
	b := Result{Source: "fixture-b", RetrievedAt: now, SnapshotAt: &now, Aircraft: []Aircraft{
		{Hex: "abc123", Registration: "G-BBB", Latitude: &one, Longitude: &zero},
		{Hex: "~abcdef", Registration: "G-UNKNOWN"},
	}}
	c := Result{Source: "fixture-c", RetrievedAt: now, SnapshotAt: &old, Aircraft: []Aircraft{
		{Hex: "abc123", Registration: "G-AAA", Latitude: &one, Longitude: &one},
	}}
	summary, err := Reconcile([]Result{c, b, a})
	reversed, secondErr := Reconcile([]Result{a, b, c})
	if err != nil || secondErr != nil || !reflect.DeepEqual(summary, reversed) {
		t.Fatalf("resolution changed with input order: %+v %+v %v %v", summary, reversed, err, secondErr)
	}
	if len(summary.Matched) != 1 || len(summary.Unresolved) != 1 {
		t.Fatalf("expected one matched and one unresolved identity: %+v", summary)
	}
	match := summary.Matched[0]
	if match.Hex != "abc123" || match.Preferred.Source != "fixture-a" || len(match.Evidence) != 3 ||
		!reflect.DeepEqual(match.Conflicts, []string{"registration", "position_at_same_time"}) {
		t.Fatalf("unexpected evidence or conflicts: %+v", match)
	}
}

func TestRouterSingleAdapterKeepsCompatibilityAndRejectsFalseProvenance(t *testing.T) {
	retry := time.Unix(5000, 0).UTC()
	original := &Error{Kind: RateLimited, StatusCode: 429, RetryAt: &retry}
	attempts := 0
	router, err := NewRouter(Adapter{
		Capabilities: Capabilities{Name: "fixture", Queries: []QueryKind{ByHex}, License: "synthetic"},
		Source: fixtureSource(func(context.Context, Query) (Result, error) {
			attempts++
			if attempts == 1 {
				return Result{}, original
			}
			return Result{Source: "another-source"}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	router.now = func() time.Time { return retry.Add(-time.Minute) }
	ctx := context.Background()
	_, err = router.Lookup(ctx, Query{Kind: Nearby})
	if err == nil || attempts != 0 {
		t.Fatalf("unsupported query touched provider: attempts=%d error=%v", attempts, err)
	}
	query := Query{Kind: ByHex, Identifier: "abc123"}
	if _, err := router.Lookup(ctx, query); err != original {
		t.Fatalf("single provider changed the typed error: %v", err)
	}
	result, err := router.Lookup(ctx, query)
	var failure *Error
	if !errors.As(err, &failure) || failure.Kind != InvalidResponse || result.Source != "" {
		t.Fatalf("unexpected source was accepted: %+v %v", result, err)
	}
}
