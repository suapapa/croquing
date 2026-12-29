-- name: CreateAuthSession :exec
INSERT INTO auth_sessions (id, user_id, id_token, expires_at, created_at)
VALUES (?, ?, ?, ?, ?);

-- name: GetAuthSession :one
SELECT id, user_id, id_token, expires_at, created_at
FROM auth_sessions
WHERE id = ?;

-- name: DeleteAuthSession :exec
DELETE FROM auth_sessions
WHERE id = ?;

-- name: DeleteExpiredAuthSessions :execrows
DELETE FROM auth_sessions
WHERE expires_at <= ?;
