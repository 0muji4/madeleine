//go:build integration

package operator

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0muji4/madeleine/internal/pgtest"
)

const testOrigin = "https://admin.example.com"

// testServer is a Handler whose pages read the request and respond "page", and whose clock moves only when a test changes now.
type testServer struct {
	*Handler
	store *Store
	now   time.Time
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	store := &Store{Pool: pgtest.NewPool(t)}
	origin, err := ParseOrigin(testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	pages := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, "page")
	})
	h, err := NewHandler(store, origin, pages)
	if err != nil {
		t.Fatal(err)
	}
	s := &testServer{Handler: h, store: store, now: time.Now()}
	h.now = func() time.Time { return s.now }
	return s
}

// add adds an operator with name and returns the token of the registration URL.
func (s *testServer) add(t *testing.T, name string) string {
	t.Helper()
	registration, err := s.store.Add(t.Context(), name, s.now)
	if err != nil {
		t.Fatalf("Add(%q): %v", name, err)
	}
	return registration.Token
}

// send sends a request from the operator pages with the session cookie, unless session is empty.
func (s *testServer) send(t *testing.T, method, path, session string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, testOrigin+path, bytes.NewReader(body))
	req.Header.Set("Origin", testOrigin)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// register registers the passkey of d with the registration token or, when it is empty, with session. It returns the last status.
func (s *testServer) register(t *testing.T, d *device, token, session string) int {
	t.Helper()
	rec := s.send(t, http.MethodPost, "/register/options", session, mustMarshal(t, registerRequest{Token: token}))
	if rec.Code != http.StatusOK {
		return rec.Code
	}
	body := mustMarshal(t, registerRequest{Token: token, Credential: d.create(t, rec.Body.Bytes())})
	return s.send(t, http.MethodPost, "/register", session, body).Code
}

// login logs in with d and returns the status and the session token.
func (s *testServer) login(t *testing.T, d *device) (int, string) {
	t.Helper()
	options := s.send(t, http.MethodPost, "/login/options", "", nil).Body.Bytes()
	return s.answer(t, d.sign(t, options))
}

// answer sends the credential for a login and returns the status and the session token.
func (s *testServer) answer(t *testing.T, credential []byte) (int, string) {
	t.Helper()
	rec := s.send(t, http.MethodPost, "/login", "", credential)
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return rec.Code, c.Value
		}
	}
	return rec.Code, ""
}

// mustLogin adds an operator with name and returns the device and the session of the operator.
func (s *testServer) mustLogin(t *testing.T, name string) (*device, string) {
	t.Helper()
	d := newDevice(t)
	if status := s.register(t, d, s.add(t, name), ""); status != http.StatusNoContent {
		t.Fatalf("registering a passkey: status = %d, want %d", status, http.StatusNoContent)
	}
	status, session := s.login(t, d)
	if status != http.StatusNoContent || session == "" {
		t.Fatalf("logging in: status = %d, session = %q, want %d and a session", status, session, http.StatusNoContent)
	}
	return d, session
}

// checkPage checks the status of the response to a request for a page with session.
func (s *testServer) checkPage(t *testing.T, session string, want int) {
	t.Helper()
	if rec := s.send(t, http.MethodGet, "/visitors", session, nil); rec.Code != want {
		t.Errorf("GET /visitors: status = %d, want %d", rec.Code, want)
	}
}

// checkRegister checks the status of the response when a new device registers a passkey with the registration token.
func (s *testServer) checkRegister(t *testing.T, token string, want int) {
	t.Helper()
	if status := s.register(t, newDevice(t), token, ""); status != want {
		t.Errorf("registering a passkey: status = %d, want %d", status, want)
	}
}

// count returns the number of rows in table.
func (s *testServer) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := s.store.Pool.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// scriptElement is in every page that the script draws, the login screen included.
const scriptElement = `<script src="/static/operator/operator.js"`

func TestHandlerServesPagesAfterLogin(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	_, session := s.mustLogin(t, "Tanaka")
	tests := []struct {
		path string
		want string
	}{
		{path: "/api/operator", want: `{"name":"Tanaka"}`},
		{path: "/api/popups", want: "page"},
		{path: "/popups/preview", want: "page"},
		{path: "/visitors", want: "page"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := s.send(t, http.MethodGet, tt.path, session, nil)

			if rec.Code != http.StatusOK || rec.Body.String() != tt.want {
				t.Errorf("GET %s: status = %d, body = %q, want %d and %q", tt.path, rec.Code, rec.Body, http.StatusOK, tt.want)
			}
		})
	}
}

