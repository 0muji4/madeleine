package popup

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/0muji4/madeleine/internal/api"
	"github.com/0muji4/madeleine/internal/export"
	"github.com/0muji4/madeleine/internal/record"
)

// Pages serves the values on the pages on which marketers register popups, the page in the preview, and the values on the results page.
type Pages struct {
	// CountryDatabase finds the countries of users. When it is nil or has no loaded file, the script warns that the country of every user has no value.
	CountryDatabase interface{ Loaded() bool }
	// Storage has the exported events. The results need it after the exporter drops months of events.
	Storage export.Storage
	// WebsiteOrigin is the origin of the website. The preview opens a button URL that is a path on it.
	WebsiteOrigin string

	pool      *pgxpool.Pool
	location  *time.Location
	now       func() time.Time
	exposures *record.Exposures
}

// NewPages returns the pages that register popups in the database of pool.
// The times of delivery periods are treated as times in location.
func NewPages(pool *pgxpool.Pool, location *time.Location) *Pages {
	return &Pages{pool: pool, location: location, now: time.Now, exposures: record.NewExposures(pool)}
}

// popupForm is what the script needs to draw the form for registering or changing a popup.
type popupForm struct {
	Popup enteredPopup `json:"popup"`
	// ComparisonLocked is whether the choice to compare the effect and the percentage of the treatment group can no longer change.
	ComparisonLocked bool `json:"comparison_locked"`
	// ConversionLocked is whether the conversion event and the conversion window can no longer change.
	ConversionLocked bool `json:"conversion_locked"`
	// PeriodLocked is whether the delivery period can no longer change.
	PeriodLocked bool `json:"period_locked"`
	// PropertyNames are the names of the user properties that the delivery server accepted.
	PropertyNames []string `json:"property_names"`
	// CountriesUnavailable is whether the delivery server cannot find the countries of users.
	CountriesUnavailable bool `json:"countries_unavailable"`
}

// writeForm returns the form of popup as JSON.
func (p *Pages) writeForm(w http.ResponseWriter, r *http.Request, popup Popup) {
	names, err := record.ListUserPropertyNames(r.Context(), p.pool)
	if err != nil {
		log.Printf("popup: listing user property names: %v", err)
		http.Error(w, "listing the user property names failed", http.StatusInternalServerError)
		return
	}
	api.WriteJSON(w, http.StatusOK, popupForm{
		Popup:                newEnteredPopup(popup, p.location),
		ComparisonLocked:     p.started(popup),
		ConversionLocked:     p.conversionLocked(popup),
		PeriodLocked:         p.judged(popup),
		PropertyNames:        names,
		CountriesUnavailable: p.CountryDatabase == nil || !p.CountryDatabase.Loaded(),
	})
}

// New returns the form for registering a popup.
func (p *Pages) New(w http.ResponseWriter, r *http.Request) {
	p.writeForm(w, r, Popup{Priority: defaultPriority})
}

// Get returns the form for changing the popup whose ID is id in the path.
func (p *Pages) Get(w http.ResponseWriter, r *http.Request) {
	popup, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	p.writeForm(w, r, popup)
}

