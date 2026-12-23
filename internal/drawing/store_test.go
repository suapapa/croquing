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

func TestSQLiteDrawingStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	userStore := user.NewSQLiteStore(sqlDB)
	alice, err := userStore.UpsertFromOIDC(ctx, user.OIDCUpsertInput{KeycloakSub: "sub-a", Nickname: "Alice"})
	if err != nil {
		t.Fatalf("upsert alice: %v", err)
	}

	archiveStore := archive.NewSQLiteStore(sqlDB)
	lob := &lobby.Lobby{
		ID:             "lob-1",
		HostUserID:     alice.ID,
		Phase:          lobby.PhaseBetweenRounds,
		SelectedPhotos: []lobby.Photo{{PixabayID: 1, PreviewURL: "p", LargeImageURL: "l", PageURL: "u", Width: 800, Height: 600}},
		PhotoOrder:     []int{0},
		DrawDuration:   5 * time.Minute,
		CreatedAt:      time.Now().UTC(),
	}
	if err := archiveStore.UpsertLobby(ctx, lob); err != nil {
		t.Fatalf("upsert archive: %v", err)
	}

	store := NewSQLiteStore(sqlDB)

	first, oldFile, oldThumb, err := store.Upsert(ctx, UpsertInput{
		ID:          "d1",
		LobbyID:     "lob-1",
		RoundNumber: 1,
		UserID:      alice.ID,
		FilePath:    "drawings/lob-1/r1/d1.jpg",
		ThumbPath:   "drawings/lob-1/r1/d1_thumb.jpg",
		MimeType:    "image/jpeg",
		Width:       1000,
		Height:      800,
		SizeBytes:   12345,
		Caption:     "First try",
	})
	if err != nil {
		t.Fatalf("Upsert first: %v", err)
	}
	if oldFile != "" || oldThumb != "" || first.Author.Nickname != "Alice" {
		t.Fatalf("unexpected first result: %+v (%q, %q)", first, oldFile, oldThumb)
	}

	// Re-uploading in same round replaces previous drawing and returns old paths for cleanup.
	second, oldFile, oldThumb, err := store.Upsert(ctx, UpsertInput{
		ID:          "d2",
		LobbyID:     "lob-1",
		RoundNumber: 1,
		UserID:      alice.ID,
		FilePath:    "drawings/lob-1/r1/d2.jpg",
		ThumbPath:   "drawings/lob-1/r1/d2_thumb.jpg",
		MimeType:    "image/jpeg",
		Width:       1200,
		Height:      900,
		SizeBytes:   23456,
		Caption:     "Better version",
	})
	if err != nil {
		t.Fatalf("Upsert second: %v", err)
	}
	if oldFile != "drawings/lob-1/r1/d1.jpg" || oldThumb != "drawings/lob-1/r1/d1_thumb.jpg" {
		t.Fatalf("expected old paths returned, got %q / %q", oldFile, oldThumb)
	}
	if second.ID != "d2" || second.Caption != "Better version" {
		t.Fatalf("unexpected second drawing: %+v", second)
	}

	list, err := store.ListByLobbyRound(ctx, "lob-1", 1, alice.ID)
	if err != nil || len(list) != 1 || list[0].ID != "d2" {
		t.Fatalf("unexpected round list: %+v, err=%v", list, err)
	}

	page, err := store.ListByUser(ctx, alice.ID, 1, 10)
	if err != nil || page.Total != 1 || page.Drawings[0].Reference == nil || page.Drawings[0].Reference.PixabayID != 1 {
		t.Fatalf("unexpected user drawings page: %+v, err=%v", page, err)
	}

	deleted, err := store.Delete(ctx, "d2")
	if err != nil || deleted.FilePath != "drawings/lob-1/r1/d2.jpg" {
		t.Fatalf("Delete: %+v, err=%v", deleted, err)
	}
	if _, err := store.GetByID(ctx, "d2", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}
