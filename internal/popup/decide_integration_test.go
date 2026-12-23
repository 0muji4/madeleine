//go:build integration

package popup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/0muji4/madeleine/internal/collect"
	"github.com/0muji4/madeleine/internal/export"
	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

func TestDecideFollowsTheExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	sale := registerPopup(t, pool, Popup{
		Headline:      "Year-end sale now on",
		ButtonLabel:   "Shop the sale",
		ButtonURL:     "/sale",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
	})
	decider := NewDecider(pool)

	tests := []struct {
		name      string
		visitorID string
		path      string
		at        time.Time
		want      []string
	}{
		{name: "table_1_items", visitorID: "v-7f3a", path: "/items/123", at: time.Date(2026, 12, 21, 10, 0, 0, 0, jst), want: []string{sale}},
		{name: "table_1_cart", visitorID: "v-2c9d", path: "/cart", at: time.Date(2026, 12, 21, 10, 5, 0, 0, jst), want: nil},
		{name: "table_1_after_the_period", visitorID: "v-9e11", path: "/items/123", at: time.Date(2027, 1, 2, 9, 0, 0, 0, jst), want: nil},
		{name: "starts_at", visitorID: "v-start", path: "/items/123", at: time.Date(2026, 12, 20, 0, 0, 0, 0, jst), want: []string{sale}},
		{name: "before_starts_at", visitorID: "v-before", path: "/items/123", at: time.Date(2026, 12, 19, 23, 59, 59, 0, jst), want: nil},
		{name: "last_second_of_the_ends_at_minute", visitorID: "v-end", path: "/items/123", at: time.Date(2026, 12, 31, 23, 59, 59, 0, jst), want: []string{sale}},
		{name: "after_the_ends_at_minute", visitorID: "v-after", path: "/items/123", at: time.Date(2027, 1, 1, 0, 0, 0, 0, jst), want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []collect.Event{{ID: pageViewID, VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: tt.path, OccurredAt: tt.at, ReceivedAt: tt.at}}

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, events, tt.at)

			if err != nil {
				t.Fatalf("Decide(%q, page view of %q at %v) failed: %v", tt.visitorID, tt.path, tt.at, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q, page view of %q at %v) popup IDs mismatch (-want +got):\n%s", tt.visitorID, tt.path, tt.at, diff)
			}
		})
	}
}

func TestDecideMatchesPaths(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	items := registerPopup(t, pool, Popup{
		Headline:      "Year-end sale now on",
		ButtonLabel:   "Shop the sale",
		ButtonURL:     "/sale",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
	})
	cart := registerPopup(t, pool, Popup{
		Headline:      "Almost at free shipping",
		ButtonLabel:   "Find items",
		ButtonURL:     "/items/",
		Path:          "/cart",
		PathMatch:     "exact",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
	})
	decider := NewDecider(pool)
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)

	tests := []struct {
		path string
		want []string
	}{
		{path: "/items/123", want: []string{items}},
		{path: "/items/", want: []string{items}},
		{path: "/items", want: nil},
		{path: "/items/%zz", want: nil},
		{path: "/cart", want: []string{cart}},
		{path: "/cart/", want: nil},
		{path: "/cart/123", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			events := []collect.Event{{ID: pageViewID, VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: tt.path, OccurredAt: at, ReceivedAt: at}}

			decisions, _, err := decider.Decide(t.Context(), "v-7f3a", collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(page view of %q) failed: %v", tt.path, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(page view of %q) popup IDs mismatch (-want +got):\n%s", tt.path, diff)
			}
		})
	}
}

func TestDecideMatchesScreens(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	items := registerPopup(t, pool, Popup{
		Headline:      "Year-end sale now on",
		ButtonLabel:   "Shop the sale",
		ButtonURL:     "/sale",
		Path:          "/items/",
		PathMatch:     "prefix",
		IOSScreen:     "ItemViewController",
		AndroidScreen: "ItemActivity",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
	})
	cart := registerPopup(t, pool, Popup{
		Headline:      "Almost at free shipping",
		ButtonLabel:   "Find items",
		ButtonURL:     "/items/",
		IOSScreen:     "CartViewController",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
	})
	// The behavior condition makes add_to_cart a trigger, so that the iOS add_to_cart below reaches the decision of the cart popup.
	registerPopup(t, pool, Popup{
		Headline:           "Complete your order",
		ButtonLabel:        "Go to checkout",
		ButtonURL:          "/checkout",
		AndroidScreen:      "CheckoutActivity",
		StartsAt:           time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:             time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:      "all",
		BehaviorConditions: []BehaviorCondition{{EventName: "add_to_cart", Times: 1, Comparison: "at_least"}},
	})
	decider := NewDecider(pool)
	const visitor = "QH4X7KD2MZB6JW3RNT5YPVLC2E"
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)

	tests := []struct {
		name     string
		platform madeleinev1.Platform
		event    string
		url      string
		screen   string
		want     []string
	}{
		{name: "website page", event: "page_view", url: "https://www.example.com/items/123", want: []string{items}},
		{name: "website page of no popup", event: "page_view", url: "https://www.example.com/cart", want: nil},
		{name: "iOS screen", platform: madeleinev1.Platform_PLATFORM_IOS, event: "screen_view", screen: "ItemViewController", want: []string{items}},
		{name: "iOS screen of an app-only popup", platform: madeleinev1.Platform_PLATFORM_IOS, event: "screen_view", screen: "CartViewController", want: []string{cart}},
		{name: "Android screen", platform: madeleinev1.Platform_PLATFORM_ANDROID, event: "screen_view", screen: "ItemActivity", want: []string{items}},
		{name: "Android screen of an iOS-only popup", platform: madeleinev1.Platform_PLATFORM_ANDROID, event: "screen_view", screen: "CartViewController", want: nil},
		{name: "iOS screen with the Android name", platform: madeleinev1.Platform_PLATFORM_IOS, event: "screen_view", screen: "ItemActivity", want: nil},
		{name: "Android screen view without a screen name", platform: madeleinev1.Platform_PLATFORM_ANDROID, event: "screen_view", screen: "", want: nil},
		{name: "iOS event other than a screen view", platform: madeleinev1.Platform_PLATFORM_IOS, event: "add_to_cart", screen: "CartViewController", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []collect.Event{{ID: pageViewID, VisitorID: visitor, Name: tt.event, Params: map[string]any{}, URL: tt.url, ScreenName: tt.screen, OccurredAt: at, ReceivedAt: at}}

			decisions, _, err := decider.Decide(t.Context(), visitor, collect.Client{Platform: tt.platform}, events, at)

			if err != nil {
				t.Fatalf("Decide(%s %s of %q%q) failed: %v", tt.platform, tt.event, tt.url, tt.screen, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%s %s of %q%q) popup IDs mismatch (-want +got):\n%s", tt.platform, tt.event, tt.url, tt.screen, diff)
			}
		})
	}
}

func TestDecideChoosesTheNewestPopupNotShownToTheVisitor(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	register := func(headline string) string {
		return registerPopup(t, pool, Popup{
			Headline:      headline,
			ButtonLabel:   "Shop the sale",
			ButtonURL:     "/sale",
			Path:          "/items/",
			PathMatch:     "prefix",
			StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
			EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
			BehaviorMatch: "all",
		})
	}
	older := register("Year-end sale now on")
	newer := register("Lucky bag preorders now open")
	decider := NewDecider(pool)
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	shownAt := time.Date(2026, 12, 20, 12, 0, 0, 0, jst)

	tests := []struct {
		name        string
		visitorID   string
		impressions []collect.Event
		want        []string
	}{
		{
			name:      "nothing_shown",
			visitorID: "v-new",
			want:      []string{newer},
		},
		{
			name:        "newer_shown",
			visitorID:   "v-saw-newer",
			impressions: []collect.Event{impression("v-saw-newer", newer, shownAt)},
			want:        []string{older},
		},
		{
			name:        "both_shown",
			visitorID:   "v-saw-both",
			impressions: []collect.Event{impression("v-saw-both", newer, shownAt), impression("v-saw-both", older, shownAt)},
			want:        nil,
		},
		{
			name:        "newer_shown_to_another_visitor",
			visitorID:   "v-next-to-another",
			impressions: []collect.Event{impression("v-another", newer, shownAt)},
			want:        []string{newer},
		},
		{
			name:        "newer_shown_before_starts_at",
			visitorID:   "v-saw-before",
			impressions: []collect.Event{impression("v-saw-before", newer, time.Date(2026, 12, 19, 12, 0, 0, 0, jst))},
			want:        []string{newer},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recordEvents(t, pool, tt.impressions)
			events := []collect.Event{{ID: pageViewID, VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/items/123", OccurredAt: at, ReceivedAt: at}}

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got), newer %q, older %q:\n%s", tt.visitorID, newer, older, diff)
			}
		})
	}
}

