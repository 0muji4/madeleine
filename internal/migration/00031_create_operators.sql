-- +goose Up
-- The marketers and engineers who can log in to the operator pages. Deleting an operator deletes everything with which the operator logs in.
CREATE TABLE operators (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL UNIQUE
);

-- The unused registration URL of each operator. token_hash is the SHA-256 hash of the random value in the URL.
CREATE TABLE operator_registration_urls (
    operator_id uuid PRIMARY KEY REFERENCES operators ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL
);

-- backup_eligible tells whether the passkey can be synced between devices. It never changes, so a login with another value is rejected.
CREATE TABLE operator_passkeys (
    credential_id bytea PRIMARY KEY,
    operator_id uuid NOT NULL REFERENCES operators ON DELETE CASCADE,
    public_key bytea NOT NULL,
    backup_eligible boolean NOT NULL
);

-- token_hash is the SHA-256 hash of the session token in the cookie.
CREATE TABLE operator_sessions (
    token_hash bytea PRIMARY KEY,
    operator_id uuid NOT NULL REFERENCES operators ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
