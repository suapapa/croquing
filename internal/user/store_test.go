package user

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/suapapa/croquing/internal/db"
)

func TestSQLiteUserStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	store := NewSQLiteStore(sqlDB)
	baseTime := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return baseTime }

	// First login provisions a member.
	alice, err := store.UpsertFromOIDC(ctx, OIDCUpsertInput{
		KeycloakSub: "sub-alice",
		Email:       "alice@example.com",
		Nickname:    "Alice",
	})
	if err != nil {
		t.Fatalf("UpsertFromOIDC alice: %v", err)
	}
	if alice.Role != RoleMember || alice.Status != StatusActive {
		t.Fatalf("unexpected initial alice: %+v", alice)
	}

	// Update profile customizes nickname & avatar.
	customNick := "Sketching Alice"
	avatar := "https://cdn.example.com/alice.png"
	alice, err = store.UpdateProfile(ctx, alice.ID, ProfileUpdateInput{
		Nickname:  &customNick,
		AvatarURL: &avatar,
	})
	if err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if alice.Nickname != customNick || alice.AvatarURL != avatar {
		t.Fatalf("unexpected updated profile: %+v", alice)
	}

	// Subsequent OIDC login preserves custom nickname, promotes admin if claim set.
	store.now = func() time.Time { return baseTime.Add(time.Hour) }
	alice, err = store.UpsertFromOIDC(ctx, OIDCUpsertInput{
		KeycloakSub: "sub-alice",
		Email:       "alice+new@example.com",
		Nickname:    "Keycloak Name",
		IsAdmin:     true,
	})
	if err != nil {
		t.Fatalf("second UpsertFromOIDC: %v", err)
	}
	if alice.Nickname != customNick {
		t.Fatalf("expected custom nickname preserved, got %q", alice.Nickname)
	}
	if alice.Role != RoleAdmin || alice.Email != "alice+new@example.com" {
		t.Fatalf("expected admin promotion and updated email, got %+v", alice)
	}

	// Provision Bob and test List + UpdateRoleStatus.
	store.now = func() time.Time { return baseTime.Add(2 * time.Hour) }
	bob, err := store.UpsertFromOIDC(ctx, OIDCUpsertInput{
		KeycloakSub: "sub-bob",
		Email:       "bob@example.com",
		Nickname:    "Bob",
	})
	if err != nil {
		t.Fatalf("UpsertFromOIDC bob: %v", err)
	}

	suspended := StatusSuspended
	bob, err = store.UpdateRoleStatus(ctx, bob.ID, AdminUpdateInput{Status: &suspended})
	if err != nil {
		t.Fatalf("UpdateRoleStatus bob: %v", err)
	}
	if bob.Status != StatusSuspended {
		t.Fatalf("expected bob suspended, got %+v", bob)
	}

	res, err := store.List(ctx, ListFilter{Query: "bob", Status: StatusSuspended})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if res.Total != 1 || len(res.Users) != 1 || res.Users[0].ID != bob.ID {
		t.Fatalf("unexpected List result: %+v", res)
	}

	// Local uploaded avatar path is accepted.
	localAvatar := "/api/avatars/123e4567-e89b-12d3-a456-426614174000.webp"
	if got, err := NormalizeAvatarURL(localAvatar); err != nil || got != localAvatar {
		t.Fatalf("NormalizeAvatarURL(%q) = (%q, %v), want (%q, nil)", localAvatar, got, err, localAvatar)
	}
	for _, bad := range []string{"/api/avatars/../secret.webp", "/api/avatars/sub/file.webp", "/api/avatars/pic.png"} {
		if _, err := NormalizeAvatarURL(bad); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for %q, got %v", bad, err)
		}
	}

	// Invalid profile input rejected.
	badAvatar := "javascript:alert(1)"
	if _, err := store.UpdateProfile(ctx, alice.ID, ProfileUpdateInput{AvatarURL: &badAvatar}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for javascript avatar URL, got %v", err)
	}
}
