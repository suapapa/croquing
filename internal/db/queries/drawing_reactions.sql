-- name: ListReactionCountsByDrawingIDs :many
SELECT drawing_id, emoji, COUNT(1) AS reaction_count
FROM drawing_reactions
WHERE drawing_id IN (sqlc.slice('drawing_ids'))
GROUP BY drawing_id, emoji;

-- name: ListUserReactionsByDrawingIDs :many
SELECT drawing_id, emoji
FROM drawing_reactions
WHERE drawing_id IN (sqlc.slice('drawing_ids')) AND user_id = ?
ORDER BY emoji ASC;

-- name: DeleteDrawingReaction :execrows
DELETE FROM drawing_reactions
WHERE drawing_id = ? AND user_id = ? AND emoji = ?;

-- name: InsertDrawingReaction :exec
INSERT INTO drawing_reactions (drawing_id, user_id, emoji, created_at)
VALUES (?, ?, ?, ?);

-- name: ListReactionCountsByDrawing :many
SELECT emoji, COUNT(1) AS reaction_count
FROM drawing_reactions
WHERE drawing_id = ?
GROUP BY emoji;

-- name: ListUserReactionsByDrawing :many
SELECT emoji
FROM drawing_reactions
WHERE drawing_id = ? AND user_id = ?
ORDER BY emoji ASC;
