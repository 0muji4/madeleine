// Package collect receives the events that the website's SDK and the app's SDK send.
package collect

import (
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	madeleinev1 "github.com/0muji4/madeleine/internal/gen/madeleine/v1"
)

// maxBodySize is the maximum size of a request body that the handler accepts.
// The SDK sends request bodies of at most 64KiB because of the keepalive limit.
const maxBodySize = 64 << 10

// MaxAge is the 72 hours after which the app's SDK stops retrying, plus 1 minute for the error of the clock correction.
// The handler does not record older events.
const MaxAge = 72*time.Hour + time.Minute

// MaxAhead is the 1 minute allowed for the error of the clock correction. The handler does not record events whose corrected occurrence time is more than 1 minute after the reception time,
// because an event with a falsified future occurrence time would always come last when events are ordered by occurrence.
const MaxAhead = time.Minute

// Event is an event that the delivery server received and whose occurrence time it corrected.
type Event struct {
	ID        string
	VisitorID string
	Name      string
	// Each value of Params is a string, int64, float64 or bool.
	Params     map[string]any
	URL        string
	ScreenName string
	OccurredAt time.Time
	ReceivedAt time.Time
	// UserID is the user ID of the member who was logged in when the event occurred. It is empty if no one was logged in.
	UserID string
}

// Client is what the SDK reported about the browser or the app that sent a request.
type Client struct {
	// Platform is the platform of the SDK. The zero value is the website.
	Platform madeleinev1.Platform
	// Language is the language tag of the language that the user prefers most. It is empty if the SDK did not send one.
	Language string
	// AppVersion is the version of the app. It is empty for the website.
	AppVersion string
	// Country is the uppercase two-letter country code of the IP address of the request. It is empty if it was not found.
	Country string
}

// Countries finds the country of an IP address.
type Countries interface {
	// Country returns the uppercase two-letter country code of addr, or an empty string if it is not found.
	Country(addr netip.Addr) string
}

// Locator finds the country of the user who sent a request.
type Locator struct {
	// Countries is nil when the delivery server has no database of countries, and then no country is found.
	Countries Countries
	// TrustedProxies is the number of proxies in front of the delivery server, such as 1 for an Application Load Balancer.
	TrustedProxies int
}

// country returns the country of the IP address of the user who sent r, or an empty string if it is not found.
// The proxies append the address that connected to them to X-Forwarded-For, so the address that the first proxy added is
// the TrustedProxies-th from the right. The addresses on its left are the values that the user sent.
func (l Locator) country(r *http.Request) string {
	if l.Countries == nil {
		return ""
	}
	var addr netip.Addr
	if l.TrustedProxies == 0 {
		addrPort, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil {
			return ""
		}
		addr = addrPort.Addr()
	} else {
		var forwarded []string
		for _, header := range r.Header.Values("X-Forwarded-For") {
			forwarded = append(forwarded, strings.Split(header, ",")...)
		}
		if len(forwarded) < l.TrustedProxies {
			return ""
		}
		var err error
		addr, err = netip.ParseAddr(strings.TrimSpace(forwarded[len(forwarded)-l.TrustedProxies]))
		if err != nil {
			return ""
		}
	}
	return l.Countries.Country(addr)
}

// UserProperty is a value that the website or the app set as an attribute of the user, with its corrected time of setting.
type UserProperty struct {
	Name string
	// Value is a string or a float64, or nil when the website or the app cleared the value.
	Value any
	SetAt time.Time
}

// Recorder records the received events.
type Recorder interface {
	Record(ctx context.Context, events []Event) error
	// SetUserProperties stores properties as the values of the user of the latest period of the visitor visitorID,
	// except those set before the values stored for the same names.
	SetUserProperties(ctx context.Context, visitorID string, properties []UserProperty) error
}

// Decider decides the popups to show a visitor, triggered by events.
type Decider interface {
	// Decide returns the popups to show in client, triggered by the events of the visitor visitorID, and the event names used in behavior conditions,
	// which the SDK should send without waiting. at is the time when the request was accepted.
	Decide(ctx context.Context, visitorID string, client Client, events []Event, at time.Time) ([]*madeleinev1.PopupDecision, []string, error)
}

