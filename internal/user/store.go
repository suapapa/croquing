package user

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// OIDCUpsertInput holds identity claims passed when a user signs in.
type OIDCUpsertInput struct {
	KeycloakSub string
	Email       string
	Nickname    string
	AvatarURL   string
	IsAdmin     bool
}

// Store defines persistence operations for members.
type Store interface {
	UpsertFromOIDC(ctx context.Context, input OIDCUpsertInput) (User, error)
	GetByID(ctx context.Context, id string) (User, error)
}

// SQLiteStore implements Store using SQLite.
type SQLiteStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewSQLiteStore creates a SQLite-backed user Store.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{
		db:  db,
		now: func() time.Time { return time.Now().UTC() },
	}
}

// UpsertFromOIDC creates a member on first login or updates login metadata on subsequent logins.
// Custom nicknames and avatars already set by the member are preserved.
func (s *SQLiteStore) UpsertFromOIDC(ctx context.Context, input OIDCUpsertInput) (User, error) {
	sub := strings.TrimSpace(input.KeycloakSub)
	if sub == "" {
		return User{}, fmt.Errorf("upsert user: %w: empty keycloak_sub", ErrInvalidInput)
	}

	now := s.now()
	var existing User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, keycloak_sub, email, nickname, avatar_url, role, status, created_at, updated_at, last_login_at
		 FROM users
		 WHERE keycloak_sub = ?`,
		sub,
	).Scan(
		&existing.ID,
		&existing.KeycloakSub,
		&existing.Email,
		&existing.Nickname,
		&existing.AvatarURL,
		&existing.Role,
		&existing.Status,
		&existing.CreatedAt,
		&existing.UpdatedAt,
		&existing.LastLoginAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		nick := strings.TrimSpace(input.Nickname)
		if nick == "" {
			nick = "Artist"
		}
		role := RoleMember
		if input.IsAdmin {
			role = RoleAdmin
		}

		u := User{
			ID:          uuid.NewString(),
			KeycloakSub: sub,
			Email:       strings.TrimSpace(input.Email),
			Nickname:    nick,
			AvatarURL:   strings.TrimSpace(input.AvatarURL),
			Role:        role,
			Status:      StatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
			LastLoginAt: now,
		}

		_, err := s.db.ExecContext(ctx,
			`INSERT INTO users (id, keycloak_sub, email, nickname, avatar_url, role, status, created_at, updated_at, last_login_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			u.ID, u.KeycloakSub, u.Email, u.Nickname, u.AvatarURL, u.Role, u.Status, u.CreatedAt, u.UpdatedAt, u.LastLoginAt,
		)
		if err != nil {
			return User{}, fmt.Errorf("insert user: %w", err)
		}
		return u, nil
	}
	if err != nil {
		return User{}, fmt.Errorf("query user by sub: %w", err)
	}

	if email := strings.TrimSpace(input.Email); email != "" {
		existing.Email = email
	}
	if existing.Nickname == "" && strings.TrimSpace(input.Nickname) != "" {
		existing.Nickname = strings.TrimSpace(input.Nickname)
	}
	if existing.AvatarURL == "" && strings.TrimSpace(input.AvatarURL) != "" {
		existing.AvatarURL = strings.TrimSpace(input.AvatarURL)
	}
	if input.IsAdmin && existing.Role != RoleAdmin {
		existing.Role = RoleAdmin
	}
	existing.LastLoginAt = now
	existing.UpdatedAt = now

	_, err = s.db.ExecContext(ctx,
		`UPDATE users
		 SET email = ?, nickname = ?, avatar_url = ?, role = ?, updated_at = ?, last_login_at = ?
		 WHERE id = ?`,
		existing.Email, existing.Nickname, existing.AvatarURL, existing.Role, existing.UpdatedAt, existing.LastLoginAt, existing.ID,
	)
	if err != nil {
		return User{}, fmt.Errorf("update user on login: %w", err)
	}

	return existing, nil
}

// GetByID fetches a member by internal UUID.
func (s *SQLiteStore) GetByID(ctx context.Context, id string) (User, error) {
	var u User
	err := s.db.QueryRowContext(ctx,
		`SELECT id, keycloak_sub, email, nickname, avatar_url, role, status, created_at, updated_at, last_login_at
		 FROM users
		 WHERE id = ?`,
		id,
	).Scan(
		&u.ID,
		&u.KeycloakSub,
		&u.Email,
		&u.Nickname,
		&u.AvatarURL,
		&u.Role,
		&u.Status,
		&u.CreatedAt,
		&u.UpdatedAt,
		&u.LastLoginAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("query user by id: %w", err)
	}
	return u, nil
}
