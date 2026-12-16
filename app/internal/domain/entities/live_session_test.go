package entities

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLiveSessionStatusConstants(t *testing.T) {
	if LiveSessionStatusDraft != "draft" {
		t.Fatalf("expected draft, got %q", LiveSessionStatusDraft)
	}
	if LiveSessionStatusScheduled != "scheduled" {
		t.Fatalf("expected scheduled, got %q", LiveSessionStatusScheduled)
	}
	if LiveSessionStatusLive != "live" {
		t.Fatalf("expected live, got %q", LiveSessionStatusLive)
	}
	if LiveSessionStatusEnded != "ended" {
		t.Fatalf("expected ended, got %q", LiveSessionStatusEnded)
	}
}

func TestLiveSessionJSONSerialization(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	summary := "Breaking coverage"
	category := "politics"
	streamURL := "https://stream.example.com/live/index.m3u8"

	session := LiveSession{
		ID:        uuid.New(),
		Slug:      "breaking-news-live",
		Title:     "Breaking News Live",
		Summary:   &summary,
		Category:  &category,
		StreamURL: &streamURL,
		Status:    LiveSessionStatusLive,
		Version:   1,
		StartedAt: &now,
		CreatedAt: now,
		UpdatedAt: now,
	}

	raw, err := json.Marshal(session)
	if err != nil {
		t.Fatalf("failed to marshal LiveSession: %v", err)
	}

	var decoded LiveSession
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("failed to unmarshal LiveSession: %v", err)
	}

	if decoded.ID != session.ID || decoded.Slug != session.Slug || decoded.Title != session.Title {
		t.Fatalf("decoded identity mismatch: got %+v, want %+v", decoded, session)
	}
	if decoded.Status != LiveSessionStatusLive || decoded.Version != 1 {
		t.Fatalf("decoded status/version mismatch: got status=%s version=%d", decoded.Status, decoded.Version)
	}
	if decoded.Summary == nil || *decoded.Summary != summary {
		t.Fatalf("expected summary %q, got %v", summary, decoded.Summary)
	}
	if decoded.EndedAt != nil {
		t.Fatalf("expected nil EndedAt, got %v", decoded.EndedAt)
	}
}

func TestLiveEventJSONSerialization(t *testing.T) {
	id := uuid.New()
	payload, err := json.Marshal(SessionEndedPayload{ID: id})
	if err != nil {
		t.Fatalf("failed to marshal SessionEndedPayload: %v", err)
	}

	evt := LiveEvent{
		Type:    LiveEventSessionEnded,
		Payload: payload,
	}

	raw, err := json.Marshal(evt)
	if err != nil {
		t.Fatalf("failed to marshal LiveEvent: %v", err)
	}

	var decoded LiveEvent
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("failed to unmarshal LiveEvent: %v", err)
	}
	if decoded.Type != LiveEventSessionEnded {
		t.Fatalf("expected type %q, got %q", LiveEventSessionEnded, decoded.Type)
	}

	var decodedPayload SessionEndedPayload
	if err := json.Unmarshal(decoded.Payload, &decodedPayload); err != nil {
		t.Fatalf("failed to unmarshal event payload: %v", err)
	}
	if decodedPayload.ID != id {
		t.Fatalf("expected ID %s, got %s", id, decodedPayload.ID)
	}
}
