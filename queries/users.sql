-- name: CreateUser :one
INSERT INTO users (email, username, display_name, password_hash, status, email_verified_at)
VALUES (
    sqlc.arg(email),
    sqlc.arg(username),
    sqlc.arg(display_name),
    sqlc.arg(password_hash),
    sqlc.arg(status),
    sqlc.narg(email_verified_at)
)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE email = sqlc.arg(email) AND deleted_at IS NULL;

-- name: GetUserByUsername :one
SELECT * FROM users
WHERE username = sqlc.arg(username) AND deleted_at IS NULL;

-- name: GetUserByLogin :one
-- Login accepts either email or username (both case-insensitive citext).
SELECT * FROM users
WHERE (email = sqlc.arg(identifier)::citext OR username = sqlc.arg(identifier)::citext)
  AND deleted_at IS NULL;

-- name: ListUsers :many
-- The service must escape % and _ in the search term before passing it in.
SELECT * FROM users
WHERE deleted_at IS NULL
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (
      sqlc.narg(search)::text IS NULL
      OR email::text ILIKE '%' || sqlc.narg(search)::text || '%'
      OR username::text ILIKE '%' || sqlc.narg(search)::text || '%'
      OR display_name ILIKE '%' || sqlc.narg(search)::text || '%'
  )
ORDER BY created_at DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountUsers :one
SELECT count(*) FROM users
WHERE deleted_at IS NULL
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (
      sqlc.narg(search)::text IS NULL
      OR email::text ILIKE '%' || sqlc.narg(search)::text || '%'
      OR username::text ILIKE '%' || sqlc.narg(search)::text || '%'
      OR display_name ILIKE '%' || sqlc.narg(search)::text || '%'
  );

-- name: UpdateUserProfile :one
UPDATE users
SET display_name = sqlc.arg(display_name),
    bio          = sqlc.arg(bio),
    avatar_url   = sqlc.narg(avatar_url),
    locale       = sqlc.arg(locale),
    timezone     = sqlc.arg(timezone)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING *;

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = sqlc.arg(password_hash),
    password_changed_at = now()
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: MarkUserEmailVerified :exec
UPDATE users
SET email_verified_at = now(),
    status = CASE WHEN status = 'pending' THEN 'active' ELSE status END
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: SetUserStatus :exec
UPDATE users
SET status = sqlc.arg(status)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: SoftDeleteUser :exec
UPDATE users
SET deleted_at = now(), status = 'suspended'
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: RecordLoginSuccess :exec
UPDATE users
SET failed_login_count = 0,
    locked_until = NULL,
    last_login_at = now(),
    last_login_ip = sqlc.narg(ip_address)
WHERE id = sqlc.arg(id);

-- name: RegisterLoginFailure :one
UPDATE users
SET failed_login_count = failed_login_count + 1,
    locked_until = CASE
        WHEN failed_login_count + 1 >= sqlc.arg(max_attempts)::int
        THEN now() + (sqlc.arg(lock_seconds)::int * interval '1 second')
        ELSE locked_until
    END
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING failed_login_count, locked_until;