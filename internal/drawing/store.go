package drawing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/suapapa/croquing/internal/archive"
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
	db  *sql.DB
	now func() time.Time
}

// NewSQLiteStore creates a SQLite-backed drawing Store.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{
		db:  db,
		now: func() time.Time { return time.Now().UTC() },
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

	var oldID, oldFile, oldThumb string
	err = tx.QueryRowContext(ctx,
		`SELECT id, file_path, thumb_path
		 FROM drawings
		 WHERE lobby_id = ? AND round_number = ? AND user_id = ?`,
		input.LobbyID, input.RoundNumber, input.UserID,
	).Scan(&oldID, &oldFile, &oldThumb)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		_ = tx.Rollback()
		return Drawing{}, "", "", fmt.Errorf("lookup existing drawing: %w", err)
	}

	if oldID != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM drawings WHERE id = ?`, oldID); err != nil {
			_ = tx.Rollback()
			return Drawing{}, "", "", fmt.Errorf("delete replaced drawing: %w", err)
		}
	}

	now := s.now()
	_, err = tx.ExecContext(ctx,
		`INSERT INTO drawings (id, lobby_id, round_number, user_id, file_path, thumb_path, mime_type, width, height, size_bytes, caption, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		input.ID, input.LobbyID, input.RoundNumber, input.UserID,
		input.FilePath, input.ThumbPath, input.MimeType,
		input.Width, input.Height, input.SizeBytes, caption,
		now, now,
	)
	if err != nil {
		_ = tx.Rollback()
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
	var d Drawing
	err := s.db.QueryRowContext(ctx,
		`SELECT d.id, d.lobby_id, d.round_number, d.user_id, u.nickname, u.avatar_url,
		        d.file_path, d.thumb_path, d.mime_type, d.width, d.height, d.size_bytes,
		        d.caption, d.created_at, d.updated_at
		 FROM drawings d
		 JOIN users u ON u.id = d.user_id
		 WHERE d.id = ?`,
		id,
	).Scan(
		&d.ID, &d.LobbyID, &d.RoundNumber, &d.UserID, &d.Author.Nickname, &d.Author.AvatarURL,
		&d.FilePath, &d.ThumbPath, &d.MimeType, &d.Width, &d.Height, &d.SizeBytes,
		&d.Caption, &d.CreatedAt, &d.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Drawing{}, ErrNotFound
	}
	if err != nil {
		return Drawing{}, fmt.Errorf("query drawing by id: %w", err)
	}
	d.Author.ID = d.UserID
	populateURLs(&d)

	drawings := []Drawing{d}
	if err := s.hydrateReactions(ctx, drawings, viewerUserID); err != nil {
		return Drawing{}, err
	}
	return drawings[0], nil
}

