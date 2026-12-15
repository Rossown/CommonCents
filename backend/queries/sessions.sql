-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= now();