func TestHandlerServesDrawnPagesToEveryone(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	for _, path := range []string{"/", "/register", "/popups", "/popups/new", "/popups/1"} {
		t.Run(path, func(t *testing.T) {
			rec := s.send(t, http.MethodGet, path, "", nil)

			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), scriptElement) {
				t.Errorf("GET %s: status = %d, want %d and a page with the script:\n%s", path, rec.Code, http.StatusOK, rec.Body)
			}
		})
	}
}

func TestHandlerShowsLoginScreenWithoutSession(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	tests := []struct {
		name    string
		method  string
		path    string
		session string
	}{
		{name: "page", method: http.MethodGet, path: "/visitors"},
		{name: "unknown_path", method: http.MethodGet, path: "/not-found"},
		{name: "form", method: http.MethodPost, path: "/user-properties"},
		{name: "unknown_session", method: http.MethodGet, path: "/visitors", session: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := s.send(t, tt.method, tt.path, tt.session, nil)

			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), scriptElement) {
				t.Errorf("%s %s: status = %d, want %d and a page with the script:\n%s", tt.method, tt.path, rec.Code, http.StatusForbidden, rec.Body)
			}
		})
	}
}

func TestHandlerRejectsAPIRequestsWithoutSession(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	for _, path := range []string{"/api/operator", "/api/popups"} {
		t.Run(path, func(t *testing.T) {
			if rec := s.send(t, http.MethodGet, path, "", nil); rec.Code != http.StatusUnauthorized {
				t.Errorf("GET %s: status = %d, want %d", path, rec.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestHandlerAllowsOnlyStylesWithTheNonceOfThePage(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	nonces := make(map[string]bool)
	for range 2 {
		rec := s.send(t, http.MethodGet, "/popups", "", nil)

		_, after, _ := strings.Cut(rec.Header().Get("Content-Security-Policy"), "style-src 'nonce-")
		nonce, _, _ := strings.Cut(after, "'")
		if nonce == "" || !strings.Contains(rec.Body.String(), `nonce="`+nonce+`"`) {
			t.Errorf("GET /popups: the page does not have the nonce %q of the policy:\n%s", nonce, rec.Body)
		}
		nonces[nonce] = true
	}
	if len(nonces) != 2 {
		t.Errorf("GET /popups twice: nonces = %v, want 2 different ones", nonces)
	}
}

func TestHandlerServesStaticFilesToEveryone(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	tests := []struct {
		path            string
		wantContentType string
	}{
		{path: "/static/operator/operator.js", wantContentType: "text/javascript; charset=utf-8"},
		{path: "/static/operator/licenses.txt", wantContentType: "text/plain; charset=utf-8"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := s.send(t, http.MethodGet, tt.path, "", nil)

			if got := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || got != tt.wantContentType {
				t.Errorf("GET %s: status = %d, Content-Type = %q, want %d and %q", tt.path, rec.Code, got, http.StatusOK, tt.wantContentType)
			}
		})
	}
}

func TestBrowsersKeepStaticFiles(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	const path = "/static/operator/operator.js"
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, testOrigin+path, nil)
	req.Header.Set("If-None-Match", s.send(t, http.MethodGet, path, "", nil).Header().Get("ETag"))
	rec := httptest.NewRecorder()

	s.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotModified {
		t.Errorf("GET %s with the ETag of the file: status = %d, want %d", path, rec.Code, http.StatusNotModified)
	}
}

func TestHandlerAcceptsOnlyItsHost(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	_, session := s.mustLogin(t, "Tanaka")
	tests := []struct {
		host string
		want int
	}{
		{host: "admin.example.com", want: http.StatusOK},
		{host: "www.example.com", want: http.StatusForbidden},
		{host: "admin.example.com:8081", want: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/visitors", nil)
			req.Host = tt.host
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
			rec := httptest.NewRecorder()

			s.ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Errorf("GET /visitors with Host %q: status = %d, want %d", tt.host, rec.Code, tt.want)
			}
		})
	}
}

func TestHandlerChecksOriginOfChanges(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	_, session := s.mustLogin(t, "Tanaka")
	tests := []struct {
		name   string
		method string
		origin []string
		want   int
	}{
		{name: "same_origin", method: http.MethodPost, origin: []string{testOrigin}, want: http.StatusOK},
		{name: "website", method: http.MethodPost, origin: []string{"https://www.example.com"}, want: http.StatusForbidden},
		{name: "http", method: http.MethodPost, origin: []string{"http://admin.example.com"}, want: http.StatusForbidden},
		{name: "null", method: http.MethodPost, origin: []string{"null"}, want: http.StatusForbidden},
		{name: "no_origin", method: http.MethodPost, want: http.StatusForbidden},
		{name: "get_without_origin", method: http.MethodGet, want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tt.method, testOrigin+"/visitors", nil)
			req.Header["Origin"] = tt.origin
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
			rec := httptest.NewRecorder()

			s.ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Errorf("%s /visitors with Origin %q: status = %d, want %d", tt.method, tt.origin, rec.Code, tt.want)
			}
		})
	}
}

