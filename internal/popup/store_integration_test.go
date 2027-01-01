//go:build integration

package popup

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/pgtest"
)

// comparison returns a popup with a treatment group of percent, delivered from the day from to the day to of January 2027.
func comparison(percent, from, to int) Popup {
	return Popup{
		Headline:         "Year-end sale now on",
		ButtonLabel:      "Shop the sale",
		ButtonURL:        "/sale",
		Path:             "/",
		PathMatch:        "prefix",
		StartsAt:         time.Date(2027, 1, from, 0, 0, 0, 0, jst),
		EndsAt:           time.Date(2027, 1, to, 23, 59, 0, 0, jst),
		Priority:         defaultPriority,
		TreatmentPercent: percent,
	}
}

// reserved returns the values that the popup whose ID is id has reserved, in ascending order.
func reserved(t *testing.T, pool *pgxpool.Pool, id string) []int16 {
	t.Helper()
	var values []int16
	if err := pool.QueryRow(t.Context(), `SELECT reserved_values FROM popups WHERE popup_id = $1`, id).Scan(&values); err != nil {
		t.Fatalf("reading the reserved values of the popup %q: %v", id, err)
	}
	slices.Sort(values)
	return values
}

// valuesBetween returns the values from first to last.
func valuesBetween(first, last int16) []int16 {
	var values []int16
	for v := first; v <= last; v++ {
		values = append(values, v)
	}
	return values
}