// Create registers the popup in the request.
func (p *Pages) Create(w http.ResponseWriter, r *http.Request) {
	popup, ok := p.popupInBody(w, r)
	if !ok {
		return
	}
	_, err := insertPopup(r.Context(), p.pool, popup)
	if _, ok := errors.AsType[*formError](err); ok {
		writeInvalid(w, err)
		return
	}
	if err != nil {
		log.Printf("popup: registering a popup: %v", err)
		http.Error(w, "registering the popup failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Update changes the popup whose ID is id in the path to the popup in the request.
func (p *Pages) Update(w http.ResponseWriter, r *http.Request) {
	current, ok := p.popupInPath(w, r)
	if !ok {
		return
	}
	popup, ok := p.popupInBody(w, r)
	if !ok {
		return
	}
	if err := p.checkLocks(current, popup); err != nil {
		writeInvalid(w, err)
		return
	}
	popup.ID = current.ID
	err := updatePopup(r.Context(), p.pool, popup, p.started(current))
	if _, ok := errors.AsType[*formError](err); ok {
		writeInvalid(w, err)
		return
	}
	if errors.Is(err, errNotFound) {
		http.Error(w, "the popup is not registered", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("popup: changing a popup: %v", err)
		http.Error(w, "changing the popup failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkLocks returns a formError if popup changes a value of the registered popup current that can no longer change.
func (p *Pages) checkLocks(current, popup Popup) error {
	if p.started(current) && popup.TreatmentPercent != current.TreatmentPercent {
		return &formError{
			field:   "treatment_percent",
			message: "The choice to compare the effect and the percentage of the treatment group cannot change after the delivery starts.",
		}
	}
	if p.conversionLocked(current) &&
		(popup.ConversionEventName != current.ConversionEventName || popup.ConversionWindowDays != current.ConversionWindowDays) {
		return &formError{
			field:   "conversion_event_name",
			message: "The conversion event and the conversion window cannot change after the delivery of a popup whose effect is compared starts.",
		}
	}
	if p.judged(current) && (!popup.StartsAt.Equal(current.StartsAt) || !popup.EndsAt.Equal(current.EndsAt)) {
		return &formError{field: "ends_at", message: "The delivery period cannot change after the verdict appears."}
	}
	return nil
}

// started reports whether the delivery of the registered popup current has started.
// From then on, the users of its groups are being compared, so the percentage of its treatment group can no longer change.
func (p *Pages) started(current Popup) bool {
	return current.ID != "" && !p.now().Before(current.StartsAt)
}

// conversionLocked reports whether the conversion event and the conversion window of current can no longer change.
// After the delivery of a popup whose effect is compared starts, a marketer who sees the results could choose them to find a difference.
func (p *Pages) conversionLocked(current Popup) bool {
	return p.started(current) && current.TreatmentPercent > 0
}

// judged reports whether the results page of current shows a verdict.
func (p *Pages) judged(current Popup) bool {
	return current.TreatmentPercent > 0 && current.ConversionEventName != "" && !p.now().Before(judgedAt(current))
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// popupInPath returns the popup whose ID is in the path.
// If there is no such popup it writes 404 to the response, if it cannot read it it writes 500, and it returns false.
func (p *Pages) popupInPath(w http.ResponseWriter, r *http.Request) (Popup, bool) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		http.Error(w, "the popup is not registered", http.StatusNotFound)
		return Popup{}, false
	}
	popup, err := getPopup(r.Context(), p.pool, id)
	if errors.Is(err, errNotFound) {
		http.Error(w, "the popup is not registered", http.StatusNotFound)
		return Popup{}, false
	}
	if err != nil {
		log.Printf("popup: getting a popup: %v", err)
		http.Error(w, "getting the popup failed", http.StatusInternalServerError)
		return Popup{}, false
	}
	return popup, true
}

// DescribeAudience returns the sentence of the audience in the request.
func (p *Pages) DescribeAudience(w http.ResponseWriter, r *http.Request) {
	var entered enteredAudience
	if !readJSON(w, r, &entered) {
		return
	}
	audience, err := entered.parse(p.location)
	if err != nil {
		writeInvalid(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, struct {
		Sentence string `json:"sentence"`
	}{audience.Sentence(p.location)})
}

// maxUploadBytes is larger than maxImageBytes, so that the marketer learns the size of most images that are too large.
const maxUploadBytes = 1 << 20

// AddImage stores the image that is the body of the request, and returns its hash.
func (p *Pages) AddImage(w http.ResponseWriter, r *http.Request) {
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUploadBytes))
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeInvalid(w, &formError{field: "image", message: imageTooLargeMessage})
		return
	}
	if err != nil {
		http.Error(w, "reading the image failed", http.StatusBadRequest)
		return
	}
	img, err := checkImage(content)
	if err != nil {
		writeInvalid(w, err)
		return
	}
	if err := insertImage(r.Context(), p.pool, img); err != nil {
		log.Printf("popup: storing an image: %v", err)
		http.Error(w, "storing the image failed", http.StatusInternalServerError)
		return
	}
	api.WriteJSON(w, http.StatusOK, struct {
		Hash string `json:"hash"`
	}{hex.EncodeToString(img.hash[:])})
}

// popupInBody returns the popup in the body of r. If the popup is invalid, it returns false after writing the reason to the response.
func (p *Pages) popupInBody(w http.ResponseWriter, r *http.Request) (Popup, bool) {
	var entered enteredPopup
	if !readJSON(w, r, &entered) {
		return Popup{}, false
	}
	popup, err := entered.parse(p.location)
	if err != nil {
		writeInvalid(w, err)
		return Popup{}, false
	}
	return popup, true
}

// maxJSONBytes is more than the texts and the conditions of a popup need.
const maxJSONBytes = 1 << 20

// readJSON reads the body of r into v. If the body is not valid JSON for v, it returns false after writing an error to the response.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBytes)).Decode(v); err != nil {
		http.Error(w, "the request is not valid JSON", http.StatusBadRequest)
		return false
	}
	return true
}

// writeInvalid returns err, a formError, as JSON with status 400, so that the script shows the message at the field.
func writeInvalid(w http.ResponseWriter, err error) {
	var invalid *formError
	if !errors.As(err, &invalid) {
		log.Printf("popup: checking the entered values: %v", err)
		http.Error(w, "checking the entered values failed", http.StatusInternalServerError)
		return
	}
	api.WriteInvalid(w, invalid.field, invalid.message)
}