func TestLoginProtectsSessionCookie(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	d, _ := s.mustLogin(t, "Tanaka")
	options := s.send(t, http.MethodPost, "/login/options", "", nil).Body.Bytes()

	rec := s.send(t, http.MethodPost, "/login", "", d.sign(t, options))

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("POST /login: %d cookies, want 1", len(cookies))
	}
	c := cookies[0]
	if !strings.HasPrefix(c.Name, "__Host-") || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" {
		t.Errorf("POST /login: Set-Cookie = %v, want a __Host- cookie with Secure, HttpOnly, SameSite=Lax and Path=/", c)
	}
}

func TestHandlerProtectsPages(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	_, session := s.mustLogin(t, "Tanaka")

	header := s.send(t, http.MethodGet, "/visitors", session, nil).Header()

	if policy, want := header.Get("Content-Security-Policy"), "frame-ancestors 'self'"; !strings.Contains(policy, want) {
		t.Errorf("Content-Security-Policy = %q, want %s", policy, want)
	}
	if got := header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func TestLoggedInRequestsOutliveServerTimeouts(t *testing.T) {
	t.Parallel()
	const timeout = 100 * time.Millisecond
	s := newTestServer(t)
	_, session := s.mustLogin(t, "Tanaka")
	server := httptest.NewUnstartedServer(s)
	server.Config.ReadTimeout = timeout
	server.Config.WriteTimeout = timeout
	server.Start()
	defer server.Close()
	upload, writer := io.Pipe()
	go func() {
		time.Sleep(3 * timeout)
		writer.Close()
	}()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/user-properties", upload)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "admin.example.com"
	req.Header.Set("Origin", testOrigin)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})

	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("an upload that takes longer than the timeouts: %v", err)
	}
	defer resp.Body.Close()

	if body, err := io.ReadAll(resp.Body); err != nil || string(body) != "page" {
		t.Errorf("an upload that takes longer than the timeouts: body = %q, %v, want page", body, err)
	}
}

func TestSessionEndsAfterItsLifetime(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	_, session := s.mustLogin(t, "Tanaka")

	s.now = s.now.Add(sessionLifetime - time.Second)
	s.checkPage(t, session, http.StatusOK)
	s.now = s.now.Add(time.Second)
	s.checkPage(t, session, http.StatusForbidden)
}

func TestLoginDeletesExpiredSessions(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	d, _ := s.mustLogin(t, "Tanaka")
	s.now = s.now.Add(sessionLifetime)

	s.login(t, d)

	if got := s.count(t, "operator_sessions"); got != 1 {
		t.Errorf("%d sessions are stored after one expired and another started, want 1", got)
	}
}

func TestLogoutEndsSession(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	_, session := s.mustLogin(t, "Tanaka")

	if rec := s.send(t, http.MethodPost, "/logout", session, nil); rec.Code != http.StatusNoContent {
		t.Errorf("POST /logout: status = %d, want %d", rec.Code, http.StatusNoContent)
	}

	s.checkPage(t, session, http.StatusForbidden)
	if got := s.count(t, "operator_sessions"); got != 0 {
		t.Errorf("%d sessions are stored after the logout, want 0", got)
	}
}

func TestRegistrationURLWorksOnce(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	token := s.add(t, "Tanaka")

	s.checkRegister(t, token, http.StatusNoContent)
	s.checkRegister(t, token, http.StatusForbidden)
}

func TestRegistrationURLWorksForItsLifetime(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	unexpired, expired := s.add(t, "Tanaka"), s.add(t, "Suzuki")

	s.now = s.now.Add(registrationLifetime - time.Second)
	s.checkRegister(t, unexpired, http.StatusNoContent)
	s.now = s.now.Add(time.Second)
	s.checkRegister(t, expired, http.StatusForbidden)
}

func TestReissueReplacesRegistrationURL(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	replaced := s.add(t, "Tanaka")

	reissued, err := s.store.Reissue(t.Context(), "Tanaka", s.now)
	if err != nil {
		t.Fatal(err)
	}

	s.checkRegister(t, replaced, http.StatusForbidden)
	s.checkRegister(t, reissued.Token, http.StatusNoContent)
}

