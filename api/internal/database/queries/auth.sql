-- name: CreateUser :one
INSERT INTO users (id, email, display_name, password_hash)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: CreateSession :exec
INSERT INTO sessions (id, user_id, expires_at) VALUES ($1, $2, $3);

-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (id, session_id, token_hash, expires_at)
VALUES ($1, $2, $3, $4);

-- FOR UPDATE makes two concurrent refreshes with the same token queue up:
-- the second one sees used_at set and is treated as reuse.
-- name: GetRefreshTokenForUpdate :one
SELECT t.id, t.session_id, t.expires_at, t.used_at,
       s.user_id, s.revoked_at, s.expires_at AS session_expires_at
FROM refresh_tokens t
JOIN sessions s ON s.id = t.session_id
WHERE t.token_hash = $1
FOR UPDATE OF t, s;

-- name: MarkRefreshTokenUsed :exec
UPDATE refresh_tokens SET used_at = now() WHERE id = $1;

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = now(), revoke_reason = $2
WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeUserSessions :exec
UPDATE sessions SET revoked_at = now(), revoke_reason = $2
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: SessionIsActive :one
SELECT EXISTS (
    SELECT 1 FROM sessions
    WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL AND expires_at > now()
);

-- name: GetLoginThrottle :one
SELECT * FROM login_throttles WHERE email = $1;

-- Atomic increment. A counter older than the window starts again at 1.
-- name: RecordLoginFailure :one
INSERT INTO login_throttles (email, failures, updated_at)
VALUES (sqlc.arg(email), 1, now())
ON CONFLICT (email) DO UPDATE SET
    failures = CASE
        WHEN login_throttles.updated_at < sqlc.arg(window_start)::timestamptz THEN 1
        ELSE login_throttles.failures + 1
    END,
    updated_at = now()
RETURNING failures;

-- name: SetLoginLock :exec
UPDATE login_throttles SET locked_until = $2 WHERE email = $1;

-- name: ClearLoginThrottle :exec
DELETE FROM login_throttles WHERE email = $1;

-- name: InsertAuditEvent :exec
INSERT INTO audit_events (id, actor_id, household_id, action, target_id, ip, detail)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListAuditActions :many
SELECT action FROM audit_events ORDER BY occurred_at, id;
