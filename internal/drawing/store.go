package drawing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/db/sqlc"
	"github.com/suapapa/croquing/internal/user"
)

// UpsertInput holds fields for creating or replacing a user's drawing for a round.
type UpsertInput struct {
	ID          string
	LobbyID     string
	RoundNumber int
	UserID      string
	FilePath    string
	ThumbPath   string
	MimeType    string
	Width       int
	Height      int
	SizeBytes   int64
	Caption     string
}

// Store persists drawings and loads reaction summaries.
type Store interface {
	Upsert(ctx context.Context, input UpsertInput) (created Drawing, oldFilePath string, oldThumbPath string, err error)
	GetByID(ctx context.Context, id string, viewerUserID string) (Drawing, error)
	ListByLobbyRound(ctx context.Context, lobbyID string, roundNumber int, viewerUserID string) ([]Drawing, error)
	ListByLobby(ctx context.Context, lobbyID string, viewerUserID string) ([]Drawing, error)
	ListByUser(ctx context.Context, userID string, page, perPage int) (UserDrawingsPage, error)
	Delete(ctx context.Context, id string) (Drawing, error)
	ToggleReaction(ctx context.Context, drawingID, userID, emoji string) (ToggleReactionResult, error)
}

// SQLiteStore implements Store backed by SQLite.
type SQLiteStore struct {
	db      *sql.DB
	queries *sqlc.Queries
	now     func() time.Time
}

// NewSQLiteStore creates a SQLite-backed drawing Store.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{
		db:      db,
		queries: sqlc.New(db),
		now:     func() time.Time { return time.Now().UTC() },
	}
}

// Upsert inserts a drawing for (lobby, round, user), replacing any previous upload by that user in that round.
func (s *SQLiteStore) Upsert(ctx context.Context, input UpsertInput) (Drawing, string, string, error) {
	if input.ID == "" || input.LobbyID == "" || input.UserID == "" || input.RoundNumber < 1 {
		return Drawing{}, "", "", ErrInvalidInput
	}
	caption, err := NormalizeCaption(input.Caption)
	if err != nil {
		return Drawing{}, "", "", err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Drawing{}, "", "", fmt.Errorf("begin drawing upsert tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := s.queries.WithTx(tx)

	var oldFile, oldThumb string
	existing, err := q.GetDrawingByLobbyRoundUser(ctx, sqlc.GetDrawingByLobbyRoundUserParams{
		LobbyID:     input.LobbyID,
		RoundNumber: int64(input.RoundNumber),
		UserID:      input.UserID,
	})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Drawing{}, "", "", fmt.Errorf("lookup existing drawing: %w", err)
	}
	if err == nil {
		oldFile = existing.FilePath
		oldThumb = existing.ThumbPath
		if err := q.DeleteDrawing(ctx, existing.ID); err != nil {
			return Drawing{}, "", "", fmt.Errorf("delete replaced drawing: %w", err)
		}
	}

	now := s.now()
	err = q.InsertDrawing(ctx, sqlc.InsertDrawingParams{
		ID:          input.ID,
		LobbyID:     input.LobbyID,
		RoundNumber: int64(input.RoundNumber),
		UserID:      input.UserID,
		FilePath:    input.FilePath,
		ThumbPath:   input.ThumbPath,
		MimeType:    input.MimeType,
		Width:       int64(input.Width),
		Height:      int64(input.Height),
		SizeBytes:   input.SizeBytes,
		Caption:     caption,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return Drawing{}, "", "", fmt.Errorf("insert drawing: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Drawing{}, "", "", fmt.Errorf("commit drawing upsert: %w", err)
	}

	created, err := s.GetByID(ctx, input.ID, input.UserID)
	if err != nil {
		return Drawing{}, oldFile, oldThumb, err
	}
	return created, oldFile, oldThumb, nil
}

// GetByID retrieves a single drawing with author info and reactions.
func (s *SQLiteStore) GetByID(ctx context.Context, id string, viewerUserID string) (Drawing, error) {
	row, err := s.queries.GetDrawingByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Drawing{}, ErrNotFound
	}
	if err != nil {
		return Drawing{}, fmt.Errorf("query drawing by id: %w", err)
	}

	d := drawingFromFields(
		row.ID, row.LobbyID, row.RoundNumber, row.UserID, row.Nickname, row.AvatarUrl,
		row.FilePath, row.ThumbPath, row.MimeType, row.Width, row.Height, row.SizeBytes,
		row.Caption, row.CreatedAt, row.UpdatedAt,
	)

	drawings := []Drawing{d}
	if err := s.hydrateReactions(ctx, drawings, viewerUserID); err != nil {
		return Drawing{}, err
	}
	return drawings[0], nil
}

// ListByLobbyRound returns all drawings uploaded for a specific lobby round.
func (s *SQLiteStore) ListByLobbyRound(ctx context.Context, lobbyID string, roundNumber int, viewerUserID string) ([]Drawing, error) {
	rows, err := s.queries.ListDrawingsByLobbyRound(ctx, sqlc.ListDrawingsByLobbyRoundParams{
		LobbyID:     lobbyID,
		RoundNumber: int64(roundNumber),
	})
	if err != nil {
		return nil, fmt.Errorf("list round drawings: %w", err)
	}

	list := make([]Drawing, 0, len(rows))
	for _, row := range rows {
		list = append(list, drawingFromFields(
			row.ID, row.LobbyID, row.RoundNumber, row.UserID, row.Nickname, row.AvatarUrl,
			row.FilePath, row.ThumbPath, row.MimeType, row.Width, row.Height, row.SizeBytes,
			row.Caption, row.CreatedAt, row.UpdatedAt,
		))
	}
	if err := s.hydrateReactions(ctx, list, viewerUserID); err != nil {
		return nil, err
	}
	return list, nil
}

// ListByLobby returns all drawings uploaded across all rounds of a lobby.
func (s *SQLiteStore) ListByLobby(ctx context.Context, lobbyID string, viewerUserID string) ([]Drawing, error) {
	rows, err := s.queries.ListDrawingsByLobby(ctx, lobbyID)
	if err != nil {
		return nil, fmt.Errorf("list lobby drawings: %w", err)
	}

	list := make([]Drawing, 0, len(rows))
	for _, row := range rows {
		list = append(list, drawingFromFields(
			row.ID, row.LobbyID, row.RoundNumber, row.UserID, row.Nickname, row.AvatarUrl,
			row.FilePath, row.ThumbPath, row.MimeType, row.Width, row.Height, row.SizeBytes,
			row.Caption, row.CreatedAt, row.UpdatedAt,
		))
	}
	if err := s.hydrateReactions(ctx, list, viewerUserID); err != nil {
		return nil, err
	}
	return list, nil
}

// ListByUser returns a paginated history of drawings uploaded by a specific user.
func (s *SQLiteStore) ListByUser(ctx context.Context, userID string, page, perPage int) (UserDrawingsPage, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}

	total, err := s.queries.CountDrawingsByUser(ctx, userID)
	if err != nil {
		return UserDrawingsPage{}, fmt.Errorf("count user drawings: %w", err)
	}

	offset := (page - 1) * perPage
	rows, err := s.queries.ListDrawingsByUser(ctx, sqlc.ListDrawingsByUserParams{
		UserID: userID,
		Limit:  int64(perPage),
		Offset: int64(offset),
	})
	if err != nil {
		return UserDrawingsPage{}, fmt.Errorf("list user drawings: %w", err)
	}

	items := make([]UserDrawingItem, 0, len(rows))
	rawDrawings := make([]Drawing, 0, len(rows))
	for _, row := range rows {
		d := drawingFromFields(
			row.ID, row.LobbyID, row.RoundNumber, row.UserID, row.Nickname, row.AvatarUrl,
			row.FilePath, row.ThumbPath, row.MimeType, row.Width, row.Height, row.SizeBytes,
			row.Caption, row.CreatedAt, row.UpdatedAt,
		)
		rawDrawings = append(rawDrawings, d)

		item := UserDrawingItem{Drawing: d}
		if row.PixabayID.Valid {
			item.Reference = &archive.RoundReference{
				LobbyID:       d.LobbyID,
				RoundNumber:   d.RoundNumber,
				PixabayID:     int(row.PixabayID.Int64),
				PreviewURL:    row.PreviewUrl.String,
				LargeImageURL: row.LargeImageUrl.String,
				PageURL:       row.PageUrl.String,
				Width:         int(row.RefWidth.Int64),
				Height:        int(row.RefHeight.Int64),
				Photographer:  row.Photographer.String,
			}
		}
		items = append(items, item)
	}

	if err := s.hydrateReactions(ctx, rawDrawings, userID); err != nil {
		return UserDrawingsPage{}, err
	}
	for i := range items {
		items[i].Drawing = rawDrawings[i]
	}

	return UserDrawingsPage{
		Drawings: items,
		Total:    int(total),
		Page:     page,
		PerPage:  perPage,
	}, nil
}

// Delete removes a drawing from SQLite and returns the deleted metadata (for blob cleanup).
func (s *SQLiteStore) Delete(ctx context.Context, id string) (Drawing, error) {
	d, err := s.GetByID(ctx, id, "")
	if err != nil {
		return Drawing{}, err
	}
	if err := s.queries.DeleteDrawing(ctx, id); err != nil {
		return Drawing{}, fmt.Errorf("delete drawing: %w", err)
	}
	return d, nil
}

func drawingFromFields(
	id, lobbyID string,
	roundNumber int64,
	userID, nickname, avatarURL string,
	filePath, thumbPath, mimeType string,
	width, height, sizeBytes int64,
	caption string,
	createdAt, updatedAt time.Time,
) Drawing {
	d := Drawing{
		ID:          id,
		LobbyID:     lobbyID,
		RoundNumber: int(roundNumber),
		UserID:      userID,
		Author: user.PublicProfile{
			ID:        userID,
			Nickname:  nickname,
			AvatarURL: avatarURL,
		},
		FilePath:  filePath,
		ThumbPath: thumbPath,
		MimeType:  mimeType,
		Width:     int(width),
		Height:    int(height),
		SizeBytes: sizeBytes,
		Caption:   caption,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
	populateURLs(&d)
	return d
}

func (s *SQLiteStore) hydrateReactions(ctx context.Context, drawings []Drawing, viewerUserID string) error {
	if len(drawings) == 0 {
		return nil
	}

	indexByID := make(map[string]int, len(drawings))
	drawingIDs := make([]string, len(drawings))
	for i, d := range drawings {
		indexByID[d.ID] = i
		drawingIDs[i] = d.ID
	}

	countRows, err := s.queries.ListReactionCountsByDrawingIDs(ctx, drawingIDs)
	if err != nil {
		return fmt.Errorf("query reaction counts: %w", err)
	}
	for _, row := range countRows {
		if idx, ok := indexByID[row.DrawingID]; ok {
			drawings[idx].Reactions[row.Emoji] = int(row.ReactionCount)
		}
	}

	if viewerUserID == "" {
		return nil
	}

	myRows, err := s.queries.ListUserReactionsByDrawingIDs(ctx, sqlc.ListUserReactionsByDrawingIDsParams{
		DrawingIds: drawingIDs,
		UserID:     viewerUserID,
	})
	if err != nil {
		return fmt.Errorf("query viewer reactions: %w", err)
	}
	for _, row := range myRows {
		if idx, ok := indexByID[row.DrawingID]; ok {
			drawings[idx].MyReactions = append(drawings[idx].MyReactions, row.Emoji)
		}
	}
	return nil
}
