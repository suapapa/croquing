package drawing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ToggleReactionResult describes the updated reaction state after a toggle.
type ToggleReactionResult struct {
	DrawingID   string         `json:"drawing_id"`
	LobbyID     string         `json:"lobby_id"`
	RoundNumber int            `json:"round_number"`
	Emoji       string         `json:"emoji"`
	Added       bool           `json:"added"`
	Counts      map[string]int `json:"counts"`
	MyReactions []string       `json:"my_reactions"`
}

// ToggleReaction adds or removes a user's emoji reaction on a drawing atomically.
func (s *SQLiteStore) ToggleReaction(ctx context.Context, drawingID, userID, emoji string) (ToggleReactionResult, error) {
	if drawingID == "" || userID == "" || !IsValidEmoji(emoji) {
		return ToggleReactionResult{}, ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ToggleReactionResult{}, fmt.Errorf("begin reaction tx: %w", err)
	}

	var lobbyID string
	var roundNumber int
	err = tx.QueryRowContext(ctx,
		`SELECT lobby_id, round_number FROM drawings WHERE id = ?`,
		drawingID,
	).Scan(&lobbyID, &roundNumber)
	if errors.Is(err, sql.ErrNoRows) {
		_ = tx.Rollback()
		return ToggleReactionResult{}, ErrNotFound
	}
	if err != nil {
		_ = tx.Rollback()
		return ToggleReactionResult{}, fmt.Errorf("lookup drawing for reaction: %w", err)
	}

	res, err := tx.ExecContext(ctx,
		`DELETE FROM drawing_reactions WHERE drawing_id = ? AND user_id = ? AND emoji = ?`,
		drawingID, userID, emoji,
	)
	if err != nil {
		_ = tx.Rollback()
		return ToggleReactionResult{}, fmt.Errorf("delete reaction: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		_ = tx.Rollback()
		return ToggleReactionResult{}, fmt.Errorf("reaction rows affected: %w", err)
	}

	added := false
	if affected == 0 {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO drawing_reactions (drawing_id, user_id, emoji, created_at) VALUES (?, ?, ?, ?)`,
			drawingID, userID, emoji, s.now(),
		); err != nil {
			_ = tx.Rollback()
			return ToggleReactionResult{}, fmt.Errorf("insert reaction: %w", err)
		}
		added = true
	}

	counts := make(map[string]int)
	rows, err := tx.QueryContext(ctx,
		`SELECT emoji, COUNT(1) FROM drawing_reactions WHERE drawing_id = ? GROUP BY emoji`,
		drawingID,
	)
	if err != nil {
		_ = tx.Rollback()
		return ToggleReactionResult{}, fmt.Errorf("query updated reaction counts: %w", err)
	}
	for rows.Next() {
		var code string
		var cnt int
		if err := rows.Scan(&code, &cnt); err != nil {
			_ = rows.Close()
			_ = tx.Rollback()
			return ToggleReactionResult{}, fmt.Errorf("scan reaction count: %w", err)
		}
		counts[code] = cnt
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		_ = tx.Rollback()
		return ToggleReactionResult{}, fmt.Errorf("iterate reaction counts: %w", err)
	}
	_ = rows.Close()

	myReactions := make([]string, 0)
	myRows, err := tx.QueryContext(ctx,
		`SELECT emoji FROM drawing_reactions WHERE drawing_id = ? AND user_id = ? ORDER BY emoji ASC`,
		drawingID, userID,
	)
	if err != nil {
		_ = tx.Rollback()
		return ToggleReactionResult{}, fmt.Errorf("query user reactions: %w", err)
	}
	for myRows.Next() {
		var code string
		if err := myRows.Scan(&code); err != nil {
			_ = myRows.Close()
			_ = tx.Rollback()
			return ToggleReactionResult{}, fmt.Errorf("scan user reaction: %w", err)
		}
		myReactions = append(myReactions, code)
	}
	if err := myRows.Err(); err != nil {
		_ = myRows.Close()
		_ = tx.Rollback()
		return ToggleReactionResult{}, fmt.Errorf("iterate user reactions: %w", err)
	}
	_ = myRows.Close()

	if err := tx.Commit(); err != nil {
		return ToggleReactionResult{}, fmt.Errorf("commit reaction tx: %w", err)
	}

	return ToggleReactionResult{
		DrawingID:   drawingID,
		LobbyID:     lobbyID,
		RoundNumber: roundNumber,
		Emoji:       emoji,
		Added:       added,
		Counts:      counts,
		MyReactions: myReactions,
	}, nil
}
