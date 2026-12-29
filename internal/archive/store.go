// Package archive persists lobby session metadata and round reference photos in SQLite.
package archive

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/suapapa/croquing/internal/db/sqlc"
	"github.com/suapapa/croquing/internal/lobby"
)

// ErrNotFound is returned when a lobby or round archive record does not exist.
var ErrNotFound = errors.New("archive not found")

// LobbyArchive stores persistent metadata for a drawing session.
type LobbyArchive struct {
	LobbyID             string           `json:"lobby_id"`
	HostUserID          string           `json:"host_user_id,omitempty"`
	TotalRounds         int              `json:"total_rounds"`
	DrawDurationMinutes int              `json:"draw_duration_minutes"`
	Phase               lobby.LobbyPhase `json:"phase"`
	StartedAt           *time.Time       `json:"started_at,omitempty"`
	FinishedAt          *time.Time       `json:"finished_at,omitempty"`
	CreatedAt           time.Time        `json:"created_at"`
}

// RoundReference stores the reference Pixabay photo assigned to a 1-based round.
type RoundReference struct {
	LobbyID       string `json:"lobby_id"`
	RoundNumber   int    `json:"round_number"`
	PixabayID     int    `json:"pixabay_id"`
	PreviewURL    string `json:"preview_url"`
	LargeImageURL string `json:"large_image_url"`
	PageURL       string `json:"page_url"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Photographer  string `json:"photographer,omitempty"`
}

// Store persists and queries lobby session archives.
type Store interface {
	UpsertLobby(ctx context.Context, lob *lobby.Lobby) error
	GetLobby(ctx context.Context, lobbyID string) (LobbyArchive, error)
	ListRounds(ctx context.Context, lobbyID string) ([]RoundReference, error)
	GetRound(ctx context.Context, lobbyID string, roundNumber int) (RoundReference, error)
}

// SQLiteStore implements Store backed by SQLite.
type SQLiteStore struct {
	db      *sql.DB
	queries *sqlc.Queries
	now     func() time.Time
}

// NewSQLiteStore creates a SQLite-backed archive Store.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{
		db:      db,
		queries: sqlc.New(db),
		now:     func() time.Time { return time.Now().UTC() },
	}
}

// UpsertLobby saves or updates lobby metadata and (once shuffled) its ordered round references.
func (s *SQLiteStore) UpsertLobby(ctx context.Context, lob *lobby.Lobby) error {
	if lob == nil || lob.ID == "" {
		return fmt.Errorf("upsert archive: lobby is required")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin archive tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := s.queries.WithTx(tx)

	now := s.now()
	createdAt := lob.CreatedAt.UTC()
	if createdAt.IsZero() {
		createdAt = now
	}

	var hostUserID sql.NullString
	if lob.HostUserID != "" {
		hostUserID = sql.NullString{String: lob.HostUserID, Valid: true}
	}

	var startedAt sql.NullTime
	if lob.Phase == lobby.PhaseDrawing || lob.Phase == lobby.PhaseBetweenRounds || lob.Phase == lobby.PhaseFinished {
		startedAt = sql.NullTime{Time: now, Valid: true}
	}
	var finishedAt sql.NullTime
	if lob.Phase == lobby.PhaseFinished {
		finishedAt = sql.NullTime{Time: now, Valid: true}
	}

	err = q.UpsertLobbyArchive(ctx, sqlc.UpsertLobbyArchiveParams{
		LobbyID:             lob.ID,
		HostUserID:          hostUserID,
		TotalRounds:         int64(len(lob.PhotoOrder)),
		DrawDurationMinutes: int64(lobby.DrawDurationToMinutes(lob.DrawDuration)),
		Phase:               string(lob.Phase),
		StartedAt:           startedAt,
		FinishedAt:          finishedAt,
		CreatedAt:           createdAt,
	})
	if err != nil {
		return fmt.Errorf("upsert lobby_archives: %w", err)
	}

	if len(lob.PhotoOrder) > 0 {
		ordered, err := lob.OrderedPhotos()
		if err == nil {
			if err := q.DeleteLobbyRounds(ctx, lob.ID); err != nil {
				return fmt.Errorf("clear lobby_rounds: %w", err)
			}
			for i, photo := range ordered {
				err := q.InsertLobbyRound(ctx, sqlc.InsertLobbyRoundParams{
					LobbyID:       lob.ID,
					RoundNumber:   int64(i + 1),
					PixabayID:     int64(photo.PixabayID),
					PreviewUrl:    photo.PreviewURL,
					LargeImageUrl: photo.LargeImageURL,
					PageUrl:       photo.PageURL,
					Width:         int64(photo.Width),
					Height:        int64(photo.Height),
					Photographer:  photo.User,
				})
				if err != nil {
					return fmt.Errorf("insert lobby_round %d: %w", i+1, err)
				}
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit archive tx: %w", err)
	}
	return nil
}

// GetLobby retrieves persistent session archive metadata by lobby ID.
func (s *SQLiteStore) GetLobby(ctx context.Context, lobbyID string) (LobbyArchive, error) {
	row, err := s.queries.GetLobbyArchive(ctx, lobbyID)
	if errors.Is(err, sql.ErrNoRows) {
		return LobbyArchive{}, ErrNotFound
	}
	if err != nil {
		return LobbyArchive{}, fmt.Errorf("query lobby_archive: %w", err)
	}

	a := LobbyArchive{
		LobbyID:             row.LobbyID,
		TotalRounds:         int(row.TotalRounds),
		DrawDurationMinutes: int(row.DrawDurationMinutes),
		Phase:               lobby.LobbyPhase(row.Phase),
		CreatedAt:           row.CreatedAt,
	}
	if row.HostUserID.Valid {
		a.HostUserID = row.HostUserID.String
	}
	if row.StartedAt.Valid {
		t := row.StartedAt.Time
		a.StartedAt = &t
	}
	if row.FinishedAt.Valid {
		t := row.FinishedAt.Time
		a.FinishedAt = &t
	}
	return a, nil
}

// ListRounds returns all archived reference photos for a lobby ordered by round_number ascending.
func (s *SQLiteStore) ListRounds(ctx context.Context, lobbyID string) ([]RoundReference, error) {
	rows, err := s.queries.ListLobbyRounds(ctx, lobbyID)
	if err != nil {
		return nil, fmt.Errorf("list lobby_rounds: %w", err)
	}

	rounds := make([]RoundReference, 0, len(rows))
	for _, row := range rows {
		rounds = append(rounds, roundFromRow(row))
	}
	return rounds, nil
}

// GetRound retrieves a single 1-based round reference photo for a lobby.
func (s *SQLiteStore) GetRound(ctx context.Context, lobbyID string, roundNumber int) (RoundReference, error) {
	row, err := s.queries.GetLobbyRound(ctx, sqlc.GetLobbyRoundParams{
		LobbyID:     lobbyID,
		RoundNumber: int64(roundNumber),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return RoundReference{}, ErrNotFound
	}
	if err != nil {
		return RoundReference{}, fmt.Errorf("query lobby_round: %w", err)
	}
	return roundFromRow(row), nil
}

func roundFromRow(row sqlc.LobbyRound) RoundReference {
	return RoundReference{
		LobbyID:       row.LobbyID,
		RoundNumber:   int(row.RoundNumber),
		PixabayID:     int(row.PixabayID),
		PreviewURL:    row.PreviewUrl,
		LargeImageURL: row.LargeImageUrl,
		PageURL:       row.PageUrl,
		Width:         int(row.Width),
		Height:        int(row.Height),
		Photographer:  row.Photographer,
	}
}
