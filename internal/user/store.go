package user

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/suapapa/croquing/internal/db/sqlc"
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
	queries *sqlc.Queries
	now     func() time.Time
}

// NewSQLiteStore creates a SQLite-backed user Store.
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{
		queries: sqlc.New(db),
		now:     func() time.Time { return time.Now().UTC() },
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
	row, err := s.queries.GetUserByKeycloakSub(ctx, sub)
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

		err := s.queries.CreateUser(ctx, sqlc.CreateUserParams{
			ID:          u.ID,
			KeycloakSub: u.KeycloakSub,
			Email:       u.Email,
			Nickname:    u.Nickname,
			AvatarUrl:   u.AvatarURL,
			Role:        string(u.Role),
			Status:      string(u.Status),
			CreatedAt:   u.CreatedAt,
			UpdatedAt:   u.UpdatedAt,
			LastLoginAt: u.LastLoginAt,
		})
		if err != nil {
			return User{}, fmt.Errorf("insert user: %w", err)
		}
		return u, nil
	}
	if err != nil {
		return User{}, fmt.Errorf("query user by sub: %w", err)
	}

	existing := userFromRow(row)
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

	err = s.queries.UpdateUserOnLogin(ctx, sqlc.UpdateUserOnLoginParams{
		Email:       existing.Email,
		Nickname:    existing.Nickname,
		AvatarUrl:   existing.AvatarURL,
		Role:        string(existing.Role),
		UpdatedAt:   existing.UpdatedAt,
		LastLoginAt: existing.LastLoginAt,
		ID:          existing.ID,
	})
	if err != nil {
		return User{}, fmt.Errorf("update user on login: %w", err)
	}

	return existing, nil
}

// GetByID fetches a member by internal UUID.
func (s *SQLiteStore) GetByID(ctx context.Context, id string) (User, error) {
	row, err := s.queries.GetUserByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("query user by id: %w", err)
	}
	return userFromRow(row), nil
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
	err = s.queries.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{
		Nickname:  u.Nickname,
		AvatarUrl: u.AvatarURL,
		UpdatedAt: u.UpdatedAt,
		ID:        u.ID,
	})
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

	if filter.Role != "" && !IsValidRole(filter.Role) {
		return ListResult{}, ErrInvalidInput
	}
	if filter.Status != "" && !IsValidStatus(filter.Status) {
		return ListResult{}, ErrInvalidInput
	}

	query := strings.TrimSpace(filter.Query)
	total, err := s.queries.CountUsers(ctx, sqlc.CountUsersParams{
		Query:  query,
		Role:   string(filter.Role),
		Status: string(filter.Status),
	})
	if err != nil {
		return ListResult{}, fmt.Errorf("count users: %w", err)
	}

	offset := (page - 1) * perPage
	rows, err := s.queries.ListUsers(ctx, sqlc.ListUsersParams{
		Query:      query,
		Role:       string(filter.Role),
		Status:     string(filter.Status),
		PageLimit:  int64(perPage),
		PageOffset: int64(offset),
	})
	if err != nil {
		return ListResult{}, fmt.Errorf("list users: %w", err)
	}

	users := make([]User, 0, len(rows))
	for _, row := range rows {
		users = append(users, userFromRow(row))
	}

	return ListResult{
		Users:   users,
		Total:   int(total),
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
	err = s.queries.UpdateUserRoleStatus(ctx, sqlc.UpdateUserRoleStatusParams{
		Role:      string(u.Role),
		Status:    string(u.Status),
		UpdatedAt: u.UpdatedAt,
		ID:        u.ID,
	})
	if err != nil {
		return User{}, fmt.Errorf("update user role/status: %w", err)
	}

	return u, nil
}

func userFromRow(row sqlc.User) User {
	return User{
		ID:          row.ID,
		KeycloakSub: row.KeycloakSub,
		Email:       row.Email,
		Nickname:    row.Nickname,
		AvatarURL:   row.AvatarUrl,
		Role:        Role(row.Role),
		Status:      Status(row.Status),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
		LastLoginAt: row.LastLoginAt,
	}
}
