package operator

import (
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// sessionCookie is the name of the cookie that has the session token.
// Browsers accept a cookie with the prefix __Host- only from the host itself, so the website cannot set it.
const sessionCookie = "__Host-madeleine-session"

// contentSecurityPolicy allows only what the operator pages use: their own scripts, frames and forms, and popup images, which can be on any HTTPS host or be a file that the operator chose.
// frame-ancestors keeps other sites from showing the pages in a frame and making operators click them unknowingly.
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; connect-src 'self'; frame-src 'self'; img-src 'self' https: blob:; form-action 'self'; base-uri 'none'; frame-ancestors 'self'"

// Handler serves the operator pages to operators who have logged in. It serves the script that draws the pages, and the requests for registering passkeys and logging in, to everyone.
type Handler struct {
	store      *Store
	origin     *url.URL
	webAuthn   *webauthn.WebAuthn
	challenges *challenges
	mux        *http.ServeMux
	now        func() time.Time
}

// NewHandler returns a handler that serves pages to the operators in store at origin, which ParseOrigin returned.
// values serves the values on the pages under /api/, and what the preview of a popup loads.
func NewHandler(store *Store, origin *url.URL, values http.Handler) (*Handler, error) {
	w, err := webauthn.New(&webauthn.Config{
		// With the host name itself, other sites under the same domain cannot use the passkeys.
		RPID:          origin.Hostname(),
		RPDisplayName: "Madeleine",
		RPOrigins:     []string{origin.String()},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{
			Login:        webauthn.TimeoutConfig{Timeout: challengeLifetime},
			Registration: webauthn.TimeoutConfig{Timeout: challengeLifetime},
		},
	})
	if err != nil {
		return nil, err
	}
	h := &Handler{store: store, origin: origin, webAuthn: w, challenges: newChallenges(), mux: http.NewServeMux(), now: time.Now}
	h.mux.HandleFunc("GET /static/operator/", serveStatic)
	h.mux.HandleFunc("GET /{$}", showPage)
	h.mux.HandleFunc("GET /register", showPage)
	h.mux.HandleFunc("GET /popups", showPage)
	h.mux.HandleFunc("GET /popups/{id}", showPage)
	h.mux.HandleFunc("GET /popups/{id}/results", showPage)
	h.mux.HandleFunc("GET /live", showPage)
	h.mux.HandleFunc("GET /users", showPage)
	h.mux.HandleFunc("GET /users/{id}", showPage)
	h.mux.HandleFunc("GET /users/visitors/{id}", showPage)
	h.mux.HandleFunc("GET /user-properties", showPage)
	h.mux.HandleFunc("GET /api/operator", h.requireLogin(showOperator))
	h.mux.HandleFunc("POST /register/options", h.registerOptions)
	h.mux.HandleFunc("POST /register", h.register)
	h.mux.HandleFunc("POST /login/options", h.loginOptions)
	h.mux.HandleFunc("POST /login", h.login)
	h.mux.HandleFunc("POST /logout", h.logout)
	serveValues := h.requireLogin(func(w http.ResponseWriter, r *http.Request, _ operator) { values.ServeHTTP(w, r) })
	// Without its own pattern, this page would match the one of a popup.
	h.mux.HandleFunc("GET /popups/preview", serveValues)
	h.mux.HandleFunc("/", serveValues)
	return h, nil
}

// ServeHTTP rejects requests to other hosts and requests from other origins that can change something, and serves the others.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("Content-Security-Policy", contentSecurityPolicy)
	header.Set("X-Content-Type-Options", "nosniff")
	// Keep the pages out of the caches of proxies, and out of the browser after the operator logs out.
	header.Set("Cache-Control", "no-store")
	if r.Host != h.origin.Host {
		http.Error(w, "open the operator pages at "+h.origin.String(), http.StatusForbidden)
		return
	}
	// SameSite=Lax does not stop forms from the website, which is on the same site when both hosts share a domain.
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != h.origin.String() {
		http.Error(w, "the request is from another origin", http.StatusForbidden)
		return
	}
	h.mux.ServeHTTP(w, r)
}

// requireLogin calls next with the operator who sent the request. It rejects the requests of anyone else.
func (h *Handler) requireLogin(next func(http.ResponseWriter, *http.Request, operator)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		o, ok, err := h.loggedIn(r)
		if err != nil {
			serverError(w, "checking a session", err)
			return
		}
		if !ok {
			// The status makes the script show the login screen.
			http.Error(w, "log in to the operator pages", http.StatusUnauthorized)
			return
		}
		// Uploading a large CSV file and computing results from exported events can take longer than the timeouts of the server.
		// Setting the deadlines fails only when the connection does not support them, as in tests.
		c := http.NewResponseController(w)
		_ = c.SetReadDeadline(time.Time{})
		_ = c.SetWriteDeadline(time.Time{})
		next(w, r, o)
	}
}

// loggedIn returns the operator whose session sent r. ok is false when r has no session or the session ended.
func (h *Handler) loggedIn(r *http.Request) (o operator, ok bool, err error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return operator{}, false, nil
	}
	return h.store.bySession(r.Context(), c.Value, h.now())
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := h.store.endSession(r.Context(), c.Value); err != nil {
			serverError(w, "ending a session", err)
			return
		}
	}
	setSessionCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// setSessionCookie sets the session cookie to token for maxAge seconds.
func setSessionCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func serverError(w http.ResponseWriter, doing string, err error) {
	log.Printf("operator: %s: %v", doing, err)
	http.Error(w, doing+" failed", http.StatusInternalServerError)
}