// ListByLobbyRound returns all drawings uploaded for a specific lobby round.
func (s *SQLiteStore) ListByLobbyRound(ctx context.Context, lobbyID string, roundNumber int, viewerUserID string) ([]Drawing, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT d.id, d.lobby_id, d.round_number, d.user_id, u.nickname, u.avatar_url,
		        d.file_path, d.thumb_path, d.mime_type, d.width, d.height, d.size_bytes,
		        d.caption, d.created_at, d.updated_at
		 FROM drawings d
		 JOIN users u ON u.id = d.user_id
		 WHERE d.lobby_id = ? AND d.round_number = ?
		 ORDER BY d.created_at ASC, d.id ASC`,
		lobbyID, roundNumber,
	)
	if err != nil {
		return nil, fmt.Errorf("list round drawings: %w", err)
	}
	defer func() { _ = rows.Close() }()

	list, err := scanDrawings(rows)
	if err != nil {
		return nil, err
	}
	if err := s.hydrateReactions(ctx, list, viewerUserID); err != nil {
		return nil, err
	}
	return list, nil
}

// ListByLobby returns all drawings uploaded across all rounds of a lobby.
func (s *SQLiteStore) ListByLobby(ctx context.Context, lobbyID string, viewerUserID string) ([]Drawing, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT d.id, d.lobby_id, d.round_number, d.user_id, u.nickname, u.avatar_url,
		        d.file_path, d.thumb_path, d.mime_type, d.width, d.height, d.size_bytes,
		        d.caption, d.created_at, d.updated_at
		 FROM drawings d
		 JOIN users u ON u.id = d.user_id
		 WHERE d.lobby_id = ?
		 ORDER BY d.round_number ASC, d.created_at ASC, d.id ASC`,
		lobbyID,
	)
	if err != nil {
		return nil, fmt.Errorf("list lobby drawings: %w", err)
	}
	defer func() { _ = rows.Close() }()

	list, err := scanDrawings(rows)
	if err != nil {
		return nil, err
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

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM drawings WHERE user_id = ?`, userID).Scan(&total); err != nil {
		return UserDrawingsPage{}, fmt.Errorf("count user drawings: %w", err)
	}

	offset := (page - 1) * perPage
	rows, err := s.db.QueryContext(ctx,
		`SELECT d.id, d.lobby_id, d.round_number, d.user_id, u.nickname, u.avatar_url,
		        d.file_path, d.thumb_path, d.mime_type, d.width, d.height, d.size_bytes,
		        d.caption, d.created_at, d.updated_at,
		        r.pixabay_id, r.preview_url, r.large_image_url, r.page_url, r.width, r.height, r.photographer
		 FROM drawings d
		 JOIN users u ON u.id = d.user_id
		 LEFT JOIN lobby_rounds r ON r.lobby_id = d.lobby_id AND r.round_number = d.round_number
		 WHERE d.user_id = ?
		 ORDER BY d.created_at DESC, d.id DESC
		 LIMIT ? OFFSET ?`,
		userID, perPage, offset,
	)
	if err != nil {
		return UserDrawingsPage{}, fmt.Errorf("list user drawings: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]UserDrawingItem, 0)
	rawDrawings := make([]Drawing, 0)
	for rows.Next() {
		var (
			d          Drawing
			pixabayID  sql.NullInt64
			previewURL sql.NullString
			largeURL   sql.NullString
			pageURL    sql.NullString
			refW       sql.NullInt64
			refH       sql.NullInt64
			photog     sql.NullString
		)
		if err := rows.Scan(
			&d.ID, &d.LobbyID, &d.RoundNumber, &d.UserID, &d.Author.Nickname, &d.Author.AvatarURL,
			&d.FilePath, &d.ThumbPath, &d.MimeType, &d.Width, &d.Height, &d.SizeBytes,
			&d.Caption, &d.CreatedAt, &d.UpdatedAt,
			&pixabayID, &previewURL, &largeURL, &pageURL, &refW, &refH, &photog,
		); err != nil {
			return UserDrawingsPage{}, fmt.Errorf("scan user drawing: %w", err)
		}
		d.Author.ID = d.UserID
		populateURLs(&d)
		rawDrawings = append(rawDrawings, d)

		item := UserDrawingItem{Drawing: d}
		if pixabayID.Valid {
			item.Reference = &archive.RoundReference{
				LobbyID:       d.LobbyID,
				RoundNumber:   d.RoundNumber,
				PixabayID:     int(pixabayID.Int64),
				PreviewURL:    previewURL.String,
				LargeImageURL: largeURL.String,
				PageURL:       pageURL.String,
				Width:         int(refW.Int64),
				Height:        int(refH.Int64),
				Photographer:  photog.String,
			}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return UserDrawingsPage{}, fmt.Errorf("iterate user drawings: %w", err)
	}

	if err := s.hydrateReactions(ctx, rawDrawings, userID); err != nil {
		return UserDrawingsPage{}, err
	}
	for i := range items {
		items[i].Drawing = rawDrawings[i]
	}

	return UserDrawingsPage{
		Drawings: items,
		Total:    total,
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
	if _, err := s.db.ExecContext(ctx, `DELETE FROM drawings WHERE id = ?`, id); err != nil {
		return Drawing{}, fmt.Errorf("delete drawing: %w", err)
	}
	return d, nil
}

func scanDrawings(rows *sql.Rows) ([]Drawing, error) {
	list := make([]Drawing, 0)
	for rows.Next() {
		var d Drawing
		if err := rows.Scan(
			&d.ID, &d.LobbyID, &d.RoundNumber, &d.UserID, &d.Author.Nickname, &d.Author.AvatarURL,
			&d.FilePath, &d.ThumbPath, &d.MimeType, &d.Width, &d.Height, &d.SizeBytes,
			&d.Caption, &d.CreatedAt, &d.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan drawing: %w", err)
		}
		d.Author.ID = d.UserID
		populateURLs(&d)
		list = append(list, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate drawings: %w", err)
	}
	return list, nil
}

func (s *SQLiteStore) hydrateReactions(ctx context.Context, drawings []Drawing, viewerUserID string) error {
	if len(drawings) == 0 {
		return nil
	}

	indexByID := make(map[string]int, len(drawings))
	placeholders := make([]string, len(drawings))
	args := make([]any, len(drawings))
	for i, d := range drawings {
		indexByID[d.ID] = i
		placeholders[i] = "?"
		args[i] = d.ID
	}

	inClause := strings.Join(placeholders, ",")
	rows, err := s.db.QueryContext(ctx,
		`SELECT drawing_id, emoji, COUNT(1)
		 FROM drawing_reactions
		 WHERE drawing_id IN (`+inClause+`)
		 GROUP BY drawing_id, emoji`,
		args...,
	)
	if err != nil {
		return fmt.Errorf("query reaction counts: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var drawingID, emoji string
		var count int
		if err := rows.Scan(&drawingID, &emoji, &count); err != nil {
			return fmt.Errorf("scan reaction count: %w", err)
		}
		if idx, ok := indexByID[drawingID]; ok {
			drawings[idx].Reactions[emoji] = count
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate reaction counts: %w", err)
	}

	if viewerUserID == "" {
		return nil
	}

	myArgs := append(append([]any{}, args...), viewerUserID)
	myRows, err := s.db.QueryContext(ctx,
		`SELECT drawing_id, emoji
		 FROM drawing_reactions
		 WHERE drawing_id IN (`+inClause+`) AND user_id = ?
		 ORDER BY emoji ASC`,
		myArgs...,
	)
	if err != nil {
		return fmt.Errorf("query viewer reactions: %w", err)
	}
	defer func() { _ = myRows.Close() }()

	for myRows.Next() {
		var drawingID, emoji string
		if err := myRows.Scan(&drawingID, &emoji); err != nil {
			return fmt.Errorf("scan viewer reaction: %w", err)
		}
		if idx, ok := indexByID[drawingID]; ok {
			drawings[idx].MyReactions = append(drawings[idx].MyReactions, emoji)
		}
	}
	return myRows.Err()
}