func TestInsertPopupReservesValuesThatNoOverlappingComparisonHas(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// before are the popups registered earlier, in this order.
		before []Popup
		popup  Popup
		want   []int16
	}{
		{name: "first_comparison", popup: comparison(10, 1, 7), want: valuesBetween(0, 19)},
		{name: "overlapping_comparison", before: []Popup{comparison(10, 1, 7)}, popup: comparison(10, 7, 14), want: valuesBetween(20, 39)},
		{name: "never_used_values_before_used_ones", before: []Popup{comparison(10, 1, 7)}, popup: comparison(10, 8, 14), want: valuesBetween(20, 39)},
		{
			name:   "used_values_from_the_earliest_end",
			before: []Popup{comparison(20, 2, 8), comparison(20, 1, 7), comparison(10, 1, 9)},
			popup:  comparison(10, 10, 16),
			want:   valuesBetween(40, 59),
		},
		{name: "delivery_to_every_user", before: []Popup{comparison(50, 1, 7)}, popup: comparison(0, 1, 7), want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := pgtest.NewPool(t)
			for _, p := range tt.before {
				registerPopup(t, pool, p)
			}

			id := registerPopup(t, pool, tt.popup)

			if got := reserved(t, pool, id); !slices.Equal(got, tt.want) {
				t.Errorf("values reserved by insertPopup() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestInsertPopupRejectsAComparisonWithoutEnoughValues(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		before []Popup
		want   formError
	}{
		{
			name:   "some_values_left",
			before: []Popup{comparison(30, 1, 7)},
			want:   formError{field: "treatment_percent", message: "Enter an integer from 1 to 20. Other comparisons in this delivery period use the rest of the users."},
		},
		{
			name:   "no_values_left",
			before: []Popup{comparison(50, 1, 7)},
			want:   formError{field: "treatment_percent", message: "Other comparisons use all users in this delivery period. Choose another period, or deliver the popup to every user."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := pgtest.NewPool(t)
			for _, p := range tt.before {
				registerPopup(t, pool, p)
			}

			_, err := insertPopup(t.Context(), pool, comparison(21, 7, 14))

			if invalid, ok := errors.AsType[*formError](err); !ok || *invalid != tt.want {
				t.Errorf("insertPopup() error = %v, want %v", err, &tt.want)
			}
			if popups, err := listPopups(t.Context(), pool); err != nil || len(popups) != len(tt.before) {
				t.Errorf("listPopups() after insertPopup() = %d popups, %v, want %d", len(popups), err, len(tt.before))
			}
		})
	}
}

func TestInsertPopupReservesDifferentValuesAtTheSameTime(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// 5 comparisons at 10% use all values.
	const registrations, wantRegistered = 12, 5
	var wg sync.WaitGroup
	for range registrations {
		wg.Go(func() {
			_, err := insertPopup(t.Context(), pool, comparison(10, 1, 7))
			if _, ok := errors.AsType[*formError](err); err != nil && !ok {
				t.Errorf("insertPopup() failed: %v", err)
			}
		})
	}
	wg.Wait()

	popups, err := listPopups(t.Context(), pool)

	if err != nil {
		t.Fatalf("listPopups() failed: %v", err)
	}
	var got []int16
	for _, p := range popups {
		got = append(got, reserved(t, pool, p.ID)...)
	}
	slices.Sort(got)
	if want := valuesBetween(0, 99); len(popups) != wantRegistered || !slices.Equal(got, want) {
		t.Errorf("%d registrations at the same time: %d popups with the values %v, want %d with %v", registrations, len(popups), got, wantRegistered, want)
	}
}

func TestUpdatePopupReservesValuesAgainBeforeTheStart(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	registerPopup(t, pool, comparison(10, 1, 7))
	p := comparison(20, 8, 14)
	p.ID = registerPopup(t, pool, p)
	// This comparison reserves the values 60 to 79 in the new period.
	registerPopup(t, pool, comparison(10, 15, 21))
	p.StartsAt, p.EndsAt, p.TreatmentPercent = comparison(0, 15, 0).StartsAt, comparison(0, 0, 21).EndsAt, 40

	if err := updatePopup(t.Context(), pool, p, false); err != nil {
		t.Fatalf("updatePopup() failed: %v", err)
	}

	got := reserved(t, pool, p.ID)
	want := slices.Concat(valuesBetween(0, 59), valuesBetween(80, 99))
	if !slices.Equal(got, want) {
		t.Errorf("values reserved by updatePopup() = %v, want %v", got, want)
	}
}

func TestUpdatePopupReleasesTheValuesWithoutAComparison(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	p := comparison(50, 1, 7)
	p.ID = registerPopup(t, pool, p)
	p.TreatmentPercent = 0

	if err := updatePopup(t.Context(), pool, p, false); err != nil {
		t.Fatalf("updatePopup() failed: %v", err)
	}

	if got := reserved(t, pool, p.ID); len(got) != 0 {
		t.Errorf("values after updatePopup() without a comparison = %v, want none", got)
	}
}

func TestUpdatePopupKeepsTheValuesAfterTheStart(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	registerPopup(t, pool, comparison(10, 1, 7))
	p := comparison(10, 1, 7)
	p.ID = registerPopup(t, pool, p)
	p.EndsAt = comparison(0, 0, 21).EndsAt

	if err := updatePopup(t.Context(), pool, p, true); err != nil {
		t.Fatalf("updatePopup() failed: %v", err)
	}

	if got, want := reserved(t, pool, p.ID), valuesBetween(20, 39); !slices.Equal(got, want) {
		t.Errorf("values after updatePopup() = %v, want %v", got, want)
	}
}

func TestUpdatePopupRejectsAPeriodWhereAnotherComparisonHasTheValues(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	p := comparison(50, 1, 7)
	p.ID = registerPopup(t, pool, p)
	registerPopup(t, pool, comparison(50, 8, 14))
	p.EndsAt = comparison(0, 0, 8).EndsAt
	want := formError{field: "ends_at", message: "Another comparison uses the same users in this delivery period. Choose a period that does not overlap it."}

	err := updatePopup(t.Context(), pool, p, true)

	if invalid, ok := errors.AsType[*formError](err); !ok || *invalid != want {
		t.Errorf("updatePopup() error = %v, want %v", err, &want)
	}
}
