package archive

import (
	"context"
	"testing"
	"time"

	"github.com/suapapa/croquing/internal/db"
	"github.com/suapapa/croquing/internal/lobby"
	"github.com/suapapa/croquing/internal/user"
)

func TestSQLiteArchiveStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()

	userStore := user.NewSQLiteStore(sqlDB)
	host, err := userStore.UpsertFromOIDC(ctx, user.OIDCUpsertInput{
		KeycloakSub: "sub-host",
		Nickname:    "Host",
	})
	if err != nil {
		t.Fatalf("upsert host: %v", err)
	}

	archiveStore := NewSQLiteStore(sqlDB)
	memStore := lobby.NewMemoryStore()

	created, err := memStore.Create(ctx, 5*time.Minute)
	if err != nil {
		t.Fatalf("create lobby: %v", err)
	}
	if err := memStore.SetHostUserID(ctx, created.ID, host.ID); err != nil {
		t.Fatalf("set host: %v", err)
	}
	lob, _ := memStore.Get(ctx, created.ID)
	if err := archiveStore.UpsertLobby(ctx, lob); err != nil {
		t.Fatalf("UpsertLobby waiting: %v", err)
	}

	photos := []lobby.Photo{
		{PixabayID: 101, PreviewURL: "https://p/1", LargeImageURL: "https://l/1", PageURL: "https://u/1", Width: 800, Height: 600, User: "Photog1"},
		{PixabayID: 202, PreviewURL: "https://p/2", LargeImageURL: "https://l/2", PageURL: "https://u/2", Width: 1024, Height: 768, User: "Photog2"},
	}
	if err := memStore.SetSelectedPhotos(ctx, created.ID, photos); err != nil {
		t.Fatalf("SetSelectedPhotos: %v", err)
	}
	if err := memStore.MarkReady(ctx, created.ID); err != nil {
		t.Fatalf("MarkReady: %v", err)
	}
	if err := memStore.StartSession(ctx, created.ID, time.Now()); err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if err := memStore.FinishSession(ctx, created.ID); err != nil {
		t.Fatalf("FinishSession: %v", err)
	}

	lob, _ = memStore.Get(ctx, created.ID)
	if err := archiveStore.UpsertLobby(ctx, lob); err != nil {
		t.Fatalf("UpsertLobby finished: %v", err)
	}

	got, err := archiveStore.GetLobby(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetLobby: %v", err)
	}
	if got.HostUserID != host.ID || got.TotalRounds != 2 || got.Phase != lobby.PhaseFinished || got.FinishedAt == nil {
		t.Fatalf("unexpected LobbyArchive: %+v", got)
	}

	rounds, err := archiveStore.ListRounds(ctx, created.ID)
	if err != nil {
		t.Fatalf("ListRounds: %v", err)
	}
	if len(rounds) != 2 || rounds[0].RoundNumber != 1 || rounds[1].RoundNumber != 2 {
		t.Fatalf("unexpected rounds: %+v", rounds)
	}

	r1, err := archiveStore.GetRound(ctx, created.ID, 1)
	if err != nil {
		t.Fatalf("GetRound(1): %v", err)
	}
	if r1.PixabayID != rounds[0].PixabayID {
		t.Fatalf("GetRound mismatch: %+v vs %+v", r1, rounds[0])
	}
}
