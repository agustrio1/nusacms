-- name: CreateSession :one
INSERT INTO sessions (user_id, token_hash, csrf_secret, ip_address, user_agent, remember_me, expires_at)
VALUES (
    sqlc.arg(user_id),
    sqlc.arg(token_hash),
    sqlc.arg(csrf_secret),
    sqlc.narg(ip_address),
    sqlc.arg(user_agent),
    sqlc.arg(remember_me),
    sqlc.arg(expires_at)
)
RETURNING *;

-- name: GetActiveSessionByTokenHash :one
SELECT * FROM sessions
WHERE token_hash = sqlc.arg(token_hash)
  AND revoked_at IS NULL
  AND expires_at > now();

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = now() WHERE id = sqlc.arg(id);

-- name: RotateSessionToken :exec
UPDATE sessions
SET token_hash = sqlc.arg(token_hash), rotated_at = now()
WHERE id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = now()
WHERE id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: RevokeUserSessions :exec
-- Optionally keep one session (the current one) alive.
UPDATE sessions SET revoked_at = now()
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL
  AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid);

-- name: ListUserSessions :many
SELECT * FROM sessions
WHERE user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL
  AND expires_at > now()
ORDER BY last_seen_at DESC;

-- name: DeleteStaleSessions :execrows
DELETE FROM sessions
WHERE expires_at < now() - interval '7 days'
   OR revoked_at < now() - interval '7 days';

-- name: CreatePasswordResetToken :one
INSERT INTO password_reset_tokens (user_id, token_hash, requested_ip, expires_at)
VALUES (sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.narg(requested_ip), sqlc.arg(expires_at))
RETURNING *;

-- name: GetValidPasswordResetToken :one
SELECT * FROM password_reset_tokens
WHERE token_hash = sqlc.arg(token_hash)
  AND used_at IS NULL
  AND expires_at > now();

-- name: ConsumePasswordResetToken :execrows
-- Returns 1 only for the first caller, making tokens strictly single-use.
UPDATE password_reset_tokens SET used_at = now()
WHERE id = sqlc.arg(id) AND used_at IS NULL AND expires_at > now();

-- name: InvalidatePasswordResetTokens :exec
UPDATE password_reset_tokens SET used_at = now()
WHERE user_id = sqlc.arg(user_id) AND used_at IS NULL;

-- name: DeleteStalePasswordResetTokens :execrows
DELETE FROM password_reset_tokens WHERE expires_at < now() - interval '7 days';

-- name: CreateEmailVerificationToken :one
INSERT INTO email_verification_tokens (user_id, email, token_hash, expires_at)
VALUES (sqlc.arg(user_id), sqlc.arg(email), sqlc.arg(token_hash), sqlc.arg(expires_at))
RETURNING *;

-- name: GetValidEmailVerificationToken :one
SELECT * FROM email_verification_tokens
WHERE token_hash = sqlc.arg(token_hash)
  AND used_at IS NULL
  AND expires_at > now();

-- name: ConsumeEmailVerificationToken :execrows
UPDATE email_verification_tokens SET used_at = now()
WHERE id = sqlc.arg(id) AND used_at IS NULL AND expires_at > now();

-- name: RecordLoginAttempt :exec
INSERT INTO login_attempts (identifier, user_id, ip_address, user_agent, success, failure_reason)
VALUES (
    sqlc.arg(identifier),
    sqlc.narg(user_id),
    sqlc.arg(ip_address),
    sqlc.arg(user_agent),
    sqlc.arg(success),
    sqlc.narg(failure_reason)
);

-- name: CountRecentFailedLoginsByIdentifier :one
SELECT count(*) FROM login_attempts
WHERE identifier = sqlc.arg(identifier)
  AND NOT success
  AND created_at > now() - (sqlc.arg(window_seconds)::int * interval '1 second');

-- name: CountRecentFailedLoginsByIP :one
SELECT count(*) FROM login_attempts
WHERE ip_address = sqlc.arg(ip_address)
  AND NOT success
  AND created_at > now() - (sqlc.arg(window_seconds)::int * interval '1 second');

-- name: DeleteOldLoginAttempts :execrows
DELETE FROM login_attempts WHERE created_at < now() - interval '90 days';