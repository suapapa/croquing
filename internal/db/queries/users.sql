-- name: GetUserByKeycloakSub :one
SELECT id, keycloak_sub, email, nickname, avatar_url, role, status, created_at, updated_at, last_login_at
FROM users
WHERE keycloak_sub = ?;

-- name: CreateUser :exec
INSERT INTO users (id, keycloak_sub, email, nickname, avatar_url, role, status, created_at, updated_at, last_login_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateUserOnLogin :exec
UPDATE users
SET email = ?, nickname = ?, avatar_url = ?, role = ?, updated_at = ?, last_login_at = ?
WHERE id = ?;

-- name: GetUserByID :one
SELECT id, keycloak_sub, email, nickname, avatar_url, role, status, created_at, updated_at, last_login_at
FROM users
WHERE id = ?;

-- name: UpdateUserProfile :exec
UPDATE users
SET nickname = ?, avatar_url = ?, updated_at = ?
WHERE id = ?;

-- name: UpdateUserRoleStatus :exec
UPDATE users
SET role = ?, status = ?, updated_at = ?
WHERE id = ?;

-- name: CountUsers :one
SELECT COUNT(1)
FROM users
WHERE (CAST(sqlc.arg(query) AS TEXT) = ''
       OR LOWER(nickname) LIKE '%' || LOWER(CAST(sqlc.arg(query) AS TEXT)) || '%'
       OR LOWER(email) LIKE '%' || LOWER(CAST(sqlc.arg(query) AS TEXT)) || '%')
  AND (CAST(sqlc.arg(role) AS TEXT) = '' OR role = CAST(sqlc.arg(role) AS TEXT))
  AND (CAST(sqlc.arg(status) AS TEXT) = '' OR status = CAST(sqlc.arg(status) AS TEXT));

-- name: ListUsers :many
SELECT id, keycloak_sub, email, nickname, avatar_url, role, status, created_at, updated_at, last_login_at
FROM users
WHERE (CAST(sqlc.arg(query) AS TEXT) = ''
       OR LOWER(nickname) LIKE '%' || LOWER(CAST(sqlc.arg(query) AS TEXT)) || '%'
       OR LOWER(email) LIKE '%' || LOWER(CAST(sqlc.arg(query) AS TEXT)) || '%')
  AND (CAST(sqlc.arg(role) AS TEXT) = '' OR role = CAST(sqlc.arg(role) AS TEXT))
  AND (CAST(sqlc.arg(status) AS TEXT) = '' OR status = CAST(sqlc.arg(status) AS TEXT))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);
