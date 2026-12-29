-- name: GetDrawingByLobbyRoundUser :one
SELECT id, file_path, thumb_path
FROM drawings
WHERE lobby_id = ? AND round_number = ? AND user_id = ?;

-- name: DeleteDrawing :exec
DELETE FROM drawings
WHERE id = ?;

-- name: InsertDrawing :exec
INSERT INTO drawings (id, lobby_id, round_number, user_id, file_path, thumb_path, mime_type, width, height, size_bytes, caption, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetDrawingByID :one
SELECT d.id, d.lobby_id, d.round_number, d.user_id, u.nickname, u.avatar_url,
       d.file_path, d.thumb_path, d.mime_type, d.width, d.height, d.size_bytes,
       d.caption, d.created_at, d.updated_at
FROM drawings d
JOIN users u ON u.id = d.user_id
WHERE d.id = ?;

-- name: ListDrawingsByLobbyRound :many
SELECT d.id, d.lobby_id, d.round_number, d.user_id, u.nickname, u.avatar_url,
       d.file_path, d.thumb_path, d.mime_type, d.width, d.height, d.size_bytes,
       d.caption, d.created_at, d.updated_at
FROM drawings d
JOIN users u ON u.id = d.user_id
WHERE d.lobby_id = ? AND d.round_number = ?
ORDER BY d.created_at ASC, d.id ASC;

-- name: ListDrawingsByLobby :many
SELECT d.id, d.lobby_id, d.round_number, d.user_id, u.nickname, u.avatar_url,
       d.file_path, d.thumb_path, d.mime_type, d.width, d.height, d.size_bytes,
       d.caption, d.created_at, d.updated_at
FROM drawings d
JOIN users u ON u.id = d.user_id
WHERE d.lobby_id = ?
ORDER BY d.round_number ASC, d.created_at ASC, d.id ASC;

-- name: CountDrawingsByUser :one
SELECT COUNT(1)
FROM drawings
WHERE user_id = ?;

-- name: ListDrawingsByUser :many
SELECT d.id, d.lobby_id, d.round_number, d.user_id, u.nickname, u.avatar_url,
       d.file_path, d.thumb_path, d.mime_type, d.width, d.height, d.size_bytes,
       d.caption, d.created_at, d.updated_at,
       r.pixabay_id, r.preview_url, r.large_image_url, r.page_url, r.width AS ref_width, r.height AS ref_height, r.photographer
FROM drawings d
JOIN users u ON u.id = d.user_id
LEFT JOIN lobby_rounds r ON r.lobby_id = d.lobby_id AND r.round_number = d.round_number
WHERE d.user_id = ?
ORDER BY d.created_at DESC, d.id DESC
LIMIT ? OFFSET ?;

-- name: GetDrawingLobbyAndRound :one
SELECT lobby_id, round_number
FROM drawings
WHERE id = ?;
