//go:build integration

package popup

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/0muji4/madeleine/internal/collect"
	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
	"github.com/0muji4/madeleine/internal/pgtest"
	"github.com/0muji4/madeleine/internal/record"
)

func TestDecideFollowsTheExampleInThePRD(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	sale := registerPopup(t, pool, Popup{
		Headline:      "年末セール開催中",
		ButtonLabel:   "セール会場へ",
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
		want      string
	}{
		{name: "table_1_items", visitorID: "v-7f3a", path: "/items/123", at: time.Date(2026, 12, 21, 10, 0, 0, 0, jst), want: sale},
		{name: "table_1_cart", visitorID: "v-2c9d", path: "/cart", at: time.Date(2026, 12, 21, 10, 5, 0, 0, jst), want: ""},
		{name: "table_1_after_the_period", visitorID: "v-9e11", path: "/items/123", at: time.Date(2027, 1, 2, 9, 0, 0, 0, jst), want: ""},
		{name: "starts_at", visitorID: "v-start", path: "/items/123", at: time.Date(2026, 12, 20, 0, 0, 0, 0, jst), want: sale},
		{name: "before_starts_at", visitorID: "v-before", path: "/items/123", at: time.Date(2026, 12, 19, 23, 59, 59, 0, jst), want: ""},
		{name: "last_second_of_the_ends_at_minute", visitorID: "v-end", path: "/items/123", at: time.Date(2026, 12, 31, 23, 59, 59, 0, jst), want: sale},
		{name: "after_the_ends_at_minute", visitorID: "v-after", path: "/items/123", at: time.Date(2027, 1, 1, 0, 0, 0, 0, jst), want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := decider.Decide(t.Context(), tt.visitorID, tt.path, tt.at)
			if err != nil {
				t.Fatalf("Decide(%q, %q, %v) failed: %v", tt.visitorID, tt.path, tt.at, err)
			}
			if got.GetPopupId() != tt.want {
				t.Errorf("Decide(%q, %q, %v) = popup %q, want %q", tt.visitorID, tt.path, tt.at, got.GetPopupId(), tt.want)
			}
		})
	}
}

func TestDecideMatchesPaths(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	items := registerPopup(t, pool, Popup{
		Headline:      "年末セール開催中",
		ButtonLabel:   "セール会場へ",
		ButtonURL:     "/sale",
		Path:          "/items/",
		PathMatch:     "prefix",
		StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
		EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
		BehaviorMatch: "all",
	})
	cart := registerPopup(t, pool, Popup{
		Headline:      "送料無料まであと少し",
		ButtonLabel:   "商品を探す",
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
		want string
	}{
		{path: "/items/123", want: items},
		{path: "/items/", want: items},
		{path: "/items", want: ""},
		{path: "/cart", want: cart},
		{path: "/cart/", want: ""},
		{path: "/cart/123", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, _, err := decider.Decide(t.Context(), "v-7f3a", tt.path, at)
			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.path, err)
			}
			if got.GetPopupId() != tt.want {
				t.Errorf("Decide(%q) = popup %q, want %q", tt.path, got.GetPopupId(), tt.want)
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
			ButtonLabel:   "セール会場へ",
			ButtonURL:     "/sale",
			Path:          "/items/",
			PathMatch:     "prefix",
			StartsAt:      time.Date(2026, 12, 20, 0, 0, 0, 0, jst),
			EndsAt:        time.Date(2026, 12, 31, 23, 59, 0, 0, jst),
			BehaviorMatch: "all",
		})
	}
	older := register("年末セール開催中")
	newer := register("福袋の予約受付中")
	decider := NewDecider(pool)
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	shownAt := time.Date(2026, 12, 20, 12, 0, 0, 0, jst)

	tests := []struct {
		name        string
		visitorID   string
		impressions []collect.Event
		want        string
	}{
		{
			name:      "nothing_shown",
			visitorID: "v-new",
			want:      newer,
		},
		{
			name:        "newer_shown",
			visitorID:   "v-saw-newer",
			impressions: []collect.Event{impression("v-saw-newer", newer, shownAt)},
			want:        older,
		},
		{
			name:        "both_shown",
			visitorID:   "v-saw-both",
			impressions: []collect.Event{impression("v-saw-both", newer, shownAt), impression("v-saw-both", older, shownAt)},
			want:        "",
		},
		{
			name:        "newer_shown_to_another_visitor",
			visitorID:   "v-next-to-another",
			impressions: []collect.Event{impression("v-another", newer, shownAt)},
			want:        newer,
		},
		{
			name:        "newer_shown_before_starts_at",
			visitorID:   "v-saw-before",
			impressions: []collect.Event{impression("v-saw-before", newer, time.Date(2026, 12, 19, 12, 0, 0, 0, jst))},
			want:        newer,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recordEvents(t, pool, tt.impressions)

			got, _, err := decider.Decide(t.Context(), tt.visitorID, "/items/123", at)

			if err != nil {
				t.Fatalf("Decide(%q) failed: %v", tt.visitorID, err)
			}
			if got.GetPopupId() != tt.want {
				t.Errorf("Decide(%q) = popup %q, want %q (newer %q, older %q)", tt.visitorID, got.GetPopupId(), tt.want, newer, older)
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
			want := &madeleinev1.Popup{
				PopupId:     id,
				Headline:    "年末セール開催中",
				Body:        "全品10%オフ。12月31日まで。",
				ImageUrl:    tt.wantImageURL,
				ButtonLabel: "セール会場へ",
				ButtonUrl:   "/sale",
			}
			at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)

			got, _, err := NewDecider(pool).Decide(t.Context(), "v-7f3a", "/items/123", at)

			if err != nil {
				t.Fatalf("Decide() failed: %v", err)
			}
			if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
				t.Errorf("Decide() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDecideWaitsFiveSecondsForPopupsWithoutBehaviorConditions(t *testing.T) {
	t.Parallel()
	pool := pgtest.NewPool(t)
	storePopup(t, pool, nil, "")
	at := time.Date(2026, 12, 21, 10, 0, 0, 0, jst)
	const want = 5 * time.Second

	_, got, err := NewDecider(pool).Decide(t.Context(), "v-7f3a", "/items/123", at)

	if err != nil {
		t.Fatalf("Decide() failed: %v", err)
	}
	if got != want {
		t.Errorf("Decide() delay = %v, want %v", got, want)
	}
}

func TestHandlerDecidesAfterRecording(t *testing.T) {
	t.Parallel()
	const website = "https://www.example.com"
	const pageViewID = "00000000-0000-4000-8000-000000000002"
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
				Headline:      "年末セール開催中",
				ButtonLabel:   "セール会場へ",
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
					Popup:   &madeleinev1.Popup{PopupId: id, Headline: "年末セール開催中", ButtonLabel: "セール会場へ", ButtonUrl: "/sale"},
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

func registerPopup(t *testing.T, pool *pgxpool.Pool, p Popup) string {
	t.Helper()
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
