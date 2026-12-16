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

// LiveSessionLocale represents a localized translation of a live session.
type LiveSessionLocale struct {
	ID            uuid.UUID `json:"id"`
	LiveSessionID uuid.UUID `json:"live_session_id"`
	Locale        Locale    `json:"locale"`
	Title         string    `json:"title"`
	Slug          string    `json:"slug"`
	Summary       *string   `json:"summary,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// LiveSession represents an independent live news session with localized translations and categories.
type LiveSession struct {
	ID           uuid.UUID            `json:"id"`
	StreamURL    *string              `json:"stream_url,omitempty"`
	Status       LiveSessionStatus    `json:"status"`
	Version      int64                `json:"version"`
	StartedAt    *time.Time           `json:"started_at,omitempty"`
	EndedAt      *time.Time           `json:"ended_at,omitempty"`
	CreatedAt    time.Time            `json:"created_at"`
	UpdatedAt    time.Time            `json:"updated_at"`
	Translations []*LiveSessionLocale `json:"translations"`
	Categories   []Cat                `json:"categories,omitempty"`
}

// TranslationForLocale returns the translation matching locale, falling back to the first available translation.
func (s *LiveSession) TranslationForLocale(locale Locale) *LiveSessionLocale {
	for _, tr := range s.Translations {
		if tr.Locale == locale {
			return tr
		}
	}
	if len(s.Translations) > 0 {
		return s.Translations[0]
	}
	return nil
}

// CreateLiveSessionLocaleParams holds localized fields for a live session translation.
type CreateLiveSessionLocaleParams struct {
	Locale  Locale
	Title   string
	Slug    string
	Summary *string
}

// CreateLiveSessionParams holds the fields required to insert and start a localized live session.
type CreateLiveSessionParams struct {
	StreamURL    *string
	CategoryIDs  []uuid.UUID
	Translations []CreateLiveSessionLocaleParams
}

// LiveSessionTranslationPatch represents partial updates for a live session translation.
type LiveSessionTranslationPatch struct {
	ID      *uuid.UUID `json:"id,omitempty"`
	Locale  *Locale    `json:"locale,omitempty"`
	Title   *string    `json:"title,omitempty"`
	Slug    *string    `json:"slug,omitempty"`
	Summary *string    `json:"summary,omitempty"`
}

// LiveSessionPatch represents partial updates for a live session, its categories, and a translation.
type LiveSessionPatch struct {
	StreamURL   *string                      `json:"stream_url,omitempty"`
	CategoryIDs []uuid.UUID                  `json:"category_ids,omitempty"`
	Translation *LiveSessionTranslationPatch `json:"translation,omitempty"`
}

const (
	LiveEventSessionStarted = "session_started"
	LiveEventSessionUpdated = "session_updated"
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
