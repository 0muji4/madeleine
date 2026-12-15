package collect

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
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
		occurredAt time.Time // ブラウザの時計で測った発生日時
		sentAt     time.Time // ブラウザの時計で測った送信日時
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
	events []Event
	err    error
}

func (f *fakeRecorder) Record(_ context.Context, events []Event) error {
	f.events = events
	return f.err
}

type fakeDecider struct {
	popups map[string]*madeleinev1.Popup
	delay  time.Duration
	err    error
	calls  []decideCall
}

type decideCall struct {
	visitorID, path string
	at              time.Time
}

func (f *fakeDecider) Decide(_ context.Context, visitorID, path string, at time.Time) (*madeleinev1.Popup, time.Duration, error) {
	f.calls = append(f.calls, decideCall{visitorID: visitorID, path: path, at: at})
	return f.popups[path], f.delay, f.err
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
			// 日時の補正は TestCorrect で確かめるので、ここでは日時を比べない。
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

func TestHandlerReturnsDecisionsForPageViews(t *testing.T) {
	const visitor = "N7Q3Z5KXJ2M4R6TBWYCDEFGHIJ"
	const sentAtMs = 1797160920000
	body, err := proto.Marshal(&madeleinev1.CollectRequest{
		SentAtMs: sentAtMs,
		Events: []*madeleinev1.Event{
			{EventId: "page-view-items", Name: "page_view", Url: "/items/123?ref=mail", OccurredAtMs: sentAtMs - 1000},
			{EventId: "add-to-cart", Name: "add_to_cart", Url: "/items/123", OccurredAtMs: sentAtMs - 500},
			{EventId: "page-view-cart", Name: "page_view", Url: "/cart", OccurredAtMs: sentAtMs},
			{EventId: "page-view-broken-path", Name: "page_view", Url: "/items/%zz", OccurredAtMs: sentAtMs},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/events", bytes.NewReader(body))
	req.AddCookie(&http.Cookie{Name: visitorCookie, Value: visitor})
	req.Header.Set("Origin", website)
	sale := &madeleinev1.Popup{PopupId: "sale", Headline: "年末セール開催中", ButtonLabel: "セール会場へ", ButtonUrl: "/sale"}
	decider := &fakeDecider{popups: map[string]*madeleinev1.Popup{"/items/123": sale}, delay: 5 * time.Second}
	want := &madeleinev1.CollectResponse{
		Decisions: []*madeleinev1.PopupDecision{{EventId: "page-view-items", Popup: sale, DelayMs: 5000}},
	}
	wantPaths := []string{"/items/123", "/cart"}
	const wantContentType = "application/protobuf"
	rec := httptest.NewRecorder()

	before := time.Now()
	(&Handler{Recorder: &fakeRecorder{}, Decider: decider, Origin: website}).ServeHTTP(rec, req)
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
	var gotPaths []string
	for _, c := range decider.calls {
		gotPaths = append(gotPaths, c.path)
		if c.visitorID != visitor {
			t.Errorf("Decide(%q) got visitor ID %q, want %q", c.path, c.visitorID, visitor)
		}
		if c.at.Before(before) || c.at.After(after) {
			t.Errorf("Decide(%q) got %v, want the time the request was received, between %v and %v", c.path, c.at, before, after)
		}
	}
	if diff := cmp.Diff(wantPaths, gotPaths); diff != "" {
		t.Errorf("paths passed to Decide mismatch (-want +got):\n%s", diff)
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

// countingReader は、remaining バイトの 0 を返し、読まれたバイト数を数える。
// ハンドラーがリクエストボディをどこまで読んだかを、テストで確かめるために使う。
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
	// 補正後の発生日時は、受信日時から、送信日時と発生日時の差を引いた日時になる。
	const sentAtMs = 1797160920000
	body, err := proto.Marshal(&madeleinev1.CollectRequest{
		SentAtMs: sentAtMs,
		Events: []*madeleinev1.Event{
			{EventId: "too-old", Name: "page_view", OccurredAtMs: sentAtMs - (11*time.Minute + time.Millisecond).Milliseconds()},
			{EventId: "oldest", Name: "page_view", OccurredAtMs: sentAtMs - (11 * time.Minute).Milliseconds()},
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