func TestDecideReturnsTheTemplateValues(t *testing.T) {
	t.Parallel()
	image := read(t, "testdata/lossy-960x540.webp")
	hash := sha256.Sum256(image)
	tests := []struct {
		name         string
		image        []byte
		imageURL     string
		wantImageURL string
	}{
		{name: "uploaded_image", image: image, wantImageURL: "/madeleine/images/" + hex.EncodeToString(hash[:])},
		{name: "image_url", imageURL: "https://cdn.example.com/sale.png", wantImageURL: "https://cdn.example.com/sale.png"},
		{name: "no_image", wantImageURL: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pool := pgtest.NewPool(t)
			id := storePopup(t, pool, tt.image, tt.imageURL)
			at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
			events := []collect.Event{{ID: pageViewID, VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/items/123", OccurredAt: at, ReceivedAt: at}}
			want := []*madeleinev1.PopupDecision{{
				EventId: pageViewID,
				Popup: &madeleinev1.Popup{
					PopupId:     id,
					Headline:    "Year-end sale now on",
					Body:        "10% off everything. Until December 31.",
					ImageUrl:    tt.wantImageURL,
					ButtonLabel: "Shop the sale",
					ButtonUrl:   "/sale",
				},
				DelayMs: 5000,
			}}

			got, _, err := NewDecider(pool).Decide(t.Context(), "v-7f3a", collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide() failed: %v", err)
			}
			if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
				t.Errorf("Decide() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDecideFollowsTheInSessionExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	coupon := registerPopup(t, pool, Popup{
		Headline:      "A coupon for the items in your cart",
		ButtonLabel:   "Get the coupon",
		ButtonURL:     "/coupons/cart",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{Path: "/items/", PathMatch: "prefix", Times: 3, Comparison: "at_least"},
			{EventName: "add_to_cart", Times: 1, Comparison: "less_than"},
		},
	})
	decider := NewDecider(pool)
	steps := []struct {
		visitorID string
		at        time.Time
		name      string
		url       string
		want      []string
	}{
		{visitorID: "v-7f3a", at: time.Date(2026, 12, 21, 10, 0, 0, 0, jst), name: "page_view", url: "/items/101"},
		{visitorID: "v-7f3a", at: time.Date(2026, 12, 21, 10, 1, 0, 0, jst), name: "page_view", url: "/items/102"},
		{visitorID: "v-7f3a", at: time.Date(2026, 12, 21, 10, 2, 0, 0, jst), name: "page_view", url: "/items/103", want: []string{coupon}},
		{visitorID: "v-2c9d", at: time.Date(2026, 12, 21, 10, 10, 0, 0, jst), name: "page_view", url: "/items/101"},
		{visitorID: "v-2c9d", at: time.Date(2026, 12, 21, 10, 11, 0, 0, jst), name: "add_to_cart", url: "/items/101"},
		{visitorID: "v-2c9d", at: time.Date(2026, 12, 21, 10, 12, 0, 0, jst), name: "page_view", url: "/items/102"},
		{visitorID: "v-2c9d", at: time.Date(2026, 12, 21, 10, 13, 0, 0, jst), name: "page_view", url: "/items/103"},
	}
	for _, s := range steps {
		events := []collect.Event{{VisitorID: s.visitorID, Name: s.name, Params: map[string]any{}, URL: s.url, OccurredAt: s.at, ReceivedAt: s.at}}
		recordEvents(t, pool, events)

		decisions, _, err := decider.Decide(t.Context(), s.visitorID, collect.Client{}, events, s.at)

		if err != nil {
			t.Fatalf("Decide(%q, %s at %v) failed: %v", s.visitorID, s.name, s.at, err)
		}
		if diff := cmp.Diff(s.want, popupIDs(decisions)); diff != "" {
			t.Errorf("Decide(%q, %s at %v) popup IDs mismatch (-want +got):\n%s", s.visitorID, s.name, s.at, diff)
		}
	}
}

func TestDecideCountsEventsInTheSession(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	popup := registerPopup(t, pool, Popup{
		Headline:      "Did anything catch your eye?",
		ButtonLabel:   "See the rankings",
		ButtonURL:     "/ranking",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{Path: "/items/", PathMatch: "prefix", Times: 3, Comparison: "at_least"},
		},
	})
	decider := NewDecider(pool)
	// The page view at 10:30 comes 30 minutes after the previous event, so it is the first event of a new session.
	// That session continues until 11:10 with page views 20 minutes apart.
	steps := []struct {
		at   time.Time
		want []string
	}{
		{at: time.Date(2026, 12, 21, 10, 0, 0, 0, jst)},
		{at: time.Date(2026, 12, 21, 10, 30, 0, 0, jst)},
		{at: time.Date(2026, 12, 21, 10, 50, 0, 0, jst)},
		{at: time.Date(2026, 12, 21, 11, 10, 0, 0, jst), want: []string{popup}},
	}
	for _, s := range steps {
		events := []collect.Event{{VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/items/101", OccurredAt: s.at, ReceivedAt: s.at}}
		recordEvents(t, pool, events)

		decisions, _, err := decider.Decide(t.Context(), "v-7f3a", collect.Client{}, events, s.at)

		if err != nil {
			t.Fatalf("Decide(page view at %v) failed: %v", s.at, err)
		}
		if diff := cmp.Diff(s.want, popupIDs(decisions)); diff != "" {
			t.Errorf("Decide(page view at %v) popup IDs mismatch (-want +got):\n%s", s.at, diff)
		}
	}
}

func TestDecideReadsAtMostTenThousandPageViews(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	popup := registerPopup(t, pool, Popup{
		Headline:      "Did anything catch your eye?",
		ButtonLabel:   "See the rankings",
		ButtonURL:     "/ranking",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{Path: "/items/", PathMatch: "prefix", Times: 2, Comparison: "at_least"},
		},
	})
	// Each visitor opened an item page, kept reloading the cart page, and opened an item page again.
	tests := []struct {
		name      string
		visitorID string
		paths     []string
		want      []string
	}{
		{
			name:      "first_item_page_is_the_10000th",
			visitorID: "v-7f3a",
			paths:     slices.Concat([]string{"/items/101"}, slices.Repeat([]string{"/cart"}, 9998), []string{"/items/102"}),
			want:      []string{popup},
		},
		{
			name:      "first_item_page_is_the_10001st",
			visitorID: "v-2c9d",
			paths:     slices.Concat([]string{"/items/101"}, slices.Repeat([]string{"/cart"}, 9999), []string{"/items/102"}),
			want:      nil,
		},
	}
	// Each visitor's page views occur every second, and the last page view triggers the evaluation.
	start := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	var events []collect.Event
	triggers := make(map[string]int)
	for _, tt := range tests {
		for i, path := range tt.paths {
			at := start.Add(time.Duration(i) * time.Second)
			events = append(events, collect.Event{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: path, OccurredAt: at, ReceivedAt: at})
		}
		triggers[tt.visitorID] = len(events) - 1
	}
	recordEvents(t, pool, events)
	decider := NewDecider(pool)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trigger := events[triggers[tt.visitorID]]

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, []collect.Event{trigger}, trigger.OccurredAt)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideCountsEventsInThePastNDays(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// This is the popup of Table 1 in PRD: Cross-session delivery conditions.
	popup := registerPopup(t, pool, Popup{
		Headline:      "A coupon for the items in your cart",
		ButtonLabel:   "Get the coupon",
		ButtonURL:     "/coupons/cart",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{EventName: "add_to_cart", Times: 1, Comparison: "at_least", Days: 1},
			{EventName: "purchase", Times: 1, Comparison: "less_than", Days: 1},
		},
	})
	// Each visitor opened a page at at, after the events of earlier.
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	tests := []struct {
		name      string
		visitorID string
		earlier   []collect.Event
		want      []string
	}{
		{
			name:      "table_2_add_to_cart",
			visitorID: "v-7f3a",
			earlier: []collect.Event{
				{VisitorID: "v-7f3a", Name: "add_to_cart", Params: map[string]any{}, URL: "/items/101", OccurredAt: time.Date(2026, 12, 20, 15, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 20, 15, 0, 0, 0, jst)},
			},
			want: []string{popup},
		},
		{
			name:      "table_2_purchase",
			visitorID: "v-2c9d",
			earlier: []collect.Event{
				{VisitorID: "v-2c9d", Name: "add_to_cart", Params: map[string]any{}, URL: "/items/101", OccurredAt: time.Date(2026, 12, 20, 15, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 20, 15, 0, 0, 0, jst)},
				{VisitorID: "v-2c9d", Name: "purchase", Params: map[string]any{}, URL: "/checkout", OccurredAt: time.Date(2026, 12, 20, 15, 5, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 20, 15, 5, 0, 0, jst)},
			},
			want: nil,
		},
		{
			name:      "table_2_two_days_ago",
			visitorID: "v-91be",
			earlier: []collect.Event{
				{VisitorID: "v-91be", Name: "add_to_cart", Params: map[string]any{}, URL: "/items/101", OccurredAt: time.Date(2026, 12, 19, 9, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 19, 9, 0, 0, 0, jst)},
			},
			want: nil,
		},
		{
			name:      "exactly_24_hours_ago",
			visitorID: "v-4b1e",
			earlier: []collect.Event{
				{VisitorID: "v-4b1e", Name: "add_to_cart", Params: map[string]any{}, URL: "/items/101", OccurredAt: at.Add(-24 * time.Hour), ReceivedAt: at.Add(-24 * time.Hour)},
			},
			want: []string{popup},
		},
		{
			name:      "a_second_before_24_hours_ago",
			visitorID: "v-8d02",
			earlier: []collect.Event{
				{VisitorID: "v-8d02", Name: "add_to_cart", Params: map[string]any{}, URL: "/items/101", OccurredAt: at.Add(-24*time.Hour - time.Second), ReceivedAt: at.Add(-24*time.Hour - time.Second)},
			},
			want: nil,
		},
	}
	var events []collect.Event
	triggers := make(map[string]int)
	for _, tt := range tests {
		events = append(events, tt.earlier...)
		events = append(events, collect.Event{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/", OccurredAt: at, ReceivedAt: at})
		triggers[tt.visitorID] = len(events) - 1
	}
	recordEvents(t, pool, events)
	decider := NewDecider(pool)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trigger := events[triggers[tt.visitorID]]

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, []collect.Event{trigger}, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideFollowsTheEventParameterExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// This is the popup of Table 2 in PRD: Behavior conditions on event parameter values.
	coupon := registerPopup(t, pool, Popup{
		Headline:      "A coupon for sneakers",
		ButtonLabel:   "Get the coupon",
		ButtonURL:     "/coupons/sneakers",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{EventName: "add_to_cart", Times: 1, Comparison: "at_least", Days: 7, ParameterConditions: []ParameterCondition{
				{Name: "category", Comparison: "in", StringValues: []string{"sneakers"}},
				{Name: "price", Comparison: "at_least", Number: 10000},
			}},
			{EventName: "purchase", Times: 1, Comparison: "less_than", Days: 7},
		},
	})
	// Each visitor added an item to the cart at addedAt and opened a page at at.
	addedAt := time.Date(2026, 12, 18, 15, 0, 0, 0, jst)
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	tests := []struct {
		name      string
		visitorID string
		params    map[string]any
		want      []string
	}{
		{name: "table_3_exactly_10000", visitorID: "v-7f3a", params: map[string]any{"category": "sneakers", "price": 10000}, want: []string{coupon}},
		{name: "table_3_8000", visitorID: "v-2c9d", params: map[string]any{"category": "sneakers", "price": 8000}, want: nil},
		{name: "table_3_tshirts", visitorID: "v-91be", params: map[string]any{"category": "tshirts", "price": 12000}, want: nil},
		{name: "price_as_a_string", visitorID: "v-4b1e", params: map[string]any{"category": "sneakers", "price": "12000"}, want: nil},
		{name: "no_price", visitorID: "v-8d02", params: map[string]any{"category": "sneakers"}, want: nil},
	}
	var events []collect.Event
	triggers := make(map[string]int)
	for _, tt := range tests {
		events = append(events,
			collect.Event{VisitorID: tt.visitorID, Name: "add_to_cart", Params: tt.params, URL: "/items/101", OccurredAt: addedAt, ReceivedAt: addedAt},
			collect.Event{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/", OccurredAt: at, ReceivedAt: at})
		triggers[tt.visitorID] = len(events) - 1
	}
	recordEvents(t, pool, events)
	decider := NewDecider(pool)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trigger := events[triggers[tt.visitorID]]

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, []collect.Event{trigger}, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideFollowsTheRedisplayExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// This is the popup of Table 1 in PRD: Showing popups again.
	weekly := registerPopup(t, pool, Popup{
		Headline:      "Year-end sale now on",
		ButtonLabel:   "Shop the sale",
		ButtonURL:     "/sale",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 1, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		RedisplayDays: 7,
		BehaviorMatch: "all",
	})
	// This newer popup is shown only once, so it would replace weekly if it were shown again.
	once := registerPopup(t, pool, Popup{
		Headline:      "Free shipping this month",
		ButtonLabel:   "See the details",
		ButtonURL:     "/shipping",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 1, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
	})
	const visitorID = "QZ7LMB3XKD2W4PRTNVHYJ6CEFG"
	shownAt := time.Date(2026, 12, 1, 10, 0, 0, 0, jst)
	recordEvents(t, pool, []collect.Event{impression(visitorID, weekly, shownAt), impression(visitorID, once, shownAt)})
	tests := []struct {
		name string
		at   time.Time
		want []string
	}{
		{name: "table_2_after_4_days", at: time.Date(2026, 12, 5, 10, 0, 0, 0, jst), want: nil},
		{name: "table_2_a_minute_before_7_days", at: time.Date(2026, 12, 8, 9, 59, 0, 0, jst), want: nil},
		{name: "table_2_exactly_7_days", at: time.Date(2026, 12, 8, 10, 0, 0, 0, jst), want: []string{weekly}},
	}
	decider := NewDecider(pool)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []collect.Event{{ID: pageViewID, VisitorID: visitorID, Name: "page_view", Params: map[string]any{}, URL: "/", OccurredAt: tt.at, ReceivedAt: tt.at}}

			decisions, _, err := decider.Decide(t.Context(), visitorID, collect.Client{}, events, tt.at)

			if err != nil {
				t.Fatalf("Decide(%q) at %v failed: %v", visitorID, tt.at, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) at %v popup IDs mismatch (-want +got):\n%s", visitorID, tt.at, diff)
			}
		})
	}
}

func TestDecideComparesEventParameters(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	gift := true
	popup := registerPopup(t, pool, Popup{
		Headline:      "Free gift wrapping",
		ButtonLabel:   "Wrap your gift",
		ButtonURL:     "/gift-wrapping",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{EventName: "add_to_cart", Times: 1, Comparison: "at_least", Days: 7, ParameterConditions: []ParameterCondition{
				{Name: "category", Comparison: "in", StringValues: []string{"sneakers", "sandals"}},
				{Name: "gift", Comparison: "is", Bool: &gift},
				{Name: "price", Comparison: "greater_than", Number: 9999.5},
				{Name: "price", Comparison: "at_most", Number: 20000},
				{Name: "quantity", Comparison: "less_than", Number: 3},
				{Name: "size", Comparison: "in", StringValues: []string{"27"}},
			}},
		},
	})
	// Each visitor added an item to the cart at addedAt and opened a page at at.
	addedAt := time.Date(2026, 12, 21, 9, 0, 0, 0, jst)
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	tests := []struct {
		name      string
		visitorID string
		params    map[string]any
		want      []string
	}{
		{name: "all_met", visitorID: "v-7f3a", params: map[string]any{"category": "sneakers", "gift": true, "price": 12000, "quantity": 1, "size": "27"}, want: []string{popup}},
		{name: "another_listed_category", visitorID: "v-2c9d", params: map[string]any{"category": "sandals", "gift": true, "price": 12000, "quantity": 1, "size": "27"}, want: []string{popup}},
		{name: "not_a_gift", visitorID: "v-91be", params: map[string]any{"category": "sneakers", "gift": false, "price": 12000, "quantity": 1, "size": "27"}, want: nil},
		{name: "gift_as_a_string", visitorID: "v-4b1e", params: map[string]any{"category": "sneakers", "gift": "true", "price": 12000, "quantity": 1, "size": "27"}, want: nil},
		{name: "decimal_just_above", visitorID: "v-8d02", params: map[string]any{"category": "sneakers", "gift": true, "price": 9999.6, "quantity": 1, "size": "27"}, want: []string{popup}},
		{name: "exactly_greater_than_bound", visitorID: "v-3e5c", params: map[string]any{"category": "sneakers", "gift": true, "price": 9999.5, "quantity": 1, "size": "27"}, want: nil},
		{name: "exactly_at_most_bound", visitorID: "v-6a9f", params: map[string]any{"category": "sneakers", "gift": true, "price": 20000, "quantity": 1, "size": "27"}, want: []string{popup}},
		{name: "above_at_most_bound", visitorID: "v-0c7d", params: map[string]any{"category": "sneakers", "gift": true, "price": 20001, "quantity": 1, "size": "27"}, want: nil},
		{name: "size_as_a_number", visitorID: "v-1d8e", params: map[string]any{"category": "sneakers", "gift": true, "price": 12000, "quantity": 1, "size": 27}, want: nil},
		{name: "exactly_less_than_bound", visitorID: "v-5f2b", params: map[string]any{"category": "sneakers", "gift": true, "price": 12000, "quantity": 3, "size": "27"}, want: nil},
	}
	var events []collect.Event
	triggers := make(map[string]int)
	for _, tt := range tests {
		events = append(events,
			collect.Event{VisitorID: tt.visitorID, Name: "add_to_cart", Params: tt.params, URL: "/items/101", OccurredAt: addedAt, ReceivedAt: addedAt},
			collect.Event{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/", OccurredAt: at, ReceivedAt: at})
		triggers[tt.visitorID] = len(events) - 1
	}
	recordEvents(t, pool, events)
	decider := NewDecider(pool)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trigger := events[triggers[tt.visitorID]]

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, []collect.Event{trigger}, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideReadsAtMostTenThousandEventsForParameterConditions(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	popup := registerPopup(t, pool, Popup{
		Headline:      "A coupon for sneakers",
		ButtonLabel:   "Get the coupon",
		ButtonURL:     "/coupons/sneakers",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{EventName: "add_to_cart", Times: 1, Comparison: "at_least", Days: 1, ParameterConditions: []ParameterCondition{
				{Name: "category", Comparison: "in", StringValues: []string{"sneakers"}},
			}},
		},
	})
	// Each user added sneakers to the cart on a computer, added other items again and again, half of them on the computer
	// and the rest on a smartphone, and opened a page on the smartphone. The limit applies to the events of both browsers combined.
	tests := []struct {
		name     string
		userID   string
		computer string
		phone    string
		// others is the number of add_to_cart events of other items after the sneakers.
		others int
		want   []string
	}{
		{name: "sneakers_are_the_10000th", userID: "u-1001", computer: "v-7f3a", phone: "v-5e21", others: 9999, want: []string{popup}},
		{name: "sneakers_are_the_10001st", userID: "u-2002", computer: "v-2c9d", phone: "v-8b47", others: 10000, want: nil},
	}
	// Each user's events occur every second, and the page view triggers the evaluation.
	start := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	var events []collect.Event
	triggers := make(map[string]int)
	for _, tt := range tests {
		events = append(events, collect.Event{VisitorID: tt.computer, UserID: tt.userID, Name: "add_to_cart", Params: map[string]any{"category": "sneakers"}, URL: "/items/101", OccurredAt: start, ReceivedAt: start})
		for i := range tt.others {
			at := start.Add(time.Duration(i+1) * time.Second)
			visitorID := tt.computer
			if i >= 5000 {
				visitorID = tt.phone
			}
			events = append(events, collect.Event{VisitorID: visitorID, UserID: tt.userID, Name: "add_to_cart", Params: map[string]any{"category": "tshirts"}, URL: "/items/202", OccurredAt: at, ReceivedAt: at})
		}
		at := start.Add(time.Duration(tt.others+1) * time.Second)
		events = append(events, collect.Event{VisitorID: tt.phone, UserID: tt.userID, Name: "page_view", Params: map[string]any{}, URL: "/", OccurredAt: at, ReceivedAt: at})
		triggers[tt.phone] = len(events) - 1
	}
	recordEvents(t, pool, events)
	decider := NewDecider(pool)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trigger := events[triggers[tt.phone]]

			decisions, _, err := decider.Decide(t.Context(), tt.phone, collect.Client{}, []collect.Event{trigger}, trigger.OccurredAt)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.phone, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.phone, diff)
			}
		})
	}
}