// Handler receives a CollectRequest that the website's SDK POSTs, passes it to the Recorder, and returns a CollectResponse.
type Handler struct {
	Recorder Recorder
	Decider  Decider
	Locator  Locator
	// Origin is the origin of the website (for example, https://www.example.com).
	// Browsers add an Origin header to same-origin POSTs as well, so a request that a page on another site makes the browser send has a different value.
	Origin string
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	receivedAt := time.Now()

	if r.Header.Get("Origin") != h.Origin {
		http.Error(w, "the origin is not allowed", http.StatusForbidden)
		return
	}
	req, ok := readRequest(w, r)
	if !ok {
		return
	}
	recordAndRespond(w, r, h.Recorder, h.Decider, h.Locator, req, setVisitorID(w, r), receivedAt)
}

// AppHandler receives a CollectRequest that the app's SDK POSTs with the visitor ID in the body, and returns a CollectResponse.
// Apps send no Origin header and keep no cookies, and a page on another site cannot read other users' visitor IDs, so it checks neither.
// Instead, it accepts only the Content-Type application/protobuf, which a page on another site cannot make the browser send.
type AppHandler struct {
	Recorder Recorder
	Decider  Decider
	Locator  Locator

	limiter visitorLimiter
}

func (h *AppHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	receivedAt := time.Now()
	// Browsers send this Content-Type to another origin only after a preflight, which the delivery server does not allow.
	if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/protobuf" {
		http.Error(w, "the content type is not application/protobuf", http.StatusUnsupportedMediaType)
		return
	}
	req, ok := readRequest(w, r)
	if !ok {
		return
	}
	visitor := req.GetVisitorId()
	if !validVisitorID(visitor) {
		http.Error(w, "the visitor ID is not valid", http.StatusBadRequest)
		return
	}
	if p := req.GetPlatform(); p != madeleinev1.Platform_PLATFORM_IOS && p != madeleinev1.Platform_PLATFORM_ANDROID {
		http.Error(w, "the platform is not iOS or Android", http.StatusBadRequest)
		return
	}
	if wait, ok := h.limiter.count(visitor); !ok {
		tooManyRequests(w, wait)
		return
	}
	recordAndRespond(w, r, h.Recorder, h.Decider, h.Locator, req, visitor, receivedAt)
}

// readRequest reads a CollectRequest from the body of r. If it cannot, it writes an error response and returns false.
func readRequest(w http.ResponseWriter, r *http.Request) (*madeleinev1.CollectRequest, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodySize))
	if errors.As(err, new(*http.MaxBytesError)) {
		http.Error(w, "the request body is too large", http.StatusRequestEntityTooLarge)
		return nil, false
	}
	if err != nil {
		http.Error(w, "reading the request body failed", http.StatusBadRequest)
		return nil, false
	}
	req := &madeleinev1.CollectRequest{}
	if err := proto.Unmarshal(body, req); err != nil {
		http.Error(w, "the request body is not a CollectRequest", http.StatusBadRequest)
		return nil, false
	}
	return req, true
}

