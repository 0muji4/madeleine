package userproperty

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// fakeStore keeps the arguments of each call.
type fakeStore struct {
	names   []string
	batches [][]Value
	setAts  []time.Time
	// acceptErr is the error of AcceptUserPropertyNames.
	acceptErr error
	// setErr is the error of SetUserPropertiesByUserID after it stored setErrAfter batches.
	setErr      error
	setErrAfter int
}

func (s *fakeStore) AcceptUserPropertyNames(ctx context.Context, names []string) error {
	if s.acceptErr != nil {
		return s.acceptErr
	}
	s.names = append(s.names, names...)
	return nil
}

func (s *fakeStore) SetUserPropertiesByUserID(ctx context.Context, values []Value, setAt time.Time) error {
	if s.setErr != nil && len(s.batches) >= s.setErrAfter {
		return s.setErr
	}
	s.batches = append(s.batches, slices.Clone(values))
	s.setAts = append(s.setAts, setAt)
	return nil
}

// The hashes are the output of printf %s first-key | sha256sum, and of the same command with second-key.
const (
	firstKey   = "first-key"
	firstHash  = "9e24b55356ef2a121ab5fd1a3ee8a3c9191e837f3853e399a369e9044ff183f7"
	secondKey  = "second-key"
	secondHash = "f397f260a275cc4d42e7965c556167bf3f068aed491d35a8f5b38c8c2db96bb0"
)

func newAPIHandler(t *testing.T, store Store) *APIHandler {
	t.Helper()
	hashes, err := ParseKeyHashes(firstHash + ", " + secondHash)
	if err != nil {
		t.Fatalf("parsing the hashes of the API keys: %v", err)
	}
	return &APIHandler{Store: store, KeyHashes: hashes}
}

// apiCall returns the response of handler to body with the Authorization header authorization, or without the header if it is empty.
func apiCall(handler http.Handler, authorization, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/madeleine/v1/user-properties", strings.NewReader(body))
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAPIHandlerStoresTheValuesOfSeveralUsers(t *testing.T) {
	store := &fakeStore{}
	body := `{"users": [
		{"user_id": "u-1001", "properties": {"rank": "gold", "points": 1200, "registered_at": {"time": "2026-12-01T09:00:00+09:00"}}},
		{"user_id": "u-2002", "properties": {"rank": "silver", "coupon": null}}
	]}`
	wantNames := []string{"coupon", "points", "rank", "registered_at"}
	wantValues := []Value{
		{UserID: "u-1001", Name: "points", Value: 1200.0},
		{UserID: "u-1001", Name: "rank", Value: "gold"},
		{UserID: "u-1001", Name: "registered_at", Value: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{UserID: "u-2002", Name: "coupon"},
		{UserID: "u-2002", Name: "rank", Value: "silver"},
	}
	before := time.Now()

	rec := apiCall(newAPIHandler(t, store), "Bearer "+firstKey, body)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d\n%s", rec.Code, http.StatusNoContent, rec.Body)
	}
	if len(store.batches) != 1 {
		t.Fatalf("stored %d times, want once", len(store.batches))
	}
	if diff := cmp.Diff(wantNames, store.names); diff != "" {
		t.Errorf("names mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantValues, store.batches[0]); diff != "" {
		t.Errorf("values mismatch (-want +got):\n%s", diff)
	}
	if got := store.setAts[0]; got.Before(before) || got.After(time.Now()) {
		t.Errorf("set at %v, want the time of receipt", got)
	}
}

func TestAPIHandlerChecksTheAPIKey(t *testing.T) {
	const body = `{"users": [{"user_id": "u-1001", "properties": {"rank": "gold"}}]}`
	tests := []struct {
		name          string
		authorization string
		noHashes      bool
		wantStatus    int
	}{
		{name: "first_key", authorization: "Bearer " + firstKey, wantStatus: http.StatusNoContent},
		{name: "second_key", authorization: "Bearer " + secondKey, wantStatus: http.StatusNoContent},
		{name: "lowercase_scheme", authorization: "bearer " + firstKey, wantStatus: http.StatusNoContent},
		{name: "no_header", wantStatus: http.StatusUnauthorized},
		{name: "unknown_key", authorization: "Bearer third-key", wantStatus: http.StatusUnauthorized},
		{name: "hash_instead_of_key", authorization: "Bearer " + firstHash, wantStatus: http.StatusUnauthorized},
		{name: "empty_key", authorization: "Bearer ", wantStatus: http.StatusUnauthorized},
		{name: "another_scheme", authorization: "Basic " + firstKey, wantStatus: http.StatusUnauthorized},
		{name: "no_hashes_configured", authorization: "Bearer " + firstKey, noHashes: true, wantStatus: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}
			handler := newAPIHandler(t, store)
			if tt.noHashes {
				handler.KeyHashes = nil
			}

			rec := apiCall(handler, tt.authorization, body)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if stored := len(store.batches) > 0; stored != (tt.wantStatus == http.StatusNoContent) {
				t.Errorf("stored = %t with status %d", stored, rec.Code)
			}
		})
	}
}

// users returns the body of a request with n users.
func users(n int) string {
	list := make([]string, n)
	for i := range list {
		list[i] = fmt.Sprintf(`{"user_id": "u-%d", "properties": {"rank": "gold"}}`, i)
	}
	return `{"users": [` + strings.Join(list, ",") + `]}`
}

