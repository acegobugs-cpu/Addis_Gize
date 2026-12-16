package entities

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// LiveSessionStatus represents the lifecycle state of a live session.
type LiveSessionStatus string

const (
	LiveSessionStatusDraft     LiveSessionStatus = "draft"
	LiveSessionStatusScheduled LiveSessionStatus = "scheduled"
	LiveSessionStatusLive      LiveSessionStatus = "live"
	LiveSessionStatusEnded     LiveSessionStatus = "ended"
)

// LiveSession represents an independent live news session.
type LiveSession struct {
	ID        uuid.UUID         `json:"id"`
	Slug      string            `json:"slug"`
	Title     string            `json:"title"`
	Summary   *string           `json:"summary,omitempty"`
	Category  *string           `json:"category,omitempty"`
	StreamURL *string           `json:"stream_url,omitempty"`
	Status    LiveSessionStatus `json:"status"`
	Version   int64             `json:"version"`
	StartedAt *time.Time        `json:"started_at,omitempty"`
	EndedAt   *time.Time        `json:"ended_at,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

const (
	LiveEventSessionStarted = "session_started"
	LiveEventSessionEnded   = "session_ended"
	LiveEventSnapshot       = "snapshot"
)

// LiveEvent is the envelope published to Redis Pub/Sub and forwarded over SSE.
type LiveEvent struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// SessionEndedPayload is the payload for a session_ended event.
type SessionEndedPayload struct {
	ID uuid.UUID `json:"id"`
}

// CreateLiveSessionParams holds the fields required to insert and start a live session.
type CreateLiveSessionParams struct {
	Slug      string
	Title     string
	Summary   *string
	Category  *string
	StreamURL *string
}
