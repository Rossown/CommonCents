-- +goose Up
CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username text NOT NULL UNIQUE CHECK (username = lower(username)),
    email text NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash text NOT NULL,
    role text NOT NULL CHECK (role IN ('admin', 'member')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE oidc_identities (
    issuer text NOT NULL,
    subject text NOT NULL,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (issuer, subject),
    UNIQUE (issuer, user_id)
);
-- Old sessions are retained but cannot authenticate without an internal user.
ALTER TABLE sessions ADD COLUMN user_id bigint REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX sessions_user_idx ON sessions(user_id);
CREATE TABLE oidc_flows (
    state_hash bytea PRIMARY KEY,
    nonce text NOT NULL,
    verifier text NOT NULL,
    link_session_hash bytea,
    expires_at timestamptz NOT NULL
);
CREATE INDEX oidc_flows_expiry_idx ON oidc_flows(expires_at);

-- +goose Down
-- Removing this migration loses local accounts. Back up before reverting.
DROP TABLE oidc_flows;
-- Remove new session rows before reverting to the legacy subject/email schema.
DELETE FROM sessions WHERE user_id IS NOT NULL;
ALTER TABLE sessions DROP COLUMN user_id;
DROP TABLE oidc_identities;
DROP TABLE users;