func TestAPIHandlerAcceptsUpTo1000Users(t *testing.T) {
	tests := []struct {
		name       string
		users      int
		wantStatus int
	}{
		{name: "1000_users", users: 1000, wantStatus: http.StatusNoContent},
		{name: "1001_users", users: 1001, wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := apiCall(newAPIHandler(t, &fakeStore{}), "Bearer "+firstKey, users(tt.users))

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestAPIHandlerReturnsEveryInvalidPartAndStoresNothing(t *testing.T) {
	valid := `{"user_id": "u-1001", "properties": {"rank": "gold"}}`
	tests := []struct {
		name string
		body string
		// want are the paths of the invalid parts.
		want []string
	}{
		{name: "several_parts", body: `{"users": [` + valid + `, {"user_id": "", "properties": {"1st": "x", "rank": true, "tags": ["a"]}}]}`,
			want: []string{"users[1].user_id", "users[1].properties.1st", "users[1].properties.rank", "users[1].properties.tags"}},
		{name: "invalid_name_and_value", body: `{"users": [{"user_id": "u-1", "properties": {"1st": true}}]}`, want: []string{"users[0].properties.1st", "users[0].properties.1st"}},
		{name: "long_string", body: `{"users": [{"user_id": "u-1", "properties": {"rank": "` + strings.Repeat("あ", 101) + `"}}]}`, want: []string{"users[0].properties.rank"}},
		{name: "time_without_an_offset", body: `{"users": [{"user_id": "u-1", "properties": {"registered_at": {"time": "2026-12-01T09:00:00"}}}]}`, want: []string{"users[0].properties.registered_at"}},
		{name: "time_as_a_number", body: `{"users": [{"user_id": "u-1", "properties": {"registered_at": {"time": 1796083200}}}]}`, want: []string{"users[0].properties.registered_at"}},
		{name: "time_with_another_name", body: `{"users": [{"user_id": "u-1", "properties": {"registered_at": {"time": "2026-12-01T09:00:00Z", "zone": "UTC"}}}]}`, want: []string{"users[0].properties.registered_at"}},
		{name: "time_in_year_0", body: `{"users": [{"user_id": "u-1", "properties": {"registered_at": {"time": "0000-12-01T09:00:00Z"}}}]}`, want: []string{"users[0].properties.registered_at"}},
		{name: "nul_in_string", body: `{"users": [{"user_id": "u-1", "properties": {"rank": "a\u0000"}}]}`, want: []string{"users[0].properties.rank"}},
		{name: "long_user_id", body: `{"users": [{"user_id": "` + strings.Repeat("a", 257) + `", "properties": {"rank": "gold"}}]}`, want: []string{"users[0].user_id"}},
		{name: "no_properties", body: `{"users": [{"user_id": "u-1"}]}`, want: []string{"users[0].properties"}},
		{name: "no_users", body: `{}`, want: []string{"users"}},
		{name: "misspelled_key", body: `{"users": [{"user_id": "u-1", "property": {"rank": "gold"}}]}`, want: []string{""}},
		{name: "number_out_of_range", body: `{"users": [{"user_id": "u-1", "properties": {"points": 1e999}}]}`, want: []string{""}},
		{name: "not_json", body: `user_id,rank`, want: []string{""}},
		{name: "two_objects", body: `{"users": [` + valid + `]}{}`, want: []string{""}},
		{name: "not_utf8", body: "{\"users\": [{\"user_id\": \"u-1\", \"properties\": {\"rank\": \"\x8b\xe0\"}}]}", want: []string{""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}

			rec := apiCall(newAPIHandler(t, store), "Bearer "+firstKey, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if diff := cmp.Diff(tt.want, invalidPaths(t, rec)); diff != "" {
				t.Errorf("paths of the invalid parts mismatch (-want +got):\n%s", diff)
			}
			if len(store.batches) > 0 {
				t.Errorf("stored %v, want nothing", store.batches)
			}
		})
	}
}

// invalidPaths returns the paths of the invalid parts in the response rec, and checks that each has a reason.
func invalidPaths(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	var res struct {
		Errors []struct{ Path, Reason string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("parsing the response: %v", err)
	}
	var paths []string
	for _, e := range res.Errors {
		if e.Reason == "" {
			t.Errorf("the part %q has no reason", e.Path)
		}
		paths = append(paths, e.Path)
	}
	return paths
}

func TestAPIHandlerReturnsTheNamesThatTheStoreCannotAccept(t *testing.T) {
	store := &fakeStore{acceptErr: &NamesError{Names: []string{"rank"}}}

	rec := apiCall(newAPIHandler(t, store), "Bearer "+firstKey, users(2))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	want := []string{"users[0].properties.rank", "users[1].properties.rank"}
	if diff := cmp.Diff(want, invalidPaths(t, rec)); diff != "" {
		t.Errorf("paths of the invalid parts mismatch (-want +got):\n%s", diff)
	}
}

func TestAPIHandlerReturns503WhenStoringFails(t *testing.T) {
	rec := apiCall(newAPIHandler(t, &fakeStore{setErr: errors.New("connection refused")}), "Bearer "+firstKey, users(1))

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestAPIHandlerRejectsLargeBodies(t *testing.T) {
	rec := apiCall(newAPIHandler(t, &fakeStore{}), "Bearer "+firstKey, strings.Repeat(" ", maxBodySize+1))

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestParseKeyHashesRejectsInvalidHashesWithoutShowingThem(t *testing.T) {
	for _, s := range []string{firstKey, firstHash + ",", firstHash[:62], firstHash + "00"} {
		_, err := ParseKeyHashes(s)
		if err == nil {
			t.Errorf("ParseKeyHashes(%q) succeeded, want an error", s)
			continue
		}
		if strings.Contains(err.Error(), firstKey) {
			t.Errorf("ParseKeyHashes(%q) = %q, which shows the value", s, err)
		}
	}
}
