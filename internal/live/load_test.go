//go:build integration

package live

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

func TestLoadRebuildsTheAggregation(t *testing.T) {
	t.Parallel()
	recorder := &record.Recorder{Pool: pgtest.NewPool(t)}
	if err := recorder.CreateEventPartitions(t.Context(), exampleNow); err != nil {
		t.Fatal(err)
	}
	if err := recorder.Record(t.Context(), exampleEvents); err != nil {
		t.Fatal(err)
	}
	a := NewAggregation()

	if err := a.Load(t.Context(), recorder.Pool, exampleNow); err != nil {
		t.Fatal(err)
	}

	if diff := cmp.Diff(exampleSnapshot, a.Snapshot(exampleNow)); diff != "" {
		t.Errorf("Snapshot() mismatch (-want +got):\n%s", diff)
	}
	// Load does not read the event of the first visitor that occurred more than 30 minutes ago.
	if got, want := len(a.visitors), 3; got != want {
		t.Errorf("the aggregation has %d visitors, want %d", got, want)
	}
}

func TestLoadRebuildsTheCountsOfPopups(t *testing.T) {
	t.Parallel()
	recorder := &record.Recorder{Pool: pgtest.NewPool(t)}
	if err := recorder.CreateEventPartitions(t.Context(), exampleNow); err != nil {
		t.Fatal(err)
	}
	if err := recorder.Record(t.Context(), popupEvents); err != nil {
		t.Fatal(err)
	}
	a := NewAggregation()

	if err := a.Load(t.Context(), recorder.Pool, exampleNow); err != nil {
		t.Fatal(err)
	}

	if diff := cmp.Diff(popupSnapshot, a.Snapshot(exampleNow)); diff != "" {
		t.Errorf("Snapshot() mismatch (-want +got):\n%s", diff)
	}
}
