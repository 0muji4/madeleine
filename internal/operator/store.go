package operator

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// registrationLifetime is the time for which a registration URL can be used.
const registrationLifetime = 24 * time.Hour

// sessionLifetime is the time from a login until the operator has to log in again.
const sessionLifetime = 24 * time.Hour

// maxNameLength is the maximum number of characters in the name of an operator.
const maxNameLength = 64

// uniqueViolation is the PostgreSQL error code for a value that already exists.
const uniqueViolation = "23505"

// operator is a marketer or an engineer who can log in to the operator pages.
type operator struct {
	ID   uuid.UUID
	Name string
}

// passkey is a public key with which the delivery server verifies an operator.
type passkey struct {
	CredentialID   []byte
	PublicKey      []byte
	BackupEligible bool
}

// Registration is what an operator needs to register the first passkey.
type Registration struct {
	Token     string
	ExpiresAt time.Time
}

// Store keeps the operators and what they log in with in PostgreSQL.
type Store struct {
	Pool *pgxpool.Pool
}

// Add adds an operator with name.
func (s *Store) Add(ctx context.Context, name string, now time.Time) (Registration, error) {
	if err := checkName(name); err != nil {
		return Registration{}, err
	}
	registration, hash := newRegistration(now)
	_, err := s.Pool.Exec(ctx, `
		WITH added AS (INSERT INTO operators (name) VALUES ($1) RETURNING id)
		INSERT INTO operator_registration_urls (operator_id, token_hash, expires_at)
		SELECT id, $2, $3 FROM added`, name, hash, registration.ExpiresAt)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == uniqueViolation {
		return Registration{}, fmt.Errorf("an operator named %q already exists", name)
	}
	if err != nil {
		return Registration{}, fmt.Errorf("adding an operator: %w", err)
	}
	return registration, nil
}

