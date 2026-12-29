package userproperty

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// maxUsers is the maximum number of users in one request.
const maxUsers = 1000

// maxBodySize is the maximum size of a request body.
// 1,000 users with the longest user IDs, names and values of 4-byte characters for every name take about 13MB.
const maxBodySize = 16 << 20

// KeyHash is the SHA-256 hash of an API key.
type KeyHash [sha256.Size]byte

// ParseKeyHashes parses comma-separated SHA-256 hashes in hexadecimal. An empty s has no hash.
func ParseKeyHashes(s string) ([]KeyHash, error) {
	if s == "" {
		return nil, nil
	}
	var hashes []KeyHash
	for i, field := range strings.Split(s, ",") {
		b, err := hex.DecodeString(strings.TrimSpace(field))
		if err != nil || len(b) != sha256.Size {
			// Leave the value out of the error, because the operator may have written the API key itself.
			return nil, fmt.Errorf("value %d is not a SHA-256 hash of 64 hexadecimal digits", i+1)
		}
		hashes = append(hashes, KeyHash(b))
	}
	return hashes, nil
}

// APIHandler receives the values of user properties that the servers of the website and the app POST as JSON with an API key.
type APIHandler struct {
	Store Store
	// KeyHashes are the hashes of the API keys that the handler accepts. Without any, it rejects every request.
	KeyHashes []KeyHash
}

type apiRequest struct {
	Users []apiUser `json:"users"`
}

type apiUser struct {
	UserID     string         `json:"user_id"`
	Properties map[string]any `json:"properties"`
}

// invalidPart is a part of a request that breaks the rules.
type invalidPart struct {
	// Path is the place of the part, such as "users[1].properties.rank".
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type apiErrors struct {
	Errors []invalidPart `json:"errors"`
}

func (h *APIHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	receivedAt := time.Now()
	// Check the API key before reading the body, so that a request without one uses little memory.
	if !h.authorized(r) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "the API key is not valid", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		http.Error(w, "the request body is too large", http.StatusRequestEntityTooLarge)
		return
	}
	if err != nil {
		http.Error(w, "reading the request body failed", http.StatusBadRequest)
		return
	}
	req, err := decode(body)
	if err != nil {
		writeInvalid(w, []invalidPart{{Reason: err.Error()}})
		return
	}
	names, values, invalid := check(req)
	if len(invalid) > 0 {
		writeInvalid(w, invalid)
		return
	}
	err = h.store(r.Context(), names, values, receivedAt)
	if rejected, ok := errors.AsType[*NamesError](err); ok {
		writeInvalid(w, partsWithNames(req, rejected.Names))
		return
	}
	if err != nil {
		log.Printf("userproperty: storing the values of %d users: %v", len(req.Users), err)
		http.Error(w, "storing the user properties failed", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// store stores values, whose names are names, as set at setAt.
func (h *APIHandler) store(ctx context.Context, names []string, values []Value, setAt time.Time) error {
	if err := h.Store.AcceptUserPropertyNames(ctx, names); err != nil {
		return err
	}
	return h.Store.SetUserPropertiesByUserID(ctx, values, setAt)
}

// authorized reports whether r has an API key whose hash is one of h.KeyHashes.
func (h *APIHandler) authorized(r *http.Request) bool {
	scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	hash := sha256.Sum256([]byte(key))
	return slices.ContainsFunc(h.KeyHashes, func(accepted KeyHash) bool {
		return subtle.ConstantTimeCompare(hash[:], accepted[:]) == 1
	})
}

// decode parses body as one JSON object in the form of apiRequest.
func decode(body []byte) (apiRequest, error) {
	// The decoder replaces invalid bytes with U+FFFD without an error.
	if !utf8.Valid(body) {
		return apiRequest{}, errors.New("the request body is not UTF-8")
	}
	var req apiRequest
	decoder := json.NewDecoder(bytes.NewReader(body))
	// Without this, a misspelled key would succeed without setting any value.
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		return apiRequest{}, fmt.Errorf("the request body is not in the expected form: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return apiRequest{}, errors.New("the request body has data after the JSON object")
	}
	return req, nil
}

// check returns the names and values in req, and the parts of req that break the rules.
// The names and values are valid only when no part breaks the rules.
func check(req apiRequest) (names []string, values []Value, invalid []invalidPart) {
	if n := len(req.Users); n == 0 || n > maxUsers {
		return nil, nil, []invalidPart{{Path: "users", Reason: fmt.Sprintf("the request has %d users, not 1 to %d", n, maxUsers)}}
	}
	used := map[string]bool{}
	for i, u := range req.Users {
		if err := checkUserID(u.UserID); err != nil {
			invalid = append(invalid, invalidPart{Path: fmt.Sprintf("users[%d].user_id", i), Reason: err.Error()})
		}
		if len(u.Properties) == 0 {
			invalid = append(invalid, invalidPart{Path: fmt.Sprintf("users[%d].properties", i), Reason: "the user has no user property"})
		}
		for _, name := range slices.Sorted(maps.Keys(u.Properties)) {
			value, err := parseValue(u.Properties[name])
			if err := CheckName(name); err != nil {
				invalid = append(invalid, invalidPart{Path: propertyPath(i, name), Reason: err.Error()})
			}
			if err == nil {
				err = CheckValue(value)
			}
			if err != nil {
				invalid = append(invalid, invalidPart{Path: propertyPath(i, name), Reason: err.Error()})
			}
			used[name] = true
			values = append(values, Value{UserID: u.UserID, Name: name, Value: value})
		}
	}
	return slices.Sorted(maps.Keys(used)), values, invalid
}

// parseValue returns the value of a user property that value, a decoded JSON value, represents. An object {"time": "2026-12-01T09:00:00+09:00"} is a time.
func parseValue(value any) (any, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return value, nil
	}
	s, ok := object["time"].(string)
	if !ok || len(object) > 1 {
		return nil, errors.New("the object does not have only the name time with a string")
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, errors.New("the time is not in the format of RFC 3339 with a UTC offset, such as 2026-12-01T09:00:00+09:00")
	}
	return t, nil
}

// partsWithNames returns the parts of req that set the user properties names, which the delivery server cannot accept.
func partsWithNames(req apiRequest, names []string) []invalidPart {
	var parts []invalidPart
	for i, u := range req.Users {
		for _, name := range names {
			if _, ok := u.Properties[name]; ok {
				parts = append(parts, invalidPart{Path: propertyPath(i, name), Reason: fmt.Sprintf("the delivery server already has %d names of user properties", MaxNames)})
			}
		}
	}
	return parts
}

func propertyPath(user int, name string) string {
	return fmt.Sprintf("users[%d].properties.%s", user, name)
}

func writeInvalid(w http.ResponseWriter, parts []invalidPart) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	if err := json.NewEncoder(w).Encode(apiErrors{Errors: parts}); err != nil {
		log.Printf("userproperty: writing the response: %v", err)
	}
}
