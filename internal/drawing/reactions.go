package drawing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/suapapa/croquing/internal/db/sqlc"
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
	defer func() { _ = tx.Rollback() }()

	q := s.queries.WithTx(tx)

	meta, err := q.GetDrawingLobbyAndRound(ctx, drawingID)
	if errors.Is(err, sql.ErrNoRows) {
		return ToggleReactionResult{}, ErrNotFound
	}
	if err != nil {
		return ToggleReactionResult{}, fmt.Errorf("lookup drawing for reaction: %w", err)
	}

	affected, err := q.DeleteDrawingReaction(ctx, sqlc.DeleteDrawingReactionParams{
		DrawingID: drawingID,
		UserID:    userID,
		Emoji:     emoji,
	})
	if err != nil {
		return ToggleReactionResult{}, fmt.Errorf("delete reaction: %w", err)
	}

	added := false
	if affected == 0 {
		err := q.InsertDrawingReaction(ctx, sqlc.InsertDrawingReactionParams{
			DrawingID: drawingID,
			UserID:    userID,
			Emoji:     emoji,
			CreatedAt: s.now(),
		})
		if err != nil {
			return ToggleReactionResult{}, fmt.Errorf("insert reaction: %w", err)
		}
		added = true
	}

	countRows, err := q.ListReactionCountsByDrawing(ctx, drawingID)
	if err != nil {
		return ToggleReactionResult{}, fmt.Errorf("query updated reaction counts: %w", err)
	}
	counts := make(map[string]int, len(countRows))
	for _, row := range countRows {
		counts[row.Emoji] = int(row.ReactionCount)
	}

	myReactions, err := q.ListUserReactionsByDrawing(ctx, sqlc.ListUserReactionsByDrawingParams{
		DrawingID: drawingID,
		UserID:    userID,
	})
	if err != nil {
		return ToggleReactionResult{}, fmt.Errorf("query user reactions: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return ToggleReactionResult{}, fmt.Errorf("commit reaction tx: %w", err)
	}

	return ToggleReactionResult{
		DrawingID:   drawingID,
		LobbyID:     meta.LobbyID,
		RoundNumber: int(meta.RoundNumber),
		Emoji:       emoji,
		Added:       added,
		Counts:      counts,
		MyReactions: myReactions,
	}, nil
}