// recordAndRespond records the events of req as the events of the visitor visitor, and writes the popups to show as a CollectResponse.
func recordAndRespond(w http.ResponseWriter, r *http.Request, recorder Recorder, decider Decider, locator Locator, req *madeleinev1.CollectRequest, visitor string, receivedAt time.Time) {
	events := make([]Event, 0, len(req.GetEvents()))
	for _, e := range req.GetEvents() {
		occurredAt := correct(e.GetOccurredAtMs(), req.GetSentAtMs(), receivedAt)
		if !accepted(occurredAt, receivedAt) {
			continue
		}
		events = append(events, Event{
			ID:         e.GetEventId(),
			VisitorID:  visitor,
			Name:       e.GetName(),
			Params:     params(e.GetParams()),
			URL:        e.GetUrl(),
			ScreenName: e.GetScreenName(),
			OccurredAt: occurredAt,
			ReceivedAt: receivedAt,
			UserID:     e.GetUserId(),
		})
	}

	// If recording fails, return 503 so that the SDK retries.
	if err := recorder.Record(r.Context(), events); err != nil {
		log.Printf("collect: recording %d events: %v", len(events), err)
		http.Error(w, "recording the events failed", http.StatusServiceUnavailable)
		return
	}
	// Store the user properties after the events, which can start a period of another user, and before deciding, which reads them.
	if err := recorder.SetUserProperties(r.Context(), visitor, userProperties(req, receivedAt)); err != nil {
		log.Printf("collect: storing user properties: %v", err)
		http.Error(w, "storing the user properties failed", http.StatusServiceUnavailable)
		return
	}
	// Decide after recording, so that a popup_impression in the same request counts as already shown.
	client := Client{Platform: req.GetPlatform(), Language: req.GetLanguage(), AppVersion: req.GetAppVersion(), Country: locator.country(r)}
	decisions, names, err := decider.Decide(r.Context(), visitor, client, events, receivedAt)
	if err != nil {
		log.Printf("collect: deciding popups: %v", err)
		http.Error(w, "deciding popups failed", http.StatusServiceUnavailable)
		return
	}
	res, err := proto.Marshal(&madeleinev1.CollectResponse{Decisions: decisions, ConditionEventNames: names})
	if err != nil {
		log.Printf("collect: marshaling the response: %v", err)
		http.Error(w, "building the response failed", http.StatusInternalServerError)
		return
	}
	// Return 200, not 204, even when the response has no values and its body is 0 bytes, so that the SDK handles a successful response in one way.
	w.Header().Set("Content-Type", "application/protobuf")
	w.WriteHeader(http.StatusOK)
	w.Write(res)
	slog.DebugContext(r.Context(), "collect: responded", "duration", time.Since(receivedAt), "events", len(events), "decisions", len(decisions))
}

// accepted reports whether the handler records an event, or stores a user property, whose corrected time is at.
func accepted(at, receivedAt time.Time) bool {
	return !at.Before(receivedAt.Add(-MaxAge)) && !at.After(receivedAt.Add(MaxAhead))
}

// userPropertyNamePattern matches a name that starts with a letter and has up to 40 letters, digits and underscores.
var userPropertyNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,39}$`)

// maxUserPropertyStringLength is the maximum number of characters of a string value of a user property.
const maxUserPropertyStringLength = 100

// userProperties returns the user properties of req that have a valid name and value, with corrected times of setting.
func userProperties(req *madeleinev1.CollectRequest, receivedAt time.Time) []UserProperty {
	var properties []UserProperty
	for _, p := range req.GetUserProperties() {
		setAt := correct(p.GetSetAtMs(), req.GetSentAtMs(), receivedAt)
		if !userPropertyNamePattern.MatchString(p.GetName()) || !accepted(setAt, receivedAt) {
			continue
		}
		property := UserProperty{Name: p.GetName(), SetAt: setAt}
		switch value := p.GetValue().(type) {
		case *madeleinev1.UserProperty_StringValue:
			if utf8.RuneCountInString(value.StringValue) > maxUserPropertyStringLength {
				continue
			}
			property.Value = value.StringValue
		case *madeleinev1.UserProperty_NumberValue:
			// NaN and infinities would compare as greater than every number in conditions.
			if math.IsNaN(value.NumberValue) || math.IsInf(value.NumberValue, 0) {
				continue
			}
			property.Value = value.NumberValue
		}
		properties = append(properties, property)
	}
	return properties
}

// correct regards the difference between the reception time and the sent time as the skew of the browser's clock, and corrects the occurrence time.
// The corrected occurrence time is the reception time minus the time from occurrence to sending measured by the browser's clock.
// The skew includes the network latency, so the corrected occurrence time is later than the actual time by the latency.
func correct(occurredAtMs, sentAtMs int64, receivedAt time.Time) time.Time {
	return receivedAt.Add(-time.Duration(sentAtMs-occurredAtMs) * time.Millisecond)
}

func params(ps map[string]*madeleinev1.Value) map[string]any {
	m := make(map[string]any, len(ps))
	for k, v := range ps {
		switch kind := v.GetKind().(type) {
		case *madeleinev1.Value_StringValue:
			m[k] = kind.StringValue
		case *madeleinev1.Value_IntValue:
			m[k] = kind.IntValue
		case *madeleinev1.Value_DoubleValue:
			m[k] = kind.DoubleValue
		case *madeleinev1.Value_BoolValue:
			m[k] = kind.BoolValue
		}
	}
	return m
}
