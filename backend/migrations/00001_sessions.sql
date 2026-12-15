-- +goose Up
CREATE TABLE sessions (
 token_hash bytea PRIMARY KEY,
 subject text NOT NULL,
 email text NOT NULL,
 expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiry_idx ON sessions(expires_at);
-- +goose Down
DROP TABLE sessions;
