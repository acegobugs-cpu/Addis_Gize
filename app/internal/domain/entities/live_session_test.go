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

func TestLiveSessionJSONSerializationAndLocaleLookup(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	summaryEn := "Breaking coverage"
	summaryAm := "ሰበር ዜና"
	streamURL := "https://stream.example.com/live/index.m3u8"
	sessionID := uuid.New()
	catID := uuid.New()

	session := LiveSession{
		ID:        sessionID,
		StreamURL: &streamURL,
		Status:    LiveSessionStatusLive,
		Version:   1,
		StartedAt: &now,
		CreatedAt: now,
		UpdatedAt: now,
		Translations: []*LiveSessionLocale{
			{
				ID:            uuid.New(),
				LiveSessionID: sessionID,
				Locale:        LocaleEnglish,
				Title:         "Breaking News Live",
				Slug:          "breaking-news-live",
				Summary:       &summaryEn,
				CreatedAt:     now,
				UpdatedAt:     now,
			},
			{
				ID:            uuid.New(),
				LiveSessionID: sessionID,
				Locale:        LocaleAmharic,
				Title:         "ሰበር ዜና ቀጥታ",
				Slug:          "seber-zena-ketita",
				Summary:       &summaryAm,
				CreatedAt:     now,
				UpdatedAt:     now,
			},
		},
		Categories: []Cat{
			{
				ID: catID,
				Translations: map[Locale]CatTranslation{
					LocaleEnglish: {ID: uuid.New(), Locale: LocaleEnglish, Name: "Politics", Slug: "politics"},
					LocaleAmharic: {ID: uuid.New(), Locale: LocaleAmharic, Name: "ፖለቲካ", Slug: "politics-am"},
				},
			},
		},
	}

	raw, err := json.Marshal(session)
	if err != nil {
		t.Fatalf("failed to marshal LiveSession: %v", err)
	}

	var decoded LiveSession
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("failed to unmarshal LiveSession: %v", err)
	}

	if decoded.ID != session.ID || len(decoded.Translations) != 2 || len(decoded.Categories) != 1 {
		t.Fatalf("decoded mismatch: got %+v", decoded)
	}
	if decoded.EndedAt != nil {
		t.Fatalf("expected nil EndedAt, got %v", decoded.EndedAt)
	}

	amTr := decoded.TranslationForLocale(LocaleAmharic)
	if amTr == nil || amTr.Title != "ሰበር ዜና ቀጥታ" {
		t.Fatalf("expected Amharic translation, got %+v", amTr)
	}
	fallbackTr := decoded.TranslationForLocale(LocaleSwahili)
	if fallbackTr == nil || fallbackTr.Locale != LocaleEnglish {
		t.Fatalf("expected fallback to first translation, got %+v", fallbackTr)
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
