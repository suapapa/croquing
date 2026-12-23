// Package drawing manages per-round uploaded drawings and emoji reactions.
package drawing

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/user"
)

var (
	// ErrNotFound is returned when a drawing does not exist.
	ErrNotFound = errors.New("drawing not found")
	// ErrInvalidInput is returned when drawing metadata or emoji code is invalid.
	ErrInvalidInput = errors.New("invalid drawing input")
)

// AllowedEmojis lists the fixed emoji reaction codes supported in v2.
var AllowedEmojis = []string{"heart", "clap", "fire", "heart_eyes", "sparkles"}

// IsValidEmoji reports whether code is in AllowedEmojis.
func IsValidEmoji(code string) bool {
	return slices.Contains(AllowedEmojis, code)
}

// NormalizeCaption trims whitespace and enforces maximum caption length.
func NormalizeCaption(raw string) (string, error) {
	c := strings.TrimSpace(raw)
	if len([]rune(c)) > 200 {
		return "", ErrInvalidInput
	}
	return c, nil
}

// Drawing represents a participant's uploaded artwork for a lobby round.
type Drawing struct {
	ID          string             `json:"id"`
	LobbyID     string             `json:"lobby_id"`
	RoundNumber int                `json:"round_number"`
	UserID      string             `json:"user_id"`
	Author      user.PublicProfile `json:"author"`
	FilePath    string             `json:"-"`
	ThumbPath   string             `json:"-"`
	ImageURL    string             `json:"image_url"`
	ThumbURL    string             `json:"thumb_url"`
	MimeType    string             `json:"mime_type"`
	Width       int                `json:"width"`
	Height      int                `json:"height"`
	SizeBytes   int64              `json:"size_bytes"`
	Caption     string             `json:"caption"`
	Reactions   map[string]int     `json:"reactions"`
	MyReactions []string           `json:"my_reactions"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

// UserDrawingItem pairs a user's drawing with its optional round reference photo.
type UserDrawingItem struct {
	Drawing
	Reference *archive.RoundReference `json:"reference,omitempty"`
}

// UserDrawingsPage is a paginated list of a user's uploaded drawings.
type UserDrawingsPage struct {
	Drawings []UserDrawingItem `json:"drawings"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	PerPage  int               `json:"per_page"`
}

func populateURLs(d *Drawing) {
	d.ImageURL = fmt.Sprintf("/api/drawings/%s/image", d.ID)
	d.ThumbURL = fmt.Sprintf("/api/drawings/%s/thumb", d.ID)
	if d.Reactions == nil {
		d.Reactions = make(map[string]int)
	}
	if d.MyReactions == nil {
		d.MyReactions = make([]string, 0)
	}
}
