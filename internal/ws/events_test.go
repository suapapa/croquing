package ws

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/suapapa/croquing/internal/lobby"
)

func TestBroadcastEventDrawingAndReactions(t *testing.T) {
	t.Parallel()

	store := lobby.NewMemoryStore()
	sync := NewSnapshotSync(store)
	handler := NewHandler(sync, nil)

	created, err := store.Create(context.Background(), 5*time.Minute)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	conn := dialLobbyWS(t, handler, created.ID)
	defer func() { _ = conn.Close() }()

	// Consume initial snapshot.
	readSnapshotMessage(t, conn)

	if err := sync.BroadcastEvent(created.ID, MessageTypeDrawingAdded, DrawingAddedPayload{
		RoundNumber: 1,
		Drawing:     map[string]any{"id": "d-1"},
	}); err != nil {
		t.Fatalf("BroadcastEvent drawing_added error = %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read drawing_added: %v", err)
	}
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env.Type != MessageTypeDrawingAdded {
		t.Fatalf("env.Type = %q, want %q", env.Type, MessageTypeDrawingAdded)
	}

	if err := sync.BroadcastEvent(created.ID, MessageTypeReactionUpdated, ReactionUpdatedPayload{
		RoundNumber: 1,
		DrawingID:   "d-1",
		Counts:      map[string]int{"heart": 2},
	}); err != nil {
		t.Fatalf("BroadcastEvent reaction_updated error = %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, raw, err = conn.ReadMessage()
	if err != nil {
		t.Fatalf("read reaction_updated: %v", err)
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env.Type != MessageTypeReactionUpdated {
		t.Fatalf("env.Type = %q, want %q", env.Type, MessageTypeReactionUpdated)
	}
	var payload ReactionUpdatedPayload
	if err := json.Unmarshal(env.Payload, &payload); err != nil {
		t.Fatalf("unmarshal reaction payload: %v", err)
	}
	if payload.DrawingID != "d-1" || payload.Counts["heart"] != 2 {
		t.Fatalf("unexpected reaction payload: %+v", payload)
	}
}
