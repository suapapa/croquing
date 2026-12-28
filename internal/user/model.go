// Package user manages member profiles, roles, and statuses backed by SQLite.
package user

import (
	"errors"
	"strings"
	"time"
)

// Role defines the site-level authorization role of a member.
type Role string

const (
	RoleMember Role = "member"
	RoleAdmin  Role = "admin"
)

// Status defines whether a member account is active or suspended.
type Status string

const (
	StatusActive    Status = "active"
	StatusSuspended Status = "suspended"
)

var (
	// ErrNotFound is returned when a user record does not exist.
	ErrNotFound = errors.New("user not found")
	// ErrInvalidInput is returned when user profile or admin update fields fail validation.
	ErrInvalidInput = errors.New("invalid user input")
)

// User represents a Croquing member linked to a Keycloak OIDC subject.
type User struct {
	ID          string    `json:"id"`
	KeycloakSub string    `json:"-"`
	Email       string    `json:"email"`
	Nickname    string    `json:"nickname"`
	AvatarURL   string    `json:"avatar_url"`
	Role        Role      `json:"role"`
	Status      Status    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	LastLoginAt time.Time `json:"last_login_at"`
}

// PublicProfile is the minimal public author metadata displayed in galleries.
type PublicProfile struct {
	ID        string `json:"id"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatar_url"`
}

// Public returns the public projection of a User.
func (u User) Public() PublicProfile {
	return PublicProfile{
		ID:        u.ID,
		Nickname:  u.Nickname,
		AvatarURL: u.AvatarURL,
	}
}

// IsAdmin reports whether the user has the site admin role.
func (u User) IsAdmin() bool {
	return u.Role == RoleAdmin
}

// IsActive reports whether the user account is active (not suspended).
func (u User) IsActive() bool {
	return u.Status == StatusActive
}

// IsValidRole reports whether r is a supported Role.
func IsValidRole(r Role) bool {
	return r == RoleMember || r == RoleAdmin
}

// IsValidStatus reports whether s is a supported Status.
func IsValidStatus(s Status) bool {
	return s == StatusActive || s == StatusSuspended
}

// NormalizeNickname trims whitespace and validates nickname bounds.
func NormalizeNickname(raw string) (string, error) {
	nick := strings.TrimSpace(raw)
	if nick == "" || len([]rune(nick)) > 40 {
		return "", ErrInvalidInput
	}
	return nick, nil
}

// AvatarURLPrefix is the URL path prefix for server-stored uploaded avatars.
const AvatarURLPrefix = "/api/avatars/"

// NormalizeAvatarURL validates an optional avatar URL (empty, http/https, or /api/avatars/<file>.webp).
func NormalizeAvatarURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", nil
	}
	if len(u) > 500 {
		return "", ErrInvalidInput
	}
	if strings.HasPrefix(u, AvatarURLPrefix) {
		file := strings.TrimPrefix(u, AvatarURLPrefix)
		if file == "" || strings.ContainsAny(file, `/\?#`) || strings.Contains(file, "..") || !strings.HasSuffix(file, ".webp") {
			return "", ErrInvalidInput
		}
		return u, nil
	}
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return "", ErrInvalidInput
	}
	return u, nil
}
