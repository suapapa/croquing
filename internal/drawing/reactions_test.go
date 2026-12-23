package drawing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/suapapa/croquing/internal/archive"
	"github.com/suapapa/croquing/internal/db"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/user"
)

func TestSQLiteToggleReaction(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	userStore := user.NewSQLiteStore(sqlDB)
	alice, _ := userStore.UpsertFromOIDC(ctx, user.OIDCUpsertInput{KeycloakSub: "a", Nickname: "Alice"})
	bob, _ := userStore.UpsertFromOIDC(ctx, user.OIDCUpsertInput{KeycloakSub: "b", Nickname: "Bob"})

	archiveStore := archive.NewSQLiteStore(sqlDB)
	_ = archiveStore.UpsertLobby(ctx, &lobby.Lobby{
		ID:        "lob-r",
		Phase:     lobby.PhaseBetweenRounds,
		CreatedAt: time.Now().UTC(),
	})

	store := NewSQLiteStore(sqlDB)
	d, _, _, err := store.Upsert(ctx, UpsertInput{
		ID:          "draw-1",
		LobbyID:     "lob-r",
		RoundNumber: 1,
		UserID:      alice.ID,
		FilePath:    "f.jpg",
		ThumbPath:   "t.jpg",
		MimeType:    "image/jpeg",
	})
	if err != nil {
		t.Fatalf("Upsert drawing: %v", err)
	}

	// Reject unknown emoji.
	if _, err := store.ToggleReaction(ctx, d.ID, alice.ID, "poop"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid emoji, got %v", err)
	}

	// Alice adds heart.
	res, err := store.ToggleReaction(ctx, d.ID, alice.ID, "heart")
	if err != nil || !res.Added || res.Counts["heart"] != 1 || len(res.MyReactions) != 1 {
		t.Fatalf("alice add heart: %+v, err=%v", res, err)
	}

	// Bob adds heart and fire.
	res, err = store.ToggleReaction(ctx, d.ID, bob.ID, "heart")
	if err != nil || !res.Added || res.Counts["heart"] != 2 {
		t.Fatalf("bob add heart: %+v, err=%v", res, err)
	}
	res, err = store.ToggleReaction(ctx, d.ID, bob.ID, "fire")
	if err != nil || !res.Added || res.Counts["fire"] != 1 || len(res.MyReactions) != 2 {
		t.Fatalf("bob add fire: %+v, err=%v", res, err)
	}

	// Alice removes heart.
	res, err = store.ToggleReaction(ctx, d.ID, alice.ID, "heart")
	if err != nil || res.Added || res.Counts["heart"] != 1 || len(res.MyReactions) != 0 {
		t.Fatalf("alice remove heart: %+v, err=%v", res, err)
	}

	// Hydrated GetByID reflects Bob's reactions.
	hydrated, err := store.GetByID(ctx, d.ID, bob.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if hydrated.Reactions["heart"] != 1 || hydrated.Reactions["fire"] != 1 || len(hydrated.MyReactions) != 2 {
		t.Fatalf("unexpected hydrated reactions: %+v", hydrated)
	}
}