func TestRegistrationURLRegistersOnePasskeyUnderConcurrentUse(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	token := s.add(t, "Tanaka")
	var bodies [][]byte
	for range 5 {
		options := s.send(t, http.MethodPost, "/register/options", "", mustMarshal(t, registerRequest{Token: token}))
		bodies = append(bodies, mustMarshal(t, registerRequest{Token: token, Credential: newDevice(t).create(t, options.Body.Bytes())}))
	}

	var wg sync.WaitGroup
	for _, body := range bodies {
		wg.Go(func() { s.send(t, http.MethodPost, "/register", "", body) })
	}
	wg.Wait()

	if got := s.count(t, "operator_passkeys"); got != 1 {
		t.Errorf("concurrent requests with one URL registered %d passkeys, want 1", got)
	}
}

func TestRejectedRegistrationKeepsURL(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	token := s.add(t, "Tanaka")
	d := newDevice(t)
	d.flags = flagUserPresent

	if status := s.register(t, d, token, ""); status != http.StatusBadRequest {
		t.Errorf("registering without verifying the operator: status = %d, want %d", status, http.StatusBadRequest)
	}
	s.checkRegister(t, token, http.StatusNoContent)
}

func TestRegistrationRejectsChallengeThatWasNotIssued(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	token := s.add(t, "Tanaka")
	options := s.send(t, http.MethodPost, "/register/options", "", mustMarshal(t, registerRequest{Token: token})).Body.Bytes()
	body := mustMarshal(t, registerRequest{Token: token, Credential: newDevice(t).create(t, options)})
	s.challenges = newChallenges()

	rec := s.send(t, http.MethodPost, "/register", "", body)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /register: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestLoggedInOperatorAddsPasskey(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	_, session := s.mustLogin(t, "Tanaka")
	added := newDevice(t)

	if status := s.register(t, added, "", ""); status != http.StatusForbidden {
		t.Errorf("adding a passkey without a session: status = %d, want %d", status, http.StatusForbidden)
	}
	if status := s.register(t, added, "", session); status != http.StatusNoContent {
		t.Errorf("adding a passkey with a session: status = %d, want %d", status, http.StatusNoContent)
	}
	if status, _ := s.login(t, added); status != http.StatusNoContent {
		t.Errorf("logging in with the added passkey: status = %d, want %d", status, http.StatusNoContent)
	}
}

func TestLoginRejectsInvalidAnswers(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	registered, _ := s.mustLogin(t, "Tanaka")
	other, _ := s.mustLogin(t, "Suzuki")
	tests := []struct {
		name   string
		change func(d *device)
	}{
		{name: "unknown_passkey", change: func(d *device) { d.id = []byte("unknown passkey") }},
		{name: "another_key", change: func(d *device) { d.key = other.key }},
		{name: "another_operator", change: func(d *device) { d.userHandle = other.userHandle }},
		{name: "fake_login_page", change: func(d *device) { d.origin = "https://admin.example.net" }},
		{name: "website", change: func(d *device) { d.origin = "https://www.example.com" }},
		{name: "operator_not_verified", change: func(d *device) { d.flags = flagUserPresent }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := *registered
			tt.change(&d)

			status, session := s.login(t, &d)

			if status != http.StatusForbidden || session != "" {
				t.Errorf("logging in: status = %d, session = %q, want %d and no session", status, session, http.StatusForbidden)
			}
		})
	}
}

func TestLoginAcceptsEachAnswerOnce(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	d, _ := s.mustLogin(t, "Tanaka")
	answer := d.sign(t, s.send(t, http.MethodPost, "/login/options", "", nil).Body.Bytes())

	if status, _ := s.answer(t, answer); status != http.StatusNoContent {
		t.Errorf("the first answer: status = %d, want %d", status, http.StatusNoContent)
	}
	if status, _ := s.answer(t, answer); status != http.StatusForbidden {
		t.Errorf("the same answer again: status = %d, want %d", status, http.StatusForbidden)
	}
}

func TestStopEndsEverythingOfTheOperator(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	stopped, stoppedSession := s.mustLogin(t, "Sato")
	_, otherSession := s.mustLogin(t, "Tanaka")
	registration, err := s.store.Reissue(t.Context(), "Sato", s.now)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.store.Stop(t.Context(), "Sato"); err != nil {
		t.Fatal(err)
	}

	s.checkPage(t, stoppedSession, http.StatusForbidden)
	if status, _ := s.login(t, stopped); status != http.StatusForbidden {
		t.Errorf("logging in after the stop: status = %d, want %d", status, http.StatusForbidden)
	}
	s.checkRegister(t, registration.Token, http.StatusForbidden)
	s.checkPage(t, otherSession, http.StatusOK)
}

func TestStopDuringLoginLeavesNoSession(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	d, _ := s.mustLogin(t, "Sato")
	o, _, _, err := s.store.byPasskey(t.Context(), d.id)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.Stop(t.Context(), "Sato"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.store.startSession(t.Context(), o, s.now); err == nil {
		t.Error("startSession() of an operator stopped after the login began succeeded, want an error")
	}
}
