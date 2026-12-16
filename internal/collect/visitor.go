package collect

import (
	"crypto/rand"
	"net/http"
	"time"
)

const visitorCookie = "madeleine_vid"

// Chrome limits the expiration of cookies to 400 days.
const visitorCookieMaxAge = 400 * 24 * time.Hour

func setVisitorID(w http.ResponseWriter, r *http.Request) string {
	var id string
	if c, err := r.Cookie(visitorCookie); err == nil {
		id = c.Value
	}
	if !validVisitorID(id) {
		// The ID is a random number of 128 bits or more, so it does not collide with issued visitor IDs without checking them.
		id = rand.Text()
	}
	// Safari limits to 7 days the expiration of a cookie set by a response whose IP address does not match the page's.
	// Set the cookie again even if it has a visitor ID, so that a response with a matching IP address restores the expiration.
	http.SetCookie(w, &http.Cookie{
		Name:  visitorCookie,
		Value: id,
		// Do not send this cookie with requests to other paths of the website.
		Path:     "/madeleine/",
		MaxAge:   int(visitorCookieMaxAge.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
	return id
}

// validVisitorID reports whether id has the format that rand.Text returns (26 characters of uppercase letters and digits 2 to 7).
func validVisitorID(id string) bool {
	if len(id) != 26 {
		return false
	}
	for _, c := range []byte(id) {
		if (c < 'A' || c > 'Z') && (c < '2' || c > '7') {
			return false
		}
	}
	return true
}