// Reissue replaces the registration URL of the operator with name.
func (s *Store) Reissue(ctx context.Context, name string, now time.Time) (Registration, error) {
	registration, hash := newRegistration(now)
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO operator_registration_urls (operator_id, token_hash, expires_at)
		SELECT id, $2, $3 FROM operators WHERE name = $1
		ON CONFLICT (operator_id) DO UPDATE SET token_hash = excluded.token_hash, expires_at = excluded.expires_at`,
		name, hash, registration.ExpiresAt)
	if err != nil {
		return Registration{}, fmt.Errorf("reissuing a registration URL: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Registration{}, s.unknownName(ctx, name)
	}
	return registration, nil
}

// Stop deletes the operator with name, together with the passkeys, the sessions and the registration URL.
func (s *Store) Stop(ctx context.Context, name string) error {
	tag, err := s.Pool.Exec(ctx, "DELETE FROM operators WHERE name = $1", name)
	if err != nil {
		return fmt.Errorf("stopping an operator: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return s.unknownName(ctx, name)
	}
	return nil
}

// unknownName returns the error for name, which no operator has. It lists the names, so that the engineer finds the right one.
func (s *Store) unknownName(ctx context.Context, name string) error {
	rows, err := s.Pool.Query(ctx, "SELECT name FROM operators ORDER BY name")
	if err != nil {
		return fmt.Errorf("listing operators: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("listing operators: %w", err)
	}
	if len(names) == 0 {
		return fmt.Errorf("no operator is named %q: there are no operators", name)
	}
	return fmt.Errorf("no operator is named %q: the operators are %s", name, strings.Join(names, ", "))
}

func checkName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("the name is empty")
	case !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl):
		return errors.New("the name has characters that cannot be shown")
	case utf8.RuneCountInString(name) > maxNameLength:
		return fmt.Errorf("the name is longer than %d characters", maxNameLength)
	}
	return nil
}

// newRegistration returns a registration issued at now and the hash of its token.
func newRegistration(now time.Time) (Registration, []byte) {
	token := rand.Text()
	return Registration{Token: token, ExpiresAt: now.Add(registrationLifetime)}, hashToken(token)
}

// hashToken returns the value stored for token. The token is random, so its hash needs no salt.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// byRegistration returns the operator who can register a passkey with token. ok is false when token was used, was replaced or has expired.
func (s *Store) byRegistration(ctx context.Context, token string, now time.Time) (o operator, ok bool, err error) {
	return s.find(ctx, `
		SELECT o.id, o.name FROM operator_registration_urls r JOIN operators o ON o.id = r.operator_id
		WHERE r.token_hash = $1 AND r.expires_at > $2`, hashToken(token), now)
}

// bySession returns the operator who logged in to the session of token. ok is false when the session ended.
func (s *Store) bySession(ctx context.Context, token string, now time.Time) (o operator, ok bool, err error) {
	return s.find(ctx, `
		SELECT o.id, o.name FROM operator_sessions s JOIN operators o ON o.id = s.operator_id
		WHERE s.token_hash = $1 AND s.expires_at > $2`, hashToken(token), now)
}

// find returns the operator that sql selects.
func (s *Store) find(ctx context.Context, sql string, args ...any) (o operator, ok bool, err error) {
	rows, err := s.Pool.Query(ctx, sql, args...)
	if err != nil {
		return operator{}, false, err
	}
	o, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[operator])
	if errors.Is(err, pgx.ErrNoRows) {
		return operator{}, false, nil
	}
	return o, err == nil, err
}

// passkeyIDs returns the credential IDs of the passkeys of o.
func (s *Store) passkeyIDs(ctx context.Context, o operator) ([][]byte, error) {
	rows, err := s.Pool.Query(ctx, "SELECT credential_id FROM operator_passkeys WHERE operator_id = $1", o.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[[]byte])
}

// addPasskey adds k to o. When o registers it with a registration URL, token is the token of the URL, which cannot be used again.
// It returns false when another request has used token.
func (s *Store) addPasskey(ctx context.Context, o operator, k passkey, token string) (bool, error) {
	var added bool
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if token != "" {
			tag, err := tx.Exec(ctx, "DELETE FROM operator_registration_urls WHERE token_hash = $1", hashToken(token))
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO operator_passkeys (credential_id, operator_id, public_key, backup_eligible)
			VALUES ($1, $2, $3, $4)`, k.CredentialID, o.ID, k.PublicKey, k.BackupEligible); err != nil {
			return err
		}
		added = true
		return nil
	})
	return added, err
}

// byPasskey returns the passkey with credentialID and its operator. ok is false when no operator has it.
func (s *Store) byPasskey(ctx context.Context, credentialID []byte) (o operator, k passkey, ok bool, err error) {
	k.CredentialID = credentialID
	err = s.Pool.QueryRow(ctx, `
		SELECT o.id, o.name, k.public_key, k.backup_eligible
		FROM operator_passkeys k JOIN operators o ON o.id = k.operator_id
		WHERE k.credential_id = $1`, credentialID).Scan(&o.ID, &o.Name, &k.PublicKey, &k.BackupEligible)
	if errors.Is(err, pgx.ErrNoRows) {
		return operator{}, passkey{}, false, nil
	}
	return o, k, err == nil, err
}

// startSession starts a session of o and returns its token. It fails when o was stopped after the login began.
func (s *Store) startSession(ctx context.Context, o operator, now time.Time) (string, error) {
	if _, err := s.Pool.Exec(ctx, "DELETE FROM operator_sessions WHERE expires_at <= $1", now); err != nil {
		return "", err
	}
	token := rand.Text()
	_, err := s.Pool.Exec(ctx, "INSERT INTO operator_sessions (token_hash, operator_id, expires_at) VALUES ($1, $2, $3)",
		hashToken(token), o.ID, now.Add(sessionLifetime))
	return token, err
}

func (s *Store) endSession(ctx context.Context, token string) error {
	_, err := s.Pool.Exec(ctx, "DELETE FROM operator_sessions WHERE token_hash = $1", hashToken(token))
	return err
}
