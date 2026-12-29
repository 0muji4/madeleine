package collect

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"

	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
)

func TestCorrect(t *testing.T) {
	at := func(h, m, s int) time.Time { return time.Date(2026, 12, 13, h, m, s, 0, time.UTC) }

	tests := []struct {
		name       string
		occurredAt time.Time // occurrence time measured by the browser's clock
		sentAt     time.Time // sent time measured by the browser's clock
		receivedAt time.Time
		want       time.Time
	}{
		{
			name:       "browser clock is 3 minutes behind",
			occurredAt: at(9, 58, 15),
			sentAt:     at(10, 2, 0),
			receivedAt: at(10, 5, 0),
			want:       at(10, 1, 15),
		},
		{
			name:       "browser clock is 2 minutes ahead",
			occurredAt: at(10, 7, 0),
			sentAt:     at(10, 7, 30),
			receivedAt: at(10, 5, 30),
			want:       at(10, 5, 0),
		},
		{
			name:       "browser clock is correct",
			occurredAt: at(10, 0, 0),
			sentAt:     at(10, 0, 1),
			receivedAt: at(10, 0, 1),
			want:       at(10, 0, 0),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := correct(tt.occurredAt.UnixMilli(), tt.sentAt.UnixMilli(), tt.receivedAt)
			if !got.Equal(tt.want) {
				t.Errorf("correct() = %v, want %v", got, tt.want)
			}
		})
	}
}

const website = "https://www.example.com"

type fakeRecorder struct {
	events     []Event
	properties []UserProperty
	err        error
}

func (f *fakeRecorder) Record(_ context.Context, events []Event) error {
	f.events = events
	return f.err
}

func (f *fakeRecorder) SetUserProperties(_ context.Context, _ string, properties []UserProperty) error {
	f.properties = properties
	return nil
}

type fakeDecider struct {
	decisions []*madeleinev1.PopupDecision
	names     []string
	err       error
	// visitorID, client, events and at are the values that Decide received.
	visitorID string
	client    Client
	events    []Event
	at        time.Time
}

func (f *fakeDecider) Decide(_ context.Context, visitorID string, client Client, events []Event, at time.Time) ([]*madeleinev1.PopupDecision, []string, error) {
	f.visitorID, f.client, f.events, f.at = visitorID, client, events, at
	return f.decisions, f.names, f.err
}

