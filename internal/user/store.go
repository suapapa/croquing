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

// ProfileUpdateInput holds editable profile fields for PATCH /api/me.
type ProfileUpdateInput struct {
	Nickname  *string
	AvatarURL *string
}

// AdminUpdateInput holds admin-editable fields for PATCH /api/admin/users/:id.
type AdminUpdateInput struct {
	Role   *Role
	Status *Status
}

// ListFilter configures filtering and pagination for member listing.
type ListFilter struct {
	Query   string
	Role    Role
	Status  Status
	Page    int
	PerPage int
}

// ListResult holds a paginated list of members.
type ListResult struct {
	Users   []User `json:"users"`
	Total   int    `json:"total"`
	Page    int    `json:"page"`
	PerPage int    `json:"per_page"`
}

// Store defines persistence operations for members.
type Store interface {
	UpsertFromOIDC(ctx context.Context, input OIDCUpsertInput) (User, error)
	GetByID(ctx context.Context, id string) (User, error)
	UpdateProfile(ctx context.Context, userID string, input ProfileUpdateInput) (User, error)
	List(ctx context.Context, filter ListFilter) (ListResult, error)
	UpdateRoleStatus(ctx context.Context, userID string, input AdminUpdateInput) (User, error)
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

// UpdateProfile updates a member's own nickname and/or avatar URL.
func (s *SQLiteStore) UpdateProfile(ctx context.Context, userID string, input ProfileUpdateInput) (User, error) {
	u, err := s.GetByID(ctx, userID)
	if err != nil {
		return User{}, err
	}

	if input.Nickname != nil {
		nick, err := NormalizeNickname(*input.Nickname)
		if err != nil {
			return User{}, err
		}
		u.Nickname = nick
	}
	if input.AvatarURL != nil {
		avatar, err := NormalizeAvatarURL(*input.AvatarURL)
		if err != nil {
			return User{}, err
		}
		u.AvatarURL = avatar
	}

	u.UpdatedAt = s.now()
	_, err = s.db.ExecContext(ctx,
		`UPDATE users SET nickname = ?, avatar_url = ?, updated_at = ? WHERE id = ?`,
		u.Nickname, u.AvatarURL, u.UpdatedAt, u.ID,
	)
	if err != nil {
		return User{}, fmt.Errorf("update user profile: %w", err)
	}

	return u, nil
}

// List returns a filtered, paginated list of members ordered by newest first.
func (s *SQLiteStore) List(ctx context.Context, filter ListFilter) (ListResult, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	perPage := filter.PerPage
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}

	where := make([]string, 0, 3)
	args := make([]any, 0, 5)

	if q := strings.TrimSpace(filter.Query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		where = append(where, `(LOWER(nickname) LIKE ? OR LOWER(email) LIKE ?)`)
		args = append(args, like, like)
	}
	if filter.Role != "" {
		if !IsValidRole(filter.Role) {
			return ListResult{}, ErrInvalidInput
		}
		where = append(where, `role = ?`)
		args = append(args, filter.Role)
	}
	if filter.Status != "" {
		if !IsValidStatus(filter.Status) {
			return ListResult{}, ErrInvalidInput
		}
		where = append(where, `status = ?`)
		args = append(args, filter.Status)
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`+whereClause, args...).Scan(&total); err != nil {
		return ListResult{}, fmt.Errorf("count users: %w", err)
	}

	offset := (page - 1) * perPage
	queryArgs := append(append([]any{}, args...), perPage, offset)
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, keycloak_sub, email, nickname, avatar_url, role, status, created_at, updated_at, last_login_at
		 FROM users`+whereClause+`
		 ORDER BY created_at DESC, id DESC
		 LIMIT ? OFFSET ?`,
		queryArgs...,
	)
	if err != nil {
		return ListResult{}, fmt.Errorf("list users: %w", err)
	}
	defer func() { _ = rows.Close() }()

	users := make([]User, 0)
	for rows.Next() {
		var u User
		if err := rows.Scan(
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
		); err != nil {
			return ListResult{}, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, fmt.Errorf("iterate users: %w", err)
	}

	return ListResult{
		Users:   users,
		Total:   total,
		Page:    page,
		PerPage: perPage,
	}, nil
}

// UpdateRoleStatus updates a member's role and/or active status.
func (s *SQLiteStore) UpdateRoleStatus(ctx context.Context, userID string, input AdminUpdateInput) (User, error) {
	u, err := s.GetByID(ctx, userID)
	if err != nil {
		return User{}, err
	}

	if input.Role != nil {
		if !IsValidRole(*input.Role) {
			return User{}, ErrInvalidInput
		}
		u.Role = *input.Role
	}
	if input.Status != nil {
		if !IsValidStatus(*input.Status) {
			return User{}, ErrInvalidInput
		}
		u.Status = *input.Status
	}

	u.UpdatedAt = s.now()
	_, err = s.db.ExecContext(ctx,
		`UPDATE users SET role = ?, status = ?, updated_at = ? WHERE id = ?`,
		u.Role, u.Status, u.UpdatedAt, u.ID,
	)
	if err != nil {
		return User{}, fmt.Errorf("update user role/status: %w", err)
	}

	return u, nil
}
