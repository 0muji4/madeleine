package operator

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// maxBodyBytes is the maximum size of a request with the response of a passkey. The responses take a few kilobytes.
const maxBodyBytes = 64 << 10

const (
	invalidRegistration = "This registration URL cannot be used. A URL works once and for 24 hours. Ask an engineer to issue a new one."
	invalidPasskey      = "Logging in with this passkey failed. Try again, or ask an engineer to issue a registration URL."
)

var errInvalidChallenge = errors.New("the challenge was not issued here, has expired or was used")

// account is an operator as the webauthn package handles it.
type account struct {
	operator    operator
	credentials []webauthn.Credential
}

func (a account) WebAuthnID() []byte                         { return a.operator.ID[:] }
func (a account) WebAuthnName() string                       { return a.operator.Name }
func (a account) WebAuthnDisplayName() string                { return a.operator.Name }
func (a account) WebAuthnCredentials() []webauthn.Credential { return a.credentials }

type registerRequest struct {
	// Token is empty when an operator who has logged in adds a passkey.
	Token string `json:"token"`
	// Credential is empty in a request for the options.
	Credential json.RawMessage `json:"credential"`
}

// registerOptions returns the options with which the browser creates a passkey.
func (h *Handler) registerOptions(w http.ResponseWriter, r *http.Request) {
	o, _, ok := h.registering(w, r)
	if !ok {
		return
	}
	ids, err := h.store.passkeyIDs(r.Context(), o)
	if err != nil {
		serverError(w, "listing passkeys", err)
		return
	}
	registered := make([]protocol.CredentialDescriptor, len(ids))
	for i, id := range ids {
		registered[i] = protocol.CredentialDescriptor{Type: protocol.PublicKeyCredentialType, CredentialID: id}
	}
	options, _, err := h.webAuthn.BeginRegistration(account{operator: o}, webauthn.WithExclusions(registered))
	if err != nil {
		serverError(w, "creating registration options", err)
		return
	}
	options.Response.Challenge = h.challenges.issue(h.now())
	writeJSON(w, options.Response)
}

// register registers the passkey that the browser created.
func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	o, req, ok := h.registering(w, r)
	if !ok {
		return
	}
	k, err := h.verifyRegistration(o, req.Credential)
	if err != nil {
		slog.DebugContext(r.Context(), "operator: rejected a registration", "error", err)
		http.Error(w, "Registering the passkey failed. Try again.", http.StatusBadRequest)
		return
	}
	added, err := h.store.addPasskey(r.Context(), o, k, req.Token)
	if err != nil {
		serverError(w, "registering a passkey", err)
		return
	}
	if !added {
		http.Error(w, invalidRegistration, http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// registering returns the operator who may register a passkey with r: the operator of the registration URL or the one who has logged in.
// It responds and returns false when there is none.
func (h *Handler) registering(w http.ResponseWriter, r *http.Request) (operator, registerRequest, bool) {
	var req registerRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		http.Error(w, "the request is not valid JSON", http.StatusBadRequest)
		return operator{}, registerRequest{}, false
	}
	var o operator
	var ok bool
	var err error
	if req.Token != "" {
		o, ok, err = h.store.byRegistration(r.Context(), req.Token, h.now())
	} else {
		o, ok, err = h.loggedIn(r)
	}
	if err != nil {
		serverError(w, "checking who registers a passkey", err)
		return operator{}, registerRequest{}, false
	}
	if !ok {
		message := invalidRegistration
		if req.Token == "" {
			message = "Log in, or open the whole registration URL that the engineer sent."
		}
		http.Error(w, message, http.StatusForbidden)
		return operator{}, registerRequest{}, false
	}
	return o, req, true
}

// verifyRegistration returns the passkey in credential if the browser created it for o with a challenge from registerOptions.
func (h *Handler) verifyRegistration(o operator, credential []byte) (passkey, error) {
	response, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		return passkey{}, err
	}
	challenge := response.Response.CollectedClientData.Challenge
	if !h.challenges.accept(challenge, h.now()) {
		return passkey{}, errInvalidChallenge
	}
	a := account{operator: o}
	created, err := h.webAuthn.CreateCredential(a, webauthn.SessionData{
		Challenge:        challenge,
		UserID:           a.WebAuthnID(),
		UserVerification: protocol.VerificationRequired,
		CredParams:       webauthn.CredentialParametersDefault(),
	}, response)
	if err != nil {
		return passkey{}, err
	}
	return passkey{CredentialID: created.ID, PublicKey: created.PublicKey, BackupEligible: created.Flags.BackupEligible}, nil
}

// loginOptions returns the options with which the browser signs a login with any passkey for the operator pages.
func (h *Handler) loginOptions(w http.ResponseWriter, r *http.Request) {
	options, _, err := h.webAuthn.BeginDiscoverableLogin(webauthn.WithChallenge(h.challenges.issue(h.now())))
	if err != nil {
		serverError(w, "creating login options", err)
		return
	}
	writeJSON(w, options.Response)
}

// login starts a session for the operator whose passkey signed the request.
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	response, err := protocol.ParseCredentialRequestResponseBody(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		http.Error(w, "the request is not the response of a passkey", http.StatusBadRequest)
		return
	}
	o, k, ok, err := h.store.byPasskey(r.Context(), response.RawID)
	if err != nil {
		serverError(w, "finding a passkey", err)
		return
	}
	if !ok {
		http.Error(w, invalidPasskey, http.StatusForbidden)
		return
	}
	if err := h.verifyLogin(o, k, response); err != nil {
		slog.DebugContext(r.Context(), "operator: rejected a login", "error", err)
		http.Error(w, invalidPasskey, http.StatusForbidden)
		return
	}
	token, err := h.store.startSession(r.Context(), o, h.now())
	if err != nil {
		serverError(w, "starting a session", err)
		return
	}
	setSessionCookie(w, token, int(sessionLifetime.Seconds()))
	w.WriteHeader(http.StatusNoContent)
}

// verifyLogin returns an error unless the passkey k of o signed response for this login, after verifying the operator.
func (h *Handler) verifyLogin(o operator, k passkey, response *protocol.ParsedCredentialAssertionData) error {
	challenge := response.Response.CollectedClientData.Challenge
	findAccount := func(_, _ []byte) (webauthn.User, error) {
		return account{operator: o, credentials: []webauthn.Credential{{
			ID:        k.CredentialID,
			PublicKey: k.PublicKey,
			Flags:     webauthn.CredentialFlags{BackupEligible: k.BackupEligible},
		}}}, nil
	}
	session := webauthn.SessionData{Challenge: challenge, UserVerification: protocol.VerificationRequired}
	if _, _, err := h.webAuthn.ValidatePasskeyLogin(findAccount, session, response); err != nil {
		return err
	}
	// Check the challenge after the signature, so that only the operators' passkeys make h.challenges remember one.
	if !h.challenges.accept(challenge, h.now()) {
		return errInvalidChallenge
	}
	return nil
}

func writeJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		serverError(w, "encoding a response", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// Writing fails only when the browser closed the connection.
	_, _ = w.Write(b)
}