func TestHandler(t *testing.T) {
	valid, err := proto.Marshal(&madeleinev1.CollectRequest{
		SentAtMs: 1797160920000,
		Events: []*madeleinev1.Event{{
			EventId: "7c9e6679-7425-40de-944b-e07fc1f90ae7",
			Name:    "add_to_cart",
			Params: map[string]*madeleinev1.Value{
				"item_id":  {Kind: &madeleinev1.Value_StringValue{StringValue: "123"}},
				"price":    {Kind: &madeleinev1.Value_IntValue{IntValue: 2980}},
				"discount": {Kind: &madeleinev1.Value_DoubleValue{DoubleValue: 0.1}},
				"gift":     {Kind: &madeleinev1.Value_BoolValue{BoolValue: true}},
			},
			Url:          "/items/123",
			OccurredAtMs: 1797160695000,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	const visitor = "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"
	converted := []Event{{
		ID:        "7c9e6679-7425-40de-944b-e07fc1f90ae7",
		VisitorID: visitor,
		Name:      "add_to_cart",
		Params:    map[string]any{"item_id": "123", "price": int64(2980), "discount": 0.1, "gift": true},
		URL:       "/items/123",
	}}

	tests := []struct {
		name       string
		origin     []string
		body       []byte
		recordErr  error
		wantStatus int
		wantCookie bool
		wantEvents []Event
	}{
		{
			name:       "valid request",
			origin:     []string{website},
			body:       valid,
			wantStatus: http.StatusOK,
			wantCookie: true,
			wantEvents: converted,
		},
		{
			name:       "body is not a CollectRequest",
			origin:     []string{website},
			body:       []byte("not a protocol buffers message"),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "recording fails",
			origin:     []string{website},
			body:       valid,
			recordErr:  errors.New("database is down"),
			wantStatus: http.StatusServiceUnavailable,
			wantCookie: true,
			wantEvents: converted,
		},
		{
			name:       "body is 64 KiB",
			origin:     []string{website},
			body:       make([]byte, 64<<10),
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "body exceeds 64 KiB",
			origin:     []string{website},
			body:       make([]byte, 64<<10+1),
			wantStatus: http.StatusRequestEntityTooLarge,
		},
		{
			name:       "origin is another site",
			origin:     []string{"https://attacker.example"},
			body:       valid,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "origin is missing",
			body:       valid,
			wantStatus: http.StatusForbidden,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &fakeRecorder{err: tt.recordErr}
			rec := httptest.NewRecorder()

			req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", bytes.NewReader(tt.body))
			req.AddCookie(&http.Cookie{Name: visitorCookie, Value: visitor})
			req.Header["Origin"] = tt.origin

			(&Handler{Recorder: recorder, Decider: &fakeDecider{}, Origin: website}).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Set-Cookie") != ""; got != tt.wantCookie {
				t.Errorf("Set-Cookie is present = %t, want %t", got, tt.wantCookie)
			}
			// TestCorrect checks the time correction, so this test does not compare times.
			for i := range recorder.events {
				recorder.events[i].OccurredAt = time.Time{}
				recorder.events[i].ReceivedAt = time.Time{}
			}
			if !reflect.DeepEqual(recorder.events, tt.wantEvents) {
				t.Errorf("recorded %+v, want %+v", recorder.events, tt.wantEvents)
			}
		})
	}
}

func TestHandlerReturnsTheDecisionsForTheEvents(t *testing.T) {
	const visitor = "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"
	const sentAtMs = 1797160920000
	body, err := proto.Marshal(&madeleinev1.CollectRequest{
		SentAtMs: sentAtMs,
		Language: "ja-JP",
		Events: []*madeleinev1.Event{
			{EventId: "4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a", Name: "page_view", Url: "/items/123", OccurredAtMs: sentAtMs - 1000},
			{EventId: "7c9e6679-7425-40de-944b-e07fc1f90ae7", Name: "add_to_cart", Url: "/items/123", OccurredAtMs: sentAtMs - 500},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", bytes.NewReader(body))
	req.AddCookie(&http.Cookie{Name: visitorCookie, Value: visitor})
	req.Header.Set("Origin", website)
	decision := &madeleinev1.PopupDecision{
		EventId: "4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a",
		Popup:   &madeleinev1.Popup{PopupId: "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21", Headline: "Year-end sale now on", ButtonLabel: "Shop the sale", ButtonUrl: "/sale"},
		DelayMs: 5000,
	}
	decider := &fakeDecider{decisions: []*madeleinev1.PopupDecision{decision}, names: []string{"add_to_cart"}}
	want := &madeleinev1.CollectResponse{
		Decisions:           []*madeleinev1.PopupDecision{decision},
		ConditionEventNames: []string{"add_to_cart"},
	}
	// httptest.NewRequest connects from 192.0.2.1, which addressCountries returns as the country.
	wantClient := Client{Language: "ja-JP", Country: "192.0.2.1"}
	wantEventIDs := []string{"4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a", "7c9e6679-7425-40de-944b-e07fc1f90ae7"}
	const wantContentType = "application/protobuf"
	rec := httptest.NewRecorder()

	before := time.Now()
	(&Handler{Recorder: &fakeRecorder{}, Decider: decider, Locator: Locator{Countries: addressCountries{}}, Origin: website}).ServeHTTP(rec, req)
	after := time.Now()

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /madeleine/v1/events: status = %d, want %d\n%s", rec.Code, http.StatusOK, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != wantContentType {
		t.Errorf("POST /madeleine/v1/events: Content-Type = %q, want %q", got, wantContentType)
	}
	got := &madeleinev1.CollectResponse{}
	if err := proto.Unmarshal(rec.Body.Bytes(), got); err != nil {
		t.Fatalf("POST /madeleine/v1/events: reading the body %x as a CollectResponse: %v", rec.Body.Bytes(), err)
	}
	if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
		t.Errorf("POST /madeleine/v1/events: body mismatch (-want +got):\n%s", diff)
	}
	if decider.visitorID != visitor {
		t.Errorf("Decide() got visitor ID %q, want %q", decider.visitorID, visitor)
	}
	if decider.client != wantClient {
		t.Errorf("Decide() got client %+v, want %+v", decider.client, wantClient)
	}
	var gotEventIDs []string
	for _, e := range decider.events {
		gotEventIDs = append(gotEventIDs, e.ID)
	}
	if diff := cmp.Diff(wantEventIDs, gotEventIDs); diff != "" {
		t.Errorf("event IDs passed to Decide() mismatch (-want +got):\n%s", diff)
	}
	if decider.at.Before(before) || decider.at.After(after) {
		t.Errorf("Decide() got %v, want the time the request was received, between %v and %v", decider.at, before, after)
	}
}

func TestHandlerLogsTheDurationAtTheDebugLevel(t *testing.T) {
	var logs bytes.Buffer
	original := slog.Default()
	t.Cleanup(func() { slog.SetDefault(original) })
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	const sentAtMs = 1797160920000
	body, err := proto.Marshal(&madeleinev1.CollectRequest{
		SentAtMs: sentAtMs,
		Events: []*madeleinev1.Event{
			{EventId: "4f9c1f0e-8f5a-4c3e-9d2b-1a7e6c5b4d3a", Name: "page_view", Url: "/items/123", OccurredAtMs: sentAtMs - 1000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", bytes.NewReader(body))
	req.Header.Set("Origin", website)
	wantLogged := []string{"msg=\"collect: responded\"", "duration="}

	(&Handler{Recorder: &fakeRecorder{}, Decider: &fakeDecider{}, Origin: website}).ServeHTTP(httptest.NewRecorder(), req)

	for _, want := range wantLogged {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("POST /madeleine/v1/events logged %q, want it to contain %q", logs.String(), want)
		}
	}
}

func TestHandlerReturns503WhenDecidingFails(t *testing.T) {
	body, err := proto.Marshal(&madeleinev1.CollectRequest{
		SentAtMs: 1797160920000,
		Events:   []*madeleinev1.Event{{EventId: "page-view", Name: "page_view", Url: "/items/123", OccurredAtMs: 1797160920000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", bytes.NewReader(body))
	req.Header.Set("Origin", website)
	decider := &fakeDecider{err: errors.New("database is down")}
	rec := httptest.NewRecorder()

	(&Handler{Recorder: &fakeRecorder{}, Decider: decider, Origin: website}).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST /madeleine/v1/events: status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestHandlerStopsReadingLargeBodies(t *testing.T) {
	body := &countingReader{remaining: 10 << 20}
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", body)
	req.Header.Set("Origin", website)
	rec := httptest.NewRecorder()

	(&Handler{Recorder: &fakeRecorder{}, Decider: &fakeDecider{}, Origin: website}).ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
	if body.read > 128<<10 {
		t.Errorf("read %d bytes of a 10 MiB body, want at most 128 KiB", body.read)
	}
}

// countingReader returns remaining bytes of zeros and counts the bytes read.
// Tests use it to check how much of the request body the handler read.
type countingReader struct {
	remaining, read int
}

func (c *countingReader) Read(p []byte) (int, error) {
	if c.remaining == 0 {
		return 0, io.EOF
	}
	n := min(len(p), c.remaining)
	clear(p[:n])
	c.remaining -= n
	c.read += n
	return n, nil
}

func TestHandlerDropsEventsOutsideTheAcceptedPeriod(t *testing.T) {
	// The corrected occurrence time is the reception time minus the difference between the sent time and the occurrence time.
	const sentAtMs = 1797160920000
	body, err := proto.Marshal(&madeleinev1.CollectRequest{
		SentAtMs: sentAtMs,
		Events: []*madeleinev1.Event{
			{EventId: "too-old", Name: "page_view", OccurredAtMs: sentAtMs - (72*time.Hour + time.Minute + time.Millisecond).Milliseconds()},
			{EventId: "oldest", Name: "page_view", OccurredAtMs: sentAtMs - (72*time.Hour + time.Minute).Milliseconds()},
			{EventId: "latest", Name: "page_view", OccurredAtMs: sentAtMs + time.Minute.Milliseconds()},
			{EventId: "too-new", Name: "page_view", OccurredAtMs: sentAtMs + (time.Minute + time.Millisecond).Milliseconds()},
			{EventId: "2-minutes-ahead", Name: "page_view", OccurredAtMs: sentAtMs + (2 * time.Minute).Milliseconds()},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder := &fakeRecorder{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", bytes.NewReader(body))
	req.Header.Set("Origin", website)

	(&Handler{Recorder: recorder, Decider: &fakeDecider{}, Origin: website}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var got []string
	for _, e := range recorder.events {
		got = append(got, e.ID)
	}
	if want := []string{"oldest", "latest"}; !reflect.DeepEqual(got, want) {
		t.Errorf("recorded event IDs %v, want %v", got, want)
	}
}

func TestAppHandler(t *testing.T) {
	const visitor = "QH4X7KD2MZB6JW3RNT5YPVLC2E"
	converted := []Event{{
		ID:         "c3a9e1f7-5b2d-4e8a-a6f0-9d4b7c1e2a38",
		VisitorID:  visitor,
		Name:       "screen_view",
		Params:     map[string]any{},
		ScreenName: "HomeViewController",
		UserID:     "u-1001",
	}}

	tests := []struct {
		name        string
		contentType string
		visitorID   string
		platform    madeleinev1.Platform
		cookie      []string
		wantStatus  int
		wantEvents  []Event
	}{
		{
			name:        "visitor ID in the body",
			contentType: "application/protobuf",
			visitorID:   visitor,
			platform:    madeleinev1.Platform_PLATFORM_IOS,
			wantStatus:  http.StatusOK,
			wantEvents:  converted,
		},
		{
			name:        "cookie of another visitor",
			contentType: "application/protobuf",
			visitorID:   visitor,
			platform:    madeleinev1.Platform_PLATFORM_IOS,
			cookie:      []string{visitorCookie + "=N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"},
			wantStatus:  http.StatusOK,
			wantEvents:  converted,
		},
		{
			name:        "content type that a page on another site makes the browser send",
			contentType: "text/plain;charset=UTF-8",
			visitorID:   visitor,
			platform:    madeleinev1.Platform_PLATFORM_IOS,
			wantStatus:  http.StatusUnsupportedMediaType,
		},
		{
			name:       "content type is missing",
			visitorID:  visitor,
			platform:   madeleinev1.Platform_PLATFORM_IOS,
			wantStatus: http.StatusUnsupportedMediaType,
		},
		{
			name:        "visitor ID is missing",
			contentType: "application/protobuf",
			platform:    madeleinev1.Platform_PLATFORM_IOS,
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "visitor ID is lowercase",
			contentType: "application/protobuf",
			visitorID:   "qh4x7kd2mzb6jw3rnt5ypvlc2e",
			platform:    madeleinev1.Platform_PLATFORM_IOS,
			wantStatus:  http.StatusBadRequest,
		},
		{
			name:        "platform is missing",
			contentType: "application/protobuf",
			visitorID:   visitor,
			wantStatus:  http.StatusBadRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := proto.Marshal(&madeleinev1.CollectRequest{
				SentAtMs:  1797160920000,
				VisitorId: tt.visitorID,
				Platform:  tt.platform,
				Events: []*madeleinev1.Event{{
					EventId:      "c3a9e1f7-5b2d-4e8a-a6f0-9d4b7c1e2a38",
					Name:         "screen_view",
					ScreenName:   "HomeViewController",
					OccurredAtMs: 1797160919000,
					UserId:       "u-1001",
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/madeleine/app/v1/events", bytes.NewReader(body))
			req.Header.Set("Content-Type", tt.contentType)
			req.Header["Cookie"] = tt.cookie
			recorder := &fakeRecorder{}
			rec := httptest.NewRecorder()

			(&AppHandler{Recorder: recorder, Decider: &fakeDecider{}}).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Set-Cookie"); got != "" {
				t.Errorf("Set-Cookie = %q, want none", got)
			}
			// TestCorrect checks the time correction, so this test does not compare times.
			for i := range recorder.events {
				recorder.events[i].OccurredAt = time.Time{}
				recorder.events[i].ReceivedAt = time.Time{}
			}
			if !reflect.DeepEqual(recorder.events, tt.wantEvents) {
				t.Errorf("recorded %+v, want %+v", recorder.events, tt.wantEvents)
			}
		})
	}
}

func TestAppHandlerPassesTheClientToDecide(t *testing.T) {
	body, err := proto.Marshal(&madeleinev1.CollectRequest{
		SentAtMs:   1797160920000,
		VisitorId:  "QH4X7KD2MZB6JW3RNT5YPVLC2E",
		Platform:   madeleinev1.Platform_PLATFORM_ANDROID,
		Language:   "ja-JP",
		AppVersion: "3.2.1",
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/madeleine/app/v1/events", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/protobuf")
	decider := &fakeDecider{}
	want := Client{Platform: madeleinev1.Platform_PLATFORM_ANDROID, Language: "ja-JP", AppVersion: "3.2.1"}

	(&AppHandler{Recorder: &fakeRecorder{}, Decider: decider}).ServeHTTP(httptest.NewRecorder(), req)

	if decider.client != want {
		t.Errorf("Decide() got client %+v, want %+v", decider.client, want)
	}
}

func TestHandlerPassesValidUserPropertiesToTheRecorder(t *testing.T) {
	const sentAtMs = 1797160920000
	str := func(v string) *madeleinev1.UserProperty_StringValue {
		return &madeleinev1.UserProperty_StringValue{StringValue: v}
	}
	num := func(v float64) *madeleinev1.UserProperty_NumberValue {
		return &madeleinev1.UserProperty_NumberValue{NumberValue: v}
	}
	body, err := proto.Marshal(&madeleinev1.CollectRequest{
		SentAtMs: sentAtMs,
		UserProperties: []*madeleinev1.UserProperty{
			{Name: "plan", Value: str("free"), SetAtMs: sentAtMs - 1000},
			{Name: "points", Value: num(120), SetAtMs: sentAtMs - 1000},
			{Name: "coupon", SetAtMs: sentAtMs - 1000},
			{Name: "registered_at", Value: &madeleinev1.UserProperty_TimeValueMs{TimeValueMs: 1796083200000}, SetAtMs: sentAtMs - 1000},
			{Name: strings.Repeat("a23456789_", 4), Value: str(strings.Repeat("あ", 100)), SetAtMs: sentAtMs - 1000},
			{Name: strings.Repeat("a23456789_", 4) + "x", Value: str("x"), SetAtMs: sentAtMs - 1000},
			{Name: "1plan", Value: str("x"), SetAtMs: sentAtMs - 1000},
			{Name: "plan-name", Value: str("x"), SetAtMs: sentAtMs - 1000},
			{Name: "note", Value: str(strings.Repeat("あ", 101)), SetAtMs: sentAtMs - 1000},
			{Name: "rate", Value: num(math.NaN()), SetAtMs: sentAtMs - 1000},
			{Name: "year_10000", Value: &madeleinev1.UserProperty_TimeValueMs{TimeValueMs: 253402300800000}, SetAtMs: sentAtMs - 1000},
			{Name: "future", Value: str("x"), SetAtMs: sentAtMs + 2*60*1000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", bytes.NewReader(body))
	req.AddCookie(&http.Cookie{Name: visitorCookie, Value: "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"})
	req.Header.Set("Origin", website)
	recorder := &fakeRecorder{}
	want := []UserProperty{
		{Name: "plan", Value: "free"},
		{Name: "points", Value: 120.0},
		{Name: "coupon"},
		{Name: "registered_at", Value: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{Name: strings.Repeat("a23456789_", 4), Value: strings.Repeat("あ", 100)},
	}

	(&Handler{Recorder: recorder, Decider: &fakeDecider{}, Origin: website}).ServeHTTP(httptest.NewRecorder(), req)

	// TestCorrect checks the time correction, so this test does not compare times.
	for i := range recorder.properties {
		recorder.properties[i].SetAt = time.Time{}
	}
	if diff := cmp.Diff(want, recorder.properties); diff != "" {
		t.Errorf("user properties passed to the recorder mismatch (-want +got):\n%s", diff)
	}
}

func TestAppHandlerRejectsRequestsOver300PerMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		body, err := proto.Marshal(&madeleinev1.CollectRequest{SentAtMs: 1797160920000, VisitorId: "QH4X7KD2MZB6JW3RNT5YPVLC2E", Platform: madeleinev1.Platform_PLATFORM_ANDROID})
		if err != nil {
			t.Fatal(err)
		}
		handler := &AppHandler{Recorder: &fakeRecorder{}, Decider: &fakeDecider{}}
		serve := func() *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodPost, "/madeleine/app/v1/events", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/protobuf")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec
		}
		// The clock in synctest.Test starts at 00:00:00 and advances with time.Sleep.
		time.Sleep(30 * time.Second)
		for i := range 300 {
			if rec := serve(); rec.Code != http.StatusOK {
				t.Fatalf("request %d: status = %d, want %d", i+1, rec.Code, http.StatusOK)
			}
		}

		rec := serve()
		if rec.Code != http.StatusTooManyRequests {
			t.Errorf("request 301: status = %d, want %d", rec.Code, http.StatusTooManyRequests)
		}
		if got := rec.Header().Get("Retry-After"); got != "30" {
			t.Errorf("request 301: Retry-After = %q, want %q", got, "30")
		}
	})
}

// addressCountries returns the IP address as its country, so that a test can see which address the Locator chose.
type addressCountries struct{}

func (addressCountries) Country(addr netip.Addr) string {
	return addr.String()
}

func TestLocatorTakesTheAddressThatTheFirstTrustedProxyAdded(t *testing.T) {
	tests := []struct {
		name      string
		proxies   int
		forwarded []string
		want      string
	}{
		{name: "no_proxy", proxies: 0, forwarded: []string{"198.51.100.9"}, want: "203.0.113.7"},
		{name: "load_balancer", proxies: 1, forwarded: []string{"198.51.100.9, 192.0.2.10"}, want: "192.0.2.10"},
		{name: "cdn_and_load_balancer", proxies: 2, forwarded: []string{"198.51.100.9, 192.0.2.10, 192.0.2.20"}, want: "192.0.2.10"},
		{name: "two_headers", proxies: 1, forwarded: []string{"198.51.100.9", "192.0.2.10"}, want: "192.0.2.10"},
		{name: "fewer_addresses_than_proxies", proxies: 2, forwarded: []string{"192.0.2.10"}, want: ""},
		{name: "not_an_address", proxies: 1, forwarded: []string{"unknown"}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil)
			req.RemoteAddr = "203.0.113.7:51234"
			req.Header["X-Forwarded-For"] = tt.forwarded

			got := Locator{Countries: addressCountries{}, TrustedProxies: tt.proxies}.country(req)

			if got != tt.want {
				t.Errorf("country() with %d proxies and X-Forwarded-For %q = %q, want %q", tt.proxies, tt.forwarded, got, tt.want)
			}
		})
	}
}

func TestLocatorFindsNoCountryWithoutADatabase(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", nil)

	if got := (Locator{}).country(req); got != "" {
		t.Errorf("country() without a database = %q, want none", got)
	}
}
