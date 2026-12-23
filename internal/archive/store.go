// Package archive persists lobby session metadata and round reference photos in SQLite.
package archive

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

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
	db  *sql.DB
	now func() time.Time
}

// NewSQLiteStore creates a SQLite-backed archive Store.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{
		db:  db,
		now: func() time.Time { return time.Now().UTC() },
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

	now := s.now()
	createdAt := lob.CreatedAt.UTC()
	if createdAt.IsZero() {
		createdAt = now
	}

	var hostUserID any
	if lob.HostUserID != "" {
		hostUserID = lob.HostUserID
	}

	var startedAt any
	if lob.Phase == lobby.PhaseDrawing || lob.Phase == lobby.PhaseBetweenRounds || lob.Phase == lobby.PhaseFinished {
		startedAt = now
	}
	var finishedAt any
	if lob.Phase == lobby.PhaseFinished {
		finishedAt = now
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO lobby_archives (lobby_id, host_user_id, total_rounds, draw_duration_minutes, phase, started_at, finished_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(lobby_id) DO UPDATE SET
		   host_user_id = COALESCE(excluded.host_user_id, lobby_archives.host_user_id),
		   total_rounds = excluded.total_rounds,
		   draw_duration_minutes = excluded.draw_duration_minutes,
		   phase = excluded.phase,
		   started_at = COALESCE(lobby_archives.started_at, excluded.started_at),
		   finished_at = COALESCE(lobby_archives.finished_at, excluded.finished_at)`,
		lob.ID,
		hostUserID,
		len(lob.PhotoOrder),
		lobby.DrawDurationToMinutes(lob.DrawDuration),
		string(lob.Phase),
		startedAt,
		finishedAt,
		createdAt,
	)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("upsert lobby_archives: %w", err)
	}

	if len(lob.PhotoOrder) > 0 {
		ordered, err := lob.OrderedPhotos()
		if err == nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM lobby_rounds WHERE lobby_id = ?`, lob.ID); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("clear lobby_rounds: %w", err)
			}
			for i, photo := range ordered {
				_, err := tx.ExecContext(ctx,
					`INSERT INTO lobby_rounds (lobby_id, round_number, pixabay_id, preview_url, large_image_url, page_url, width, height, photographer)
					 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					lob.ID, i+1, photo.PixabayID, photo.PreviewURL, photo.LargeImageURL, photo.PageURL, photo.Width, photo.Height, photo.User,
				)
				if err != nil {
					_ = tx.Rollback()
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
	var (
		a          LobbyArchive
		hostUserID sql.NullString
		phase      string
		startedAt  sql.NullTime
		finishedAt sql.NullTime
	)

	err := s.db.QueryRowContext(ctx,
		`SELECT lobby_id, host_user_id, total_rounds, draw_duration_minutes, phase, started_at, finished_at, created_at
		 FROM lobby_archives
		 WHERE lobby_id = ?`,
		lobbyID,
	).Scan(&a.LobbyID, &hostUserID, &a.TotalRounds, &a.DrawDurationMinutes, &phase, &startedAt, &finishedAt, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return LobbyArchive{}, ErrNotFound
	}
	if err != nil {
		return LobbyArchive{}, fmt.Errorf("query lobby_archive: %w", err)
	}

	if hostUserID.Valid {
		a.HostUserID = hostUserID.String
	}
	a.Phase = lobby.LobbyPhase(phase)
	if startedAt.Valid {
		t := startedAt.Time
		a.StartedAt = &t
	}
	if finishedAt.Valid {
		t := finishedAt.Time
		a.FinishedAt = &t
	}
	return a, nil
}

// ListRounds returns all archived reference photos for a lobby ordered by round_number ascending.
func (s *SQLiteStore) ListRounds(ctx context.Context, lobbyID string) ([]RoundReference, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT lobby_id, round_number, pixabay_id, preview_url, large_image_url, page_url, width, height, photographer
		 FROM lobby_rounds
		 WHERE lobby_id = ?
		 ORDER BY round_number ASC`,
		lobbyID,
	)
	if err != nil {
		return nil, fmt.Errorf("list lobby_rounds: %w", err)
	}
	defer func() { _ = rows.Close() }()

	rounds := make([]RoundReference, 0)
	for rows.Next() {
		var r RoundReference
		if err := rows.Scan(
			&r.LobbyID,
			&r.RoundNumber,
			&r.PixabayID,
			&r.PreviewURL,
			&r.LargeImageURL,
			&r.PageURL,
			&r.Width,
			&r.Height,
			&r.Photographer,
		); err != nil {
			return nil, fmt.Errorf("scan lobby_round: %w", err)
		}
		rounds = append(rounds, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate lobby_rounds: %w", err)
	}
	return rounds, nil
}

// GetRound retrieves a single 1-based round reference photo for a lobby.
func (s *SQLiteStore) GetRound(ctx context.Context, lobbyID string, roundNumber int) (RoundReference, error) {
	var r RoundReference
	err := s.db.QueryRowContext(ctx,
		`SELECT lobby_id, round_number, pixabay_id, preview_url, large_image_url, page_url, width, height, photographer
		 FROM lobby_rounds
		 WHERE lobby_id = ? AND round_number = ?`,
		lobbyID, roundNumber,
	).Scan(
		&r.LobbyID,
		&r.RoundNumber,
		&r.PixabayID,
		&r.PreviewURL,
		&r.LargeImageURL,
		&r.PageURL,
		&r.Width,
		&r.Height,
		&r.Photographer,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return RoundReference{}, ErrNotFound
	}
	if err != nil {
		return RoundReference{}, fmt.Errorf("query lobby_round: %w", err)
	}
	return r, nil
}
