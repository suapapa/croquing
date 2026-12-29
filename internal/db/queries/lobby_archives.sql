-- name: UpsertLobbyArchive :exec
INSERT INTO lobby_archives (lobby_id, host_user_id, total_rounds, draw_duration_minutes, phase, started_at, finished_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(lobby_id) DO UPDATE SET
    host_user_id = COALESCE(excluded.host_user_id, lobby_archives.host_user_id),
    total_rounds = excluded.total_rounds,
    draw_duration_minutes = excluded.draw_duration_minutes,
    phase = excluded.phase,
    started_at = COALESCE(lobby_archives.started_at, excluded.started_at),
    finished_at = COALESCE(lobby_archives.finished_at, excluded.finished_at);

-- name: GetLobbyArchive :one
SELECT lobby_id, host_user_id, total_rounds, draw_duration_minutes, phase, started_at, finished_at, created_at
FROM lobby_archives
WHERE lobby_id = ?;

-- name: DeleteLobbyRounds :exec
DELETE FROM lobby_rounds
WHERE lobby_id = ?;

-- name: InsertLobbyRound :exec
INSERT INTO lobby_rounds (lobby_id, round_number, pixabay_id, preview_url, large_image_url, page_url, width, height, photographer)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListLobbyRounds :many
SELECT lobby_id, round_number, pixabay_id, preview_url, large_image_url, page_url, width, height, photographer
FROM lobby_rounds
WHERE lobby_id = ?
ORDER BY round_number ASC;

-- name: GetLobbyRound :one
SELECT lobby_id, round_number, pixabay_id, preview_url, large_image_url, page_url, width, height, photographer
FROM lobby_rounds
WHERE lobby_id = ? AND round_number = ?;
