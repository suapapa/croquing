package ws

import "encoding/json"

const (
	MessageTypeSnapshot        = "snapshot"
	MessageTypeDrawingAdded    = "drawing_added"
	MessageTypeDrawingDeleted  = "drawing_deleted"
	MessageTypeReactionUpdated = "reaction_updated"
)

// DrawingAddedPayload is broadcast when a participant uploads or replaces a round drawing.
type DrawingAddedPayload struct {
	RoundNumber int `json:"round_number"`
	Drawing     any `json:"drawing"`
}

// DrawingDeletedPayload is broadcast when a drawing is removed.
type DrawingDeletedPayload struct {
	RoundNumber int    `json:"round_number"`
	DrawingID   string `json:"drawing_id"`
}

// ReactionUpdatedPayload is broadcast when a drawing's emoji reaction counts change.
type ReactionUpdatedPayload struct {
	RoundNumber int            `json:"round_number"`
	DrawingID   string         `json:"drawing_id"`
	Counts      map[string]int `json:"counts"`
}

// Envelope is the wire format for WebSocket messages.
type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// MarshalEnvelope serializes a typed message payload.
func MarshalEnvelope(messageType string, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	return json.Marshal(Envelope{
		Type:    messageType,
		Payload: raw,
	})
}
