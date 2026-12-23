// Package auth provides Keycloak OIDC authentication and BFF session management.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrSessionNotFound is returned when a session token is missing or expired.
	ErrSessionNotFound = errors.New("auth session not found")
	// ErrOIDCNotConfigured is returned when OIDC login is requested without OIDC configuration.
	ErrOIDCNotConfigured = errors.New("oidc provider is not configured")
	// ErrInvalidState is returned when the OAuth state cookie or parameter fails verification.
	ErrInvalidState = errors.New("invalid oauth state")
)

// Session represents a persisted BFF authentication session.
type Session struct {
	ID        string
	UserID    string
	IDToken   string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// SessionStore persists BFF login sessions.
type SessionStore interface {
	Create(ctx context.Context, userID, idToken string, ttl time.Duration) (rawToken string, session Session, err error)
	Get(ctx context.Context, rawToken string) (Session, error)
	Delete(ctx context.Context, rawToken string) error
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}

// SQLiteSessionStore stores hashed session tokens in SQLite.
type SQLiteSessionStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewSQLiteSessionStore constructs a SQLite-backed SessionStore.
func NewSQLiteSessionStore(db *sql.DB) *SQLiteSessionStore {
	return &SQLiteSessionStore{
		db:  db,
		now: func() time.Time { return time.Now().UTC() },
	}
}

// Create generates a new random session token, stores its SHA-256 hash, and returns the raw token.
func (s *SQLiteSessionStore) Create(ctx context.Context, userID, idToken string, ttl time.Duration) (string, Session, error) {
	if userID == "" {
		return "", Session{}, fmt.Errorf("create session: userID is required")
	}
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}

	rawToken, err := generateRandomToken(32)
	if err != nil {
		return "", Session{}, fmt.Errorf("generate session token: %w", err)
	}

	now := s.now()
	sess := Session{
		ID:        hashToken(rawToken),
		UserID:    userID,
		IDToken:   idToken,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO auth_sessions (id, user_id, id_token, expires_at, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		sess.ID, sess.UserID, sess.IDToken, sess.ExpiresAt, sess.CreatedAt,
	)
	if err != nil {
		return "", Session{}, fmt.Errorf("insert auth session: %w", err)
	}

	return rawToken, sess, nil
}

// Get looks up a session by raw token and rejects expired sessions.
func (s *SQLiteSessionStore) Get(ctx context.Context, rawToken string) (Session, error) {
	if rawToken == "" {
		return Session{}, ErrSessionNotFound
	}

	id := hashToken(rawToken)
	var sess Session
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, id_token, expires_at, created_at
		 FROM auth_sessions
		 WHERE id = ?`,
		id,
	).Scan(&sess.ID, &sess.UserID, &sess.IDToken, &sess.ExpiresAt, &sess.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Session{}, ErrSessionNotFound
		}
		return Session{}, fmt.Errorf("query auth session: %w", err)
	}

	if !s.now().Before(sess.ExpiresAt) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE id = ?`, id)
		return Session{}, ErrSessionNotFound
	}

	return sess, nil
}

// Delete removes the session identified by rawToken.
func (s *SQLiteSessionStore) Delete(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE id = ?`, hashToken(rawToken)); err != nil {
		return fmt.Errorf("delete auth session: %w", err)
	}
	return nil
}

// DeleteExpired removes all sessions that expired at or before now.
func (s *SQLiteSessionStore) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM auth_sessions WHERE expires_at <= ?`, now.UTC())
	if err != nil {
		return 0, fmt.Errorf("delete expired auth sessions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("rows affected: %w", err)
	}
	return n, nil
}

func generateRandomToken(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