func TestDecideCombinesThisSessionAndThePastNDays(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	popup := registerPopup(t, pool, Popup{
		Headline:      "Did anything catch your eye?",
		ButtonLabel:   "See the rankings",
		ButtonURL:     "/ranking",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{Path: "/items/", PathMatch: "prefix", Times: 2, Comparison: "at_least"},
			{Path: "/items/", PathMatch: "prefix", Times: 3, Comparison: "at_least", Days: 1},
		},
	})
	// Each visitor opened /items/103 at at, after the page views of earlier. A page view 5 minutes before at belongs to the same session as at.
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	tests := []struct {
		name      string
		visitorID string
		earlier   []collect.Event
		want      []string
	}{
		{
			name:      "both_met",
			visitorID: "v-7f3a",
			earlier: []collect.Event{
				{VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/items/101", OccurredAt: at.Add(-20 * time.Hour), ReceivedAt: at.Add(-20 * time.Hour)},
				{VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/items/102", OccurredAt: at.Add(-5 * time.Minute), ReceivedAt: at.Add(-5 * time.Minute)},
			},
			want: []string{popup},
		},
		{
			name:      "once_in_this_session",
			visitorID: "v-2c9d",
			earlier: []collect.Event{
				{VisitorID: "v-2c9d", Name: "page_view", Params: map[string]any{}, URL: "/items/101", OccurredAt: at.Add(-20 * time.Hour), ReceivedAt: at.Add(-20 * time.Hour)},
				{VisitorID: "v-2c9d", Name: "page_view", Params: map[string]any{}, URL: "/items/102", OccurredAt: at.Add(-20*time.Hour + time.Minute), ReceivedAt: at.Add(-20*time.Hour + time.Minute)},
			},
			want: nil,
		},
		{
			name:      "twice_in_the_past_day",
			visitorID: "v-91be",
			earlier: []collect.Event{
				{VisitorID: "v-91be", Name: "page_view", Params: map[string]any{}, URL: "/items/101", OccurredAt: at.Add(-48 * time.Hour), ReceivedAt: at.Add(-48 * time.Hour)},
				{VisitorID: "v-91be", Name: "page_view", Params: map[string]any{}, URL: "/items/102", OccurredAt: at.Add(-5 * time.Minute), ReceivedAt: at.Add(-5 * time.Minute)},
			},
			want: nil,
		},
	}
	var events []collect.Event
	triggers := make(map[string]int)
	for _, tt := range tests {
		events = append(events, tt.earlier...)
		events = append(events, collect.Event{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/items/103", OccurredAt: at, ReceivedAt: at})
		triggers[tt.visitorID] = len(events) - 1
	}
	recordEvents(t, pool, events)
	decider := NewDecider(pool)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trigger := events[triggers[tt.visitorID]]

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, []collect.Event{trigger}, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideJudgesBehaviorConditions(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	tests := []struct {
		name       string
		match      string
		conditions []BehaviorCondition
		earlier    []collect.Event
		later      []collect.Event
		wantShown  bool
	}{
		{
			name:  "any_met_by_the_second_condition",
			match: "any",
			conditions: []BehaviorCondition{
				{EventName: "add_to_cart", Times: 1, Comparison: "at_least"},
				{Path: "/items/", PathMatch: "prefix", Times: 2, Comparison: "at_least"},
			},
			earlier:   []collect.Event{{VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/items/101", OccurredAt: at.Add(-time.Minute), ReceivedAt: at.Add(-time.Minute)}},
			wantShown: true,
		},
		{
			name:  "any_met_by_none",
			match: "any",
			conditions: []BehaviorCondition{
				{EventName: "add_to_cart", Times: 1, Comparison: "at_least"},
				{Path: "/items/", PathMatch: "prefix", Times: 2, Comparison: "at_least"},
			},
			wantShown: false,
		},
		{
			name:       "less_than_only_at_the_first_page_view",
			match:      "all",
			conditions: []BehaviorCondition{{EventName: "add_to_cart", Times: 1, Comparison: "less_than"}},
			wantShown:  true,
		},
		{
			name:       "less_than_only_after_the_event",
			match:      "all",
			conditions: []BehaviorCondition{{EventName: "add_to_cart", Times: 1, Comparison: "less_than"}},
			earlier:    []collect.Event{{VisitorID: "v-7f3a", Name: "add_to_cart", Params: map[string]any{}, URL: "/items/101", OccurredAt: at.Add(-time.Minute), ReceivedAt: at.Add(-time.Minute)}},
			wantShown:  false,
		},
		{
			name:       "less_than_only_before_a_later_event",
			match:      "all",
			conditions: []BehaviorCondition{{EventName: "add_to_cart", Times: 1, Comparison: "less_than"}},
			later:      []collect.Event{{VisitorID: "v-7f3a", Name: "add_to_cart", Params: map[string]any{}, URL: "/items/102", OccurredAt: at.Add(time.Second), ReceivedAt: at.Add(time.Second)}},
			wantShown:  true,
		},
		{
			name:       "page_views_on_other_paths",
			match:      "all",
			conditions: []BehaviorCondition{{Path: "/items/", PathMatch: "prefix", Times: 2, Comparison: "at_least"}},
			earlier:    []collect.Event{{VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/cart", OccurredAt: at.Add(-time.Minute), ReceivedAt: at.Add(-time.Minute)}},
			wantShown:  false,
		},
		{
			name:       "custom_events_on_the_path",
			match:      "all",
			conditions: []BehaviorCondition{{Path: "/items/", PathMatch: "prefix", Times: 2, Comparison: "at_least"}},
			earlier:    []collect.Event{{VisitorID: "v-7f3a", Name: "add_to_cart", Params: map[string]any{}, URL: "/items/101", OccurredAt: at.Add(-time.Minute), ReceivedAt: at.Add(-time.Minute)}},
			wantShown:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pool := pgtest.NewPool(t)
			popup := registerPopup(t, pool, Popup{
				Headline:           "A coupon for the items in your cart",
				ButtonLabel:        "Get the coupon",
				ButtonURL:          "/coupons/cart",
				Path:               "/items/",
				PathMatch:          "prefix",
				StartsAt:           time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
				EndsAt:             time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
				BehaviorMatch:      tt.match,
				BehaviorConditions: tt.conditions,
			})
			pageView := collect.Event{VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/items/102", OccurredAt: at, ReceivedAt: at}
			events := slices.Concat(tt.earlier, []collect.Event{pageView}, tt.later)
			recordEvents(t, pool, events)
			trigger := events[len(tt.earlier)]
			var want []string
			if tt.wantShown {
				want = []string{popup}
			}

			decisions, _, err := NewDecider(pool).Decide(t.Context(), "v-7f3a", collect.Client{}, []collect.Event{trigger}, at)

			if err != nil {
				t.Fatalf("Decide() failed: %v", err)
			}
			if diff := cmp.Diff(want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide() popup IDs mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDecideWaitsOnlyForPopupsWithoutBehaviorConditions(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	tests := []struct {
		name        string
		conditions  []BehaviorCondition
		wantDelayMs uint32
	}{
		{name: "without_behavior_conditions", wantDelayMs: 5000},
		{
			name:        "with_behavior_conditions",
			conditions:  []BehaviorCondition{{Path: "/items/", PathMatch: "prefix", Times: 1, Comparison: "at_least"}},
			wantDelayMs: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pool := pgtest.NewPool(t)
			registerPopup(t, pool, Popup{
				Headline:           "Year-end sale now on",
				ButtonLabel:        "Shop the sale",
				ButtonURL:          "/sale",
				Path:               "/items/",
				PathMatch:          "prefix",
				StartsAt:           time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
				EndsAt:             time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
				BehaviorMatch:      "all",
				BehaviorConditions: tt.conditions,
			})
			events := []collect.Event{{VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/items/101", OccurredAt: at, ReceivedAt: at}}
			recordEvents(t, pool, events)

			decisions, _, err := NewDecider(pool).Decide(t.Context(), "v-7f3a", collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide() failed: %v", err)
			}
			if len(decisions) != 1 {
				t.Fatalf("Decide() returned %d decisions, want 1", len(decisions))
			}
			if got := decisions[0].GetDelayMs(); got != tt.wantDelayMs {
				t.Errorf("Decide() delay = %d ms, want %d ms", got, tt.wantDelayMs)
			}
		})
	}
}

func TestDecideJudgesOnEventsUsedInBehaviorConditions(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	coupon := registerPopup(t, pool, Popup{
		Headline:           "A coupon for the items in your cart",
		ButtonLabel:        "Get the coupon",
		ButtonURL:          "/coupons/cart",
		Path:               "/items/",
		PathMatch:          "prefix",
		StartsAt:           time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:             time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:      "all",
		BehaviorConditions: []BehaviorCondition{{EventName: "add_to_cart", Times: 1, Comparison: "at_least"}},
	})
	registerPopup(t, pool, Popup{
		Headline:      "Year-end sale now on",
		ButtonLabel:   "Shop the sale",
		ButtonURL:     "/sale",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
	})
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	events := []collect.Event{
		{VisitorID: "v-7f3a", Name: "add_to_cart", Params: map[string]any{}, URL: "/items/101", OccurredAt: at, ReceivedAt: at},
		{VisitorID: "v-7f3a", Name: "view_item", Params: map[string]any{}, URL: "/items/101", OccurredAt: at, ReceivedAt: at},
	}
	recordEvents(t, pool, events)
	// The year-end sale popup is newer, but it has no behavior conditions, so a custom event does not trigger its evaluation.
	want := []string{coupon}

	decisions, _, err := NewDecider(pool).Decide(t.Context(), "v-7f3a", collect.Client{}, events, at)

	if err != nil {
		t.Fatalf("Decide() failed: %v", err)
	}
	if diff := cmp.Diff(want, popupIDs(decisions)); diff != "" {
		t.Errorf("Decide() popup IDs mismatch (-want +got):\n%s", diff)
	}
}

func TestDecideReturnsConditionEventNamesOfPopupsNotShown(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	register := func(startsAt time.Time, conditions []BehaviorCondition) string {
		return registerPopup(t, pool, Popup{
			Headline:           "A coupon for the items in your cart",
			ButtonLabel:        "Get the coupon",
			ButtonURL:          "/coupons/cart",
			Path:               "/items/",
			PathMatch:          "prefix",
			StartsAt:           startsAt,
			EndsAt:             time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
			BehaviorMatch:      "all",
			BehaviorConditions: conditions,
		})
	}
	inPeriod := time.Date(2026, 12, 20, 0, 0, 0, 0, jst)
	register(inPeriod, []BehaviorCondition{
		{EventName: "view_item", Times: 2, Comparison: "at_least"},
		{EventName: "add_to_cart", Times: 1, Comparison: "less_than"},
		{Path: "/cart", PathMatch: "exact", Times: 1, Comparison: "less_than"},
	})
	register(inPeriod, []BehaviorCondition{{EventName: "add_to_cart", Times: 1, Comparison: "at_least"}})
	register(time.Date(2026, 12, 25, 0, 0, 0, 0, jst), []BehaviorCondition{{EventName: "search", Times: 1, Comparison: "at_least"}})
	shown := register(inPeriod, []BehaviorCondition{{EventName: "begin_checkout", Times: 1, Comparison: "at_least"}})
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	recordEvents(t, pool, []collect.Event{impression("v-7f3a", shown, at.Add(-time.Hour))})
	want := []string{"add_to_cart", "view_item"}

	_, got, err := NewDecider(pool).Decide(t.Context(), "v-7f3a", collect.Client{}, nil, at)

	if err != nil {
		t.Fatalf("Decide() failed: %v", err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Decide() condition event names mismatch (-want +got):\n%s", diff)
	}
}

func TestHandlerDecidesAfterRecording(t *testing.T) {
	t.Parallel()
	const website = "https://www.example.com"
	tests := []struct {
		name           string
		withImpression bool
		wantDecision   bool
	}{
		{name: "page_view_only", withImpression: false, wantDecision: true},
		{name: "impression_and_page_view", withImpression: true, wantDecision: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pool := pgtest.NewPool(t)
			now := time.Now()
			startsAt := now.Add(-time.Hour).Truncate(time.Minute)
			id := registerPopup(t, pool, Popup{
				Headline:      "Year-end sale now on",
				ButtonLabel:   "Shop the sale",
				ButtonURL:     "/sale",
				Path:          "/items/",
				PathMatch:     "prefix",
				StartsAt:      startsAt,
				EndsAt:        now.Add(time.Hour).Truncate(time.Minute),
				BehaviorMatch: "all",
			})
			recorder := &record.Recorder{Pool: pool}
			if err := recorder.CreateEventPartitions(t.Context(), startsAt); err != nil {
				t.Fatalf("creating event partitions: %v", err)
			}
			sentAtMs := now.UnixMilli()
			events := []*madeleinev1.Event{{EventId: pageViewID, Name: "page_view", Url: "/items/123", OccurredAtMs: sentAtMs}}
			if tt.withImpression {
				shown := &madeleinev1.Event{
					EventId:      "00000000-0000-4000-8000-000000000001",
					Name:         "popup_impression",
					Params:       map[string]*madeleinev1.Value{"popup_id": {Kind: &madeleinev1.Value_StringValue{StringValue: id}}},
					Url:          "/items/122",
					OccurredAtMs: sentAtMs - 1000,
				}
				events = append([]*madeleinev1.Event{shown}, events...)
			}
			body, err := proto.Marshal(&madeleinev1.CollectRequest{SentAtMs: sentAtMs, Events: events})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", bytes.NewReader(body))
			req.Header.Set("Origin", website)
			want := &madeleinev1.CollectResponse{}
			if tt.wantDecision {
				want.Decisions = []*madeleinev1.PopupDecision{{
					EventId: pageViewID,
					Popup:   &madeleinev1.Popup{PopupId: id, Headline: "Year-end sale now on", ButtonLabel: "Shop the sale", ButtonUrl: "/sale"},
					DelayMs: 5000,
				}}
			}
			rec := httptest.NewRecorder()

			(&collect.Handler{Recorder: recorder, Decider: NewDecider(pool), Origin: website}).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("POST /madeleine/v1/events: status = %d, want %d\n%s", rec.Code, http.StatusOK, rec.Body)
			}
			got := &madeleinev1.CollectResponse{}
			if err := proto.Unmarshal(rec.Body.Bytes(), got); err != nil {
				t.Fatalf("POST /madeleine/v1/events: reading the body as a CollectResponse: %v", err)
			}
			if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
				t.Errorf("POST /madeleine/v1/events: body mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDecideHoldsOutThePopupForTheControlGroup(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	sale := registerPopup(t, pool, Popup{
		Headline:       "Year-end sale now on",
		ButtonLabel:    "Shop the sale",
		ButtonURL:      "/sale",
		Path:           "/items/",
		PathMatch:      "prefix",
		StartsAt:       time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:         time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:  "all",
		HoldoutPercent: 20,
	})
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	tests := []struct {
		name      string
		visitorID string
		bucket    int
		want      []*madeleinev1.PopupDecision
	}{
		{
			name:      "bucket_below_the_percentage",
			visitorID: "QZ7LMB3XKD2W4PRTNVHYJ6CEFG",
			bucket:    19,
			want:      []*madeleinev1.PopupDecision{{EventId: pageViewID, Popup: &madeleinev1.Popup{PopupId: sale}, DelayMs: 5000, Holdout: true}},
		},
		{
			name:      "bucket_at_the_percentage",
			visitorID: "R4TKW2MXQZBN7DHJYC5LP3VEGA",
			bucket:    20,
			want: []*madeleinev1.PopupDecision{{
				EventId: pageViewID,
				Popup:   &madeleinev1.Popup{PopupId: sale, Headline: "Year-end sale now on", ButtonLabel: "Shop the sale", ButtonUrl: "/sale"},
				DelayMs: 5000,
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decider := &Decider{pool: pool, bucket: func(string, string) int { return tt.bucket }}
			events := []collect.Event{{ID: pageViewID, VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/items/123", OccurredAt: at, ReceivedAt: at}}

			got, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, got, protocmp.Transform()); diff != "" {
				t.Errorf("Decide(%q) decisions mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideComputesTheGroupFromTheUser(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	sale := Popup{
		Headline:       "Year-end sale now on",
		ButtonLabel:    "Shop the sale",
		ButtonURL:      "/sale",
		Path:           "/items/",
		PathMatch:      "prefix",
		StartsAt:       time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:         time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:  "all",
		HoldoutPercent: 20,
	}
	sale.ID = registerPopup(t, pool, sale)
	// A user is u: and the user ID of the latest period while logged in, and v: and the visitor ID otherwise.
	buckets := map[string]int{"u:u-1001": 10, "v:v-7f3a": 30, "v:v-8b41": 30}
	decider := &Decider{pool: pool, bucket: func(popupID, userKey string) int {
		bucket, ok := buckets[userKey]
		if popupID != sale.ID || !ok {
			t.Errorf("bucket(%q, %q) is called, want the popup %q and a user in %v", popupID, userKey, sale.ID, buckets)
		}
		return bucket
	}}
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	view := collect.Event{Name: "page_view", Params: map[string]any{}, URL: "/items/123", OccurredAt: at, ReceivedAt: at}
	// A search without a login in the same request ends the period of u-1001 after the page view.
	search := collect.Event{Name: "search", Params: map[string]any{"query": "coat"}, URL: "/search", OccurredAt: at.Add(time.Second), ReceivedAt: at.Add(time.Second)}
	tests := []struct {
		name        string
		visitorID   string
		userIDs     []string
		wantHoldout bool
	}{
		{name: "visitor_without_a_login", visitorID: "v-7f3a", userIDs: []string{""}, wantHoldout: false},
		{name: "user_id_in_a_browser", visitorID: "v-2c9d", userIDs: []string{"u-1001"}, wantHoldout: true},
		{name: "same_user_id_in_another_browser", visitorID: "v-5e21", userIDs: []string{"u-1001"}, wantHoldout: true},
		{name: "logout_after_the_trigger", visitorID: "v-8b41", userIDs: []string{"u-1001", ""}, wantHoldout: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []collect.Event{view, search}[:len(tt.userIDs)]
			for i := range events {
				events[i].VisitorID, events[i].UserID = tt.visitorID, tt.userIDs[i]
			}
			recordEvents(t, pool, events)

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if len(decisions) != 1 || decisions[0].GetHoldout() != tt.wantHoldout {
				t.Errorf("Decide(%q) = %v, want one decision with holdout %v", tt.visitorID, decisions, tt.wantHoldout)
			}
		})
	}
}

func TestDecideRemovesAHeldOutPopupFromTheCandidates(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	sale := registerPopup(t, pool, Popup{
		Headline:       "Year-end sale now on",
		ButtonLabel:    "Shop the sale",
		ButtonURL:      "/sale",
		Path:           "/items/",
		PathMatch:      "prefix",
		StartsAt:       time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:         time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:  "all",
		HoldoutPercent: 20,
	})
	const visitorID = "QZ7LMB3XKD2W4PRTNVHYJ6CEFG"
	heldOutAt := time.Date(2026, 12, 21, 10, 0, 5, 0, jst)
	recordEvents(t, pool, []collect.Event{{
		VisitorID:  visitorID,
		Name:       "popup_holdout",
		Params:     map[string]any{"popup_id": sale},
		URL:        "/items/123",
		OccurredAt: heldOutAt,
		ReceivedAt: heldOutAt,
	}})
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, jst)
	events := []collect.Event{{ID: pageViewID, VisitorID: visitorID, Name: "page_view", Params: map[string]any{}, URL: "/items/456", OccurredAt: at, ReceivedAt: at}}
	decider := &Decider{pool: pool, bucket: func(string, string) int { return 0 }}

	decisions, _, err := decider.Decide(t.Context(), visitorID, collect.Client{}, events, at)

	if err != nil {
		t.Fatalf("Decide(%q) failed: %v", visitorID, err)
	}
	if len(decisions) != 0 {
		t.Errorf("Decide(%q) after popup_holdout = %v, want no decisions", visitorID, decisions)
	}
}

func TestDecideFollowsThePriorityExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// These are the popups of Table 2 in PRD: Popup priority, registered in this order.
	coupon := registerPopup(t, pool, Popup{
		Headline:      "A coupon for your cart",
		ButtonLabel:   "Use the coupon",
		ButtonURL:     "/cart",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 11, 1, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2027, 1, 31, 23, 59, 0, 0, jst),
		Priority:      3,
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{EventName: "add_to_cart", Times: 1, Comparison: "at_least", Days: 1},
			{EventName: "purchase", Times: 1, Comparison: "less_than", Days: 1},
		},
	})
	sale := registerPopup(t, pool, Popup{
		Headline:      "Year-end sale now on",
		ButtonLabel:   "Shop the sale",
		ButtonURL:     "/sale",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 1, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		Priority:      2,
		BehaviorMatch: "all",
	})
	shipping := registerPopup(t, pool, Popup{
		Headline:      "Free shipping this month",
		ButtonLabel:   "See the details",
		ButtonURL:     "/shipping",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 10, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		Priority:      2,
		BehaviorMatch: "all",
	})
	const withCart, withoutCart, shownShipping = "QZ7LMB3XKD2W4PRTNVHYJ6CEFG", "H4N8WQ2RTZ6KJ3MXVB9PDCY7SE", "T6YBX3QK9PWM2HJR8DVZ4CNE7G"
	at := time.Date(2026, 12, 15, 10, 0, 0, 0, jst)
	addedAt := time.Date(2026, 12, 15, 9, 0, 0, 0, jst)
	recordEvents(t, pool, []collect.Event{
		{VisitorID: withCart, Name: "add_to_cart", Params: map[string]any{}, URL: "/items/123", OccurredAt: addedAt, ReceivedAt: addedAt},
		impression(shownShipping, shipping, addedAt),
	})
	tests := []struct {
		name      string
		visitorID string
		want      []string
	}{
		{name: "items_in_the_cart", visitorID: withCart, want: []string{coupon}},
		{name: "no_items_in_the_cart", visitorID: withoutCart, want: []string{shipping}},
		{name: "next_page_after_free_shipping", visitorID: shownShipping, want: []string{sale}},
	}
	decider := NewDecider(pool)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []collect.Event{{ID: pageViewID, VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/", OccurredAt: at, ReceivedAt: at}}

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideHoldsOutAPopupAgainAfterTheDays(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	sale := registerPopup(t, pool, Popup{
		Headline:       "Year-end sale now on",
		ButtonLabel:    "Shop the sale",
		ButtonURL:      "/sale",
		Path:           "/items/",
		PathMatch:      "prefix",
		StartsAt:       time.Date(2026, 12, 1, 0, 0, 0, 0, jst),
		EndsAt:         time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		RedisplayDays:  7,
		BehaviorMatch:  "all",
		HoldoutPercent: 20,
	})
	const visitorID = "QZ7LMB3XKD2W4PRTNVHYJ6CEFG"
	heldOutAt := time.Date(2026, 12, 1, 10, 0, 0, 0, jst)
	recordEvents(t, pool, []collect.Event{{
		VisitorID:  visitorID,
		Name:       "popup_holdout",
		Params:     map[string]any{"popup_id": sale},
		URL:        "/items/123",
		OccurredAt: heldOutAt,
		ReceivedAt: heldOutAt,
	}})
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, jst)
	events := []collect.Event{{ID: pageViewID, VisitorID: visitorID, Name: "page_view", Params: map[string]any{}, URL: "/items/456", OccurredAt: at, ReceivedAt: at}}
	want := []*madeleinev1.PopupDecision{{EventId: pageViewID, Popup: &madeleinev1.Popup{PopupId: sale}, DelayMs: 5000, Holdout: true}}
	decider := &Decider{pool: pool, bucket: func(string, string) int { return 0 }}

	got, _, err := decider.Decide(t.Context(), visitorID, collect.Client{}, events, at)

	if err != nil {
		t.Fatalf("Decide(%q) failed: %v", visitorID, err)
	}
	if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
		t.Errorf("Decide(%q) decisions mismatch (-want +got):\n%s", visitorID, diff)
	}
}

// discardStorage reads the files that the exporter stores and keeps none of them.
type discardStorage struct{}

func (discardStorage) Put(_ context.Context, _ string, body io.Reader) error {
	_, err := io.Copy(io.Discard, body)
	return err
}

func TestDecideKeepsAPopupShownAfterItsMonthOfEventsIsDropped(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	sale := registerPopup(t, pool, Popup{
		Headline:      "Members-only sale",
		ButtonLabel:   "Shop the sale",
		ButtonURL:     "/sale",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 9, 1, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2027, 3, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
	})
	const visitorID = "QZ7LMB3XKD2W4PRTNVHYJ6CEFG"
	recordEvents(t, pool, []collect.Event{impression(visitorID, sale, time.Date(2026, 9, 15, 12, 0, 0, 0, jst))})
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	exporter := &export.Exporter{Pool: pool, Storage: discardStorage{}}
	if err := exporter.Run(t.Context(), at); err != nil {
		t.Fatalf("Run(%v) failed: %v", at, err)
	}
	var dropped bool
	if err := pool.QueryRow(t.Context(), "SELECT to_regclass('events_2026_09') IS NULL").Scan(&dropped); err != nil {
		t.Fatal(err)
	}
	if !dropped {
		t.Fatalf("Run(%v) kept events_2026_09, want it dropped", at)
	}
	events := []collect.Event{{ID: pageViewID, VisitorID: visitorID, Name: "page_view", Params: map[string]any{}, URL: "/items/123", OccurredAt: at, ReceivedAt: at}}

	decisions, _, err := NewDecider(pool).Decide(t.Context(), visitorID, collect.Client{}, events, at)

	if err != nil {
		t.Fatalf("Decide(%q) failed: %v", visitorID, err)
	}
	if len(decisions) != 0 {
		t.Errorf("Decide(%q) after the month of the impression is dropped = %v, want no decisions", visitorID, decisions)
	}
}

func TestDecideFollowsTheFirstUseExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// This is the popup of Table 1 in PRD: Delivery conditions on first-use time.
	firstUsedFrom := time.Date(2027, 1, 1, 0, 0, 0, 0, jst)
	guide := registerPopup(t, pool, Popup{
		Headline:      "How to find recipes",
		ButtonLabel:   "Read the guide",
		ButtonURL:     "/guide",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2027, 1, 1, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2027, 1, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		FirstUsedFrom: &firstUsedFrom,
	})
	decider := NewDecider(pool)
	at := time.Date(2027, 1, 10, 10, 0, 0, 0, jst)
	tests := []struct {
		visitorID string
		// earlier are the occurrence times of the visitor's events before the page view at at, in the order in which they are recorded.
		earlier []time.Time
		want    []string
	}{
		{visitorID: "v-7f3a", earlier: []time.Time{time.Date(2027, 1, 8, 21, 30, 0, 0, jst)}, want: []string{guide}},
		{visitorID: "v-2c9d", earlier: []time.Time{time.Date(2026, 6, 15, 12, 0, 0, 0, jst)}, want: nil},
		{visitorID: "v-91be", earlier: nil, want: []string{guide}},
		{visitorID: "v-0a1b", earlier: []time.Time{time.Date(2027, 1, 1, 0, 0, 0, 0, jst)}, want: []string{guide}},
		// The event at 2026-12-31 23:55 was resent and arrived after the event at 2027-01-01 00:05.
		{visitorID: "v-4d6e", earlier: []time.Time{time.Date(2027, 1, 1, 0, 5, 0, 0, jst), time.Date(2026, 12, 31, 23, 55, 0, 0, jst)}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.visitorID, func(t *testing.T) {
			for _, e := range tt.earlier {
				recordEvents(t, pool, []collect.Event{{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: e, ReceivedAt: e}})
			}
			events := []collect.Event{{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: at, ReceivedAt: at}}
			recordEvents(t, pool, events)

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideShowsAPopupOnlyToUsersWhoStartedBeforeTheEnd(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	firstUsedBefore := time.Date(2026, 10, 1, 0, 0, 0, 0, jst)
	gift := registerPopup(t, pool, Popup{
		Headline:        "A gift for using the service for 3 months",
		ButtonLabel:     "Get the gift",
		ButtonURL:       "/gift",
		Path:            "/",
		PathMatch:       "prefix",
		StartsAt:        time.Date(2027, 1, 1, 0, 0, 0, 0, jst),
		EndsAt:          time.Date(2027, 1, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:   "all",
		FirstUsedBefore: &firstUsedBefore,
	})
	decider := NewDecider(pool)
	at := time.Date(2027, 1, 10, 10, 0, 0, 0, jst)
	tests := []struct {
		visitorID string
		firstUse  time.Time
		want      []string
	}{
		{visitorID: "v-7f3a", firstUse: time.Date(2026, 9, 30, 23, 59, 0, 0, jst), want: []string{gift}},
		{visitorID: "v-2c9d", firstUse: time.Date(2026, 10, 1, 0, 0, 0, 0, jst), want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.visitorID, func(t *testing.T) {
			recordEvents(t, pool, []collect.Event{{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: tt.firstUse, ReceivedAt: tt.firstUse}})
			events := []collect.Event{{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: at, ReceivedAt: at}}
			recordEvents(t, pool, events)

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideTakesTheFirstUseFromThePeriodsOfTheUser(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	firstUsedFrom := time.Date(2027, 1, 1, 0, 0, 0, 0, jst)
	guide := registerPopup(t, pool, Popup{
		Headline:      "How to find recipes",
		ButtonLabel:   "Read the guide",
		ButtonURL:     "/guide",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2027, 1, 1, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2027, 1, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		FirstUsedFrom: &firstUsedFrom,
	})
	// u-1001 started on v-7f3a in 2026 and logged out of it on 2027-01-09. On 2027-01-08, u-1001 started using v-5e21.
	recordEvents(t, pool, []collect.Event{
		{VisitorID: "v-7f3a", UserID: "u-1001", Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: time.Date(2026, 12, 1, 9, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, jst)},
		{VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: time.Date(2027, 1, 9, 9, 0, 0, 0, jst), ReceivedAt: time.Date(2027, 1, 9, 9, 0, 0, 0, jst)},
		{VisitorID: "v-5e21", UserID: "u-1001", Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: time.Date(2027, 1, 8, 9, 0, 0, 0, jst), ReceivedAt: time.Date(2027, 1, 8, 9, 0, 0, 0, jst)},
	})
	at := time.Date(2027, 1, 10, 10, 0, 0, 0, jst)
	tests := []struct {
		name      string
		visitorID string
		userID    string
		want      []string
	}{
		{name: "user_id_on_a_new_browser", visitorID: "v-5e21", userID: "u-1001", want: nil},
		{name: "after_logout", visitorID: "v-7f3a", want: []string{guide}},
	}
	decider := NewDecider(pool)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []collect.Event{{VisitorID: tt.visitorID, UserID: tt.userID, Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: at, ReceivedAt: at}}
			recordEvents(t, pool, events)

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideFollowsTheLanguageAndVersionExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// This is the popup of Table 1 in PRD: Delivery conditions on language and app version.
	from, _ := ParseVersion("3.2.0")
	saving := registerPopup(t, pool, Popup{
		Headline:       "Save recipes to cook later",
		ButtonLabel:    "Try it",
		ButtonURL:      "/saved",
		IOSScreen:      "home",
		AndroidScreen:  "home",
		StartsAt:       time.Date(2027, 1, 1, 0, 0, 0, 0, jst),
		EndsAt:         time.Date(2027, 1, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:  "all",
		Languages:      []string{"ja"},
		AppVersionFrom: &from,
	})
	decider := NewDecider(pool)
	at := time.Date(2027, 1, 10, 10, 0, 0, 0, jst)
	tests := []struct {
		visitorID string
		client    collect.Client
		want      []string
	}{
		{visitorID: "v-7f3a", client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_IOS, Language: "ja-JP", AppVersion: "3.2.1"}, want: []string{saving}},
		{visitorID: "v-2c9d", client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_ANDROID, Language: "ja-JP", AppVersion: "3.1.4"}, want: nil},
		{visitorID: "v-91be", client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_IOS, Language: "en-US", AppVersion: "3.2.1"}, want: nil},
		{visitorID: "v-4d6e", client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_IOS, Language: "JA", AppVersion: "3.2"}, want: []string{saving}},
		{visitorID: "v-5e21", client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_IOS, Language: "jav", AppVersion: "3.2.1"}, want: nil},
		{visitorID: "v-8f1a", client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_IOS, Language: "ja", AppVersion: "3.10"}, want: []string{saving}},
		{visitorID: "v-0a1b", client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_IOS, Language: "ja", AppVersion: "3.2.1-beta"}, want: nil},
		{visitorID: "v-3c4d", client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_IOS, AppVersion: "3.2.1"}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.visitorID, func(t *testing.T) {
			events := []collect.Event{{VisitorID: tt.visitorID, Name: "screen_view", Params: map[string]any{}, ScreenName: "home", OccurredAt: at, ReceivedAt: at}}
			recordEvents(t, pool, events)

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, tt.client, events, at)

			if err != nil {
				t.Fatalf("Decide(%q, %+v) failed: %v", tt.visitorID, tt.client, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q, %+v) popup IDs mismatch (-want +got):\n%s", tt.visitorID, tt.client, diff)
			}
		})
	}
}

func TestDecideChecksAppVersionsOnlyInApps(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	before, _ := ParseVersion("4")
	update := registerPopup(t, pool, Popup{
		Headline:         "A new version is available",
		ButtonLabel:      "Update",
		ButtonURL:        "/update",
		Path:             "/",
		PathMatch:        "prefix",
		IOSScreen:        "home",
		StartsAt:         time.Date(2027, 1, 1, 0, 0, 0, 0, jst),
		EndsAt:           time.Date(2027, 1, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:    "all",
		AppVersionBefore: &before,
	})
	decider := NewDecider(pool)
	at := time.Date(2027, 1, 10, 10, 0, 0, 0, jst)
	tests := []struct {
		name   string
		client collect.Client
		event  collect.Event
		want   []string
	}{
		{
			name:   "website",
			client: collect.Client{Language: "ja"},
			event:  collect.Event{VisitorID: "v-7f3a", Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: at, ReceivedAt: at},
			want:   []string{update},
		},
		{
			name:   "app_below_the_upper_version",
			client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_IOS, Language: "ja", AppVersion: "3.99"},
			event:  collect.Event{VisitorID: "v-2c9d", Name: "screen_view", Params: map[string]any{}, ScreenName: "home", OccurredAt: at, ReceivedAt: at},
			want:   []string{update},
		},
		{
			name:   "app_at_the_upper_version",
			client: collect.Client{Platform: madeleinev1.Platform_PLATFORM_IOS, Language: "ja", AppVersion: "4.0.0"},
			event:  collect.Event{VisitorID: "v-91be", Name: "screen_view", Params: map[string]any{}, ScreenName: "home", OccurredAt: at, ReceivedAt: at},
			want:   nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []collect.Event{tt.event}
			recordEvents(t, pool, events)

			decisions, _, err := decider.Decide(t.Context(), tt.event.VisitorID, tt.client, events, at)

			if err != nil {
				t.Fatalf("Decide(%+v) failed: %v", tt.client, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%+v) popup IDs mismatch (-want +got):\n%s", tt.client, diff)
			}
		})
	}
}

func TestDecideFollowsTheUserPropertyExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	recorder := &record.Recorder{Pool: pool}
	setAt := time.Date(2026, 12, 20, 10, 0, 0, 0, jst)
	// u-1001 logged in on v-7f3a, and u-2002 on v-2c9d, which the family uses after u-2002 logs out.
	logins := []collect.Event{
		{VisitorID: "v-7f3a", UserID: "u-1001", Name: "page_view", Params: map[string]any{}, URL: "/mypage", OccurredAt: setAt, ReceivedAt: setAt},
		{VisitorID: "v-2c9d", UserID: "u-2002", Name: "page_view", Params: map[string]any{}, URL: "/mypage", OccurredAt: setAt, ReceivedAt: setAt},
	}
	recordEvents(t, pool, logins)
	if err := recorder.SetUserProperties(t.Context(), "v-7f3a", []collect.UserProperty{{Name: "plan", Value: "premium", SetAt: setAt}}); err != nil {
		t.Fatal(err)
	}
	if err := recorder.SetUserProperties(t.Context(), "v-2c9d", []collect.UserProperty{{Name: "plan", Value: "free", SetAt: setAt}}); err != nil {
		t.Fatal(err)
	}
	// This is the popup of Table 1 in PRD: Delivery conditions on user properties.
	upgrade := registerPopup(t, pool, Popup{
		Headline:               "Try the premium plan",
		ButtonLabel:            "See the plans",
		ButtonURL:              "/plans",
		Path:                   "/",
		PathMatch:              "prefix",
		StartsAt:               time.Date(2027, 1, 1, 0, 0, 0, 0, jst),
		EndsAt:                 time.Date(2027, 1, 31, 23, 59, 0, 0, jst),
		BehaviorMatch:          "all",
		UserPropertyConditions: []UserPropertyCondition{{Name: "plan", Comparison: "in", StringValues: []string{"free"}}},
	})
	decider := NewDecider(pool)
	at := time.Date(2027, 1, 10, 10, 0, 0, 0, jst)
	tests := []struct {
		name      string
		visitorID string
		userID    string
		want      []string
	}{
		{name: "premium", visitorID: "v-7f3a", userID: "u-1001", want: nil},
		{name: "free", visitorID: "v-2c9d", userID: "u-2002", want: []string{upgrade}},
		{name: "not_logged_in", visitorID: "v-91be", want: nil},
		{name: "family_after_logout", visitorID: "v-2c9d", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []collect.Event{{VisitorID: tt.visitorID, UserID: tt.userID, Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: at, ReceivedAt: at}}
			recordEvents(t, pool, events)

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.visitorID, diff)
			}
		})
	}
}

func TestDecideComparesNumberUserProperties(t *testing.T) {
	tests := []struct {
		name       string
		comparison string
		value      any
		wantShown  bool
	}{
		{name: "at_least_equal", comparison: "at_least", value: 100.0, wantShown: true},
		{name: "at_least_below", comparison: "at_least", value: 99.5, wantShown: false},
		{name: "at_most_equal", comparison: "at_most", value: 100.0, wantShown: true},
		{name: "at_most_above", comparison: "at_most", value: 100.5, wantShown: false},
		{name: "greater_than_equal", comparison: "greater_than", value: 100.0, wantShown: false},
		{name: "greater_than_above", comparison: "greater_than", value: 100.5, wantShown: true},
		{name: "less_than_equal", comparison: "less_than", value: 100.0, wantShown: false},
		{name: "less_than_below", comparison: "less_than", value: 99.5, wantShown: true},
		{name: "string_value", comparison: "at_least", value: "100", wantShown: false},
		{name: "cleared_value", comparison: "at_least", value: nil, wantShown: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pool := pgtest.NewPool(t)
			const visitorID = "v-7f3a"
			at := time.Date(2027, 1, 10, 10, 0, 0, 0, jst)
			property := collect.UserProperty{Name: "points", Value: tt.value, SetAt: at.Add(-time.Hour)}
			if err := (&record.Recorder{Pool: pool}).SetUserProperties(t.Context(), visitorID, []collect.UserProperty{property}); err != nil {
				t.Fatal(err)
			}
			reward := registerPopup(t, pool, Popup{
				Headline:               "Exchange your points",
				ButtonLabel:            "See the rewards",
				ButtonURL:              "/rewards",
				Path:                   "/",
				PathMatch:              "prefix",
				StartsAt:               time.Date(2027, 1, 1, 0, 0, 0, 0, jst),
				EndsAt:                 time.Date(2027, 1, 31, 23, 59, 0, 0, jst),
				BehaviorMatch:          "all",
				UserPropertyConditions: []UserPropertyCondition{{Name: "points", Comparison: tt.comparison, Number: 100}},
			})
			var want []string
			if tt.wantShown {
				want = []string{reward}
			}
			events := []collect.Event{{VisitorID: visitorID, Name: "page_view", Params: map[string]any{}, URL: "/recipes", OccurredAt: at, ReceivedAt: at}}
			recordEvents(t, pool, events)

			decisions, _, err := NewDecider(pool).Decide(t.Context(), visitorID, collect.Client{}, events, at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", visitorID, err)
			}
			if diff := cmp.Diff(want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) with points %v %s 100: popup IDs mismatch (-want +got):\n%s", visitorID, tt.value, tt.comparison, diff)
			}
		})
	}
}

func TestDecideFollowsTheCountryExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// This is the popup of Table 1 in PRD: Delivery conditions on country.
	coupon := registerPopup(t, pool, Popup{
		Headline:      "Free shipping within Japan",
		ButtonLabel:   "Get the coupon",
		ButtonURL:     "/coupons/shipping",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2027, 1, 1, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2027, 1, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		Countries:     []string{"JP"},
	})
	decider := NewDecider(pool)
	at := time.Date(2027, 1, 10, 10, 0, 0, 0, jst)
	tests := []struct {
		visitorID string
		client    collect.Client
		want      []string
	}{
		{visitorID: "v-7f3a", client: collect.Client{Language: "ja-JP", Country: "JP"}, want: []string{coupon}},
		{visitorID: "v-2c9d", client: collect.Client{Language: "en-US", Country: "JP"}, want: []string{coupon}},
		{visitorID: "v-91be", client: collect.Client{Language: "ja-JP", Country: "US"}, want: nil},
		{visitorID: "v-4d6e", client: collect.Client{Language: "ja-JP"}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.visitorID, func(t *testing.T) {
			events := []collect.Event{{VisitorID: tt.visitorID, Name: "page_view", Params: map[string]any{}, URL: "/items/123", OccurredAt: at, ReceivedAt: at}}
			recordEvents(t, pool, events)

			decisions, _, err := decider.Decide(t.Context(), tt.visitorID, tt.client, events, at)

			if err != nil {
				t.Fatalf("Decide(%q, %+v) failed: %v", tt.visitorID, tt.client, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q, %+v) popup IDs mismatch (-want +got):\n%s", tt.visitorID, tt.client, diff)
			}
		})
	}
}

// pageViewID is the event ID of the page view passed to Decide.
const pageViewID = "4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a"

// popupIDs returns the IDs of the popups in decisions, in order of decision.
func popupIDs(decisions []*madeleinev1.PopupDecision) []string {
	var ids []string
	for _, d := range decisions {
		ids = append(ids, d.GetPopup().GetPopupId())
	}
	return ids
}

func registerPopup(t *testing.T, pool *pgxpool.Pool, p Popup) string {
	t.Helper()
	// The form gives a popup the default priority unless the marketer chooses another.
	if p.Priority == 0 {
		p.Priority = defaultPriority
	}
	id, err := insertPopup(t.Context(), pool, p, nil)
	if err != nil {
		t.Fatalf("registering a popup: %v", err)
	}
	return id
}

func impression(visitorID, popupID string, at time.Time) collect.Event {
	return collect.Event{
		VisitorID:  visitorID,
		Name:       "popup_impression",
		Params:     map[string]any{"popup_id": popupID},
		URL:        "/items/123",
		OccurredAt: at,
		ReceivedAt: at,
	}
}

var eventCount atomic.Int64

func recordEvents(t *testing.T, pool *pgxpool.Pool, events []collect.Event) {
	t.Helper()
	recorder := &record.Recorder{Pool: pool}
	for i := range events {
		events[i].ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", eventCount.Add(1))
		if err := recorder.CreateEventPartitions(t.Context(), events[i].OccurredAt); err != nil {
			t.Fatalf("creating event partitions: %v", err)
		}
	}
	if err := recorder.Record(t.Context(), events); err != nil {
		t.Fatalf("recording events: %v", err)
	}
}

func TestDecideFollowsTheUserIDExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	// This is the popup of Table 2 in PRD: Linking user IDs.
	coupon := registerPopup(t, pool, Popup{
		Headline:      "A coupon for the items in your cart",
		ButtonLabel:   "Get the coupon",
		ButtonURL:     "/coupons/cart",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 21, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{EventName: "add_to_cart", Times: 1, Comparison: "at_least", Days: 1},
			{EventName: "purchase", Times: 1, Comparison: "less_than", Days: 1},
		},
	})
	decider := NewDecider(pool)
	steps := []struct {
		visitorID string
		userID    string
		at        time.Time
		name      string
		url       string
		want      []string
	}{
		{visitorID: "v-7f3a", userID: "u-1001", at: time.Date(2026, 12, 20, 15, 0, 0, 0, jst), name: "add_to_cart", url: "/items/101"},
		{visitorID: "v-5e21", at: time.Date(2026, 12, 21, 10, 0, 0, 0, jst), name: "page_view", url: "/items/101"},
		{visitorID: "v-5e21", userID: "u-1001", at: time.Date(2026, 12, 21, 10, 2, 0, 0, jst), name: "page_view", url: "/mypage", want: []string{coupon}},
		// Check at 14:00, when the add_to_cart of the past day still counts, that the popup is not shown only because it was already shown.
		{visitorID: "v-7f3a", userID: "u-1001", at: time.Date(2026, 12, 21, 14, 0, 0, 0, jst), name: "page_view", url: "/items/101"},
	}
	for _, s := range steps {
		events := []collect.Event{{VisitorID: s.visitorID, Name: s.name, Params: map[string]any{}, URL: s.url, OccurredAt: s.at, ReceivedAt: s.at, UserID: s.userID}}
		recordEvents(t, pool, events)

		decisions, _, err := decider.Decide(t.Context(), s.visitorID, collect.Client{}, events, s.at)

		if err != nil {
			t.Fatalf("Decide(%q, %s at %v) failed: %v", s.visitorID, s.name, s.at, err)
		}
		if diff := cmp.Diff(s.want, popupIDs(decisions)); diff != "" {
			t.Errorf("Decide(%q, %s at %v) popup IDs mismatch (-want +got):\n%s", s.visitorID, s.name, s.at, diff)
		}
		// The SDK sends the impression of a shown popup with the user ID at that time.
		for _, id := range popupIDs(decisions) {
			shown := impression(s.visitorID, id, s.at.Add(5*time.Second))
			shown.UserID = s.userID
			recordEvents(t, pool, []collect.Event{shown})
		}
	}
}

func TestDecideCountsEventsAfterLogoutAsAnotherUser(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	coupon := registerPopup(t, pool, Popup{
		Headline:      "A coupon for the items in your cart",
		ButtonLabel:   "Get the coupon",
		ButtonURL:     "/coupons/cart",
		Path:          "/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 21, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{EventName: "add_to_cart", Times: 1, Comparison: "at_least", Days: 1},
			{EventName: "purchase", Times: 1, Comparison: "less_than", Days: 1},
		},
	})
	decider := NewDecider(pool)
	// On a shared computer, u-1001 added an item to the cart and logged out, u-1002 made a purchase, and then u-1001 logged in again.
	steps := []struct {
		userID string
		at     time.Time
		name   string
		url    string
		want   []string
	}{
		{userID: "u-1001", at: time.Date(2026, 12, 21, 9, 0, 0, 0, jst), name: "add_to_cart", url: "/items/101", want: []string{coupon}},
		{at: time.Date(2026, 12, 21, 9, 30, 0, 0, jst), name: "page_view", url: "/"},
		{userID: "u-1002", at: time.Date(2026, 12, 21, 9, 40, 0, 0, jst), name: "page_view", url: "/mypage"},
		{userID: "u-1002", at: time.Date(2026, 12, 21, 9, 45, 0, 0, jst), name: "purchase", url: "/checkout"},
		{userID: "u-1001", at: time.Date(2026, 12, 21, 9, 50, 0, 0, jst), name: "page_view", url: "/mypage", want: []string{coupon}},
	}
	for _, s := range steps {
		events := []collect.Event{{VisitorID: "v-7f3a", Name: s.name, Params: map[string]any{}, URL: s.url, OccurredAt: s.at, ReceivedAt: s.at, UserID: s.userID}}
		recordEvents(t, pool, events)

		decisions, _, err := decider.Decide(t.Context(), "v-7f3a", collect.Client{}, events, s.at)

		if err != nil {
			t.Fatalf("Decide(%s of %q at %v) failed: %v", s.name, s.userID, s.at, err)
		}
		if diff := cmp.Diff(s.want, popupIDs(decisions)); diff != "" {
			t.Errorf("Decide(%s of %q at %v) popup IDs mismatch (-want +got):\n%s", s.name, s.userID, s.at, diff)
		}
	}
}

func TestDecideCountsASessionAcrossBrowsers(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	coupon := registerPopup(t, pool, Popup{
		Headline:      "A coupon for the items in your cart",
		ButtonLabel:   "Get the coupon",
		ButtonURL:     "/coupons/cart",
		Path:          "/cart",
		PathMatch:     "exact",
		StartsAt:      time.Date(2026, 12, 21, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{EventName: "add_to_cart", Times: 1, Comparison: "at_least"},
		},
	})
	// Each user added an item to the cart on a computer (pc) and then opened the cart page on a smartphone (phone) at at.
	tests := []struct {
		name   string
		pc     string
		phone  string
		userID string
		at     time.Time
		want   []string
	}{
		{name: "10 minutes later", pc: "v-7f3a", phone: "v-5e21", userID: "u-1001", at: time.Date(2026, 12, 21, 10, 10, 0, 0, jst), want: []string{coupon}},
		{name: "40 minutes later", pc: "v-2c9d", phone: "v-9e11", userID: "u-1002", at: time.Date(2026, 12, 21, 10, 40, 0, 0, jst), want: nil},
	}
	var events []collect.Event
	for _, tt := range tests {
		events = append(events, collect.Event{VisitorID: tt.pc, Name: "add_to_cart", Params: map[string]any{}, URL: "/items/101", OccurredAt: time.Date(2026, 12, 21, 10, 0, 0, 0, jst), ReceivedAt: time.Date(2026, 12, 21, 10, 0, 0, 0, jst), UserID: tt.userID})
	}
	recordEvents(t, pool, events)
	decider := NewDecider(pool)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trigger := []collect.Event{{VisitorID: tt.phone, Name: "page_view", Params: map[string]any{}, URL: "/cart", OccurredAt: tt.at, ReceivedAt: tt.at, UserID: tt.userID}}
			recordEvents(t, pool, trigger)

			decisions, _, err := decider.Decide(t.Context(), tt.phone, collect.Client{}, trigger, tt.at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.phone, err)
			}
			if diff := cmp.Diff(tt.want, popupIDs(decisions)); diff != "" {
				t.Errorf("Decide(%q) popup IDs mismatch (-want +got):\n%s", tt.phone, diff)
			}
		})
	}
}

func TestDecideCountsPageViewsAcrossBrowsers(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	help := registerPopup(t, pool, Popup{
		Headline:      "Let us help you choose",
		ButtonLabel:   "Ask us",
		ButtonURL:     "/support",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 21, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
		BehaviorConditions: []BehaviorCondition{
			{Path: "/items/", PathMatch: "prefix", Times: 3, Comparison: "at_least", Days: 1},
		},
	})
	decider := NewDecider(pool)
	// u-1001 viewed 2 items on a computer and then a third item on a smartphone.
	steps := []struct {
		visitorID string
		at        time.Time
		url       string
		want      []string
	}{
		{visitorID: "v-7f3a", at: time.Date(2026, 12, 21, 10, 0, 0, 0, jst), url: "/items/101"},
		{visitorID: "v-7f3a", at: time.Date(2026, 12, 21, 10, 1, 0, 0, jst), url: "/items/102"},
		{visitorID: "v-5e21", at: time.Date(2026, 12, 21, 20, 0, 0, 0, jst), url: "/items/103", want: []string{help}},
	}
	for _, s := range steps {
		events := []collect.Event{{VisitorID: s.visitorID, Name: "page_view", Params: map[string]any{}, URL: s.url, OccurredAt: s.at, ReceivedAt: s.at, UserID: "u-1001"}}
		recordEvents(t, pool, events)

		decisions, _, err := decider.Decide(t.Context(), s.visitorID, collect.Client{}, events, s.at)

		if err != nil {
			t.Fatalf("Decide(%q, page view of %q) failed: %v", s.visitorID, s.url, err)
		}
		if diff := cmp.Diff(s.want, popupIDs(decisions)); diff != "" {
			t.Errorf("Decide(%q, page view of %q) popup IDs mismatch (-want +got):\n%s", s.visitorID, s.url, diff)
		}
	}
}
