package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"app/internal/domain/entities"
	"app/internal/domain/services"
	"app/internal/pkg/errors"
)

// LiveSessionHandler handles admin and SSE endpoints for live sessions.
type LiveSessionHandler struct {
	handler *Handler
	service *services.LiveSessionService
}

// NewLiveSessionHandler creates a new LiveSessionHandler.
func NewLiveSessionHandler(service *services.LiveSessionService) *LiveSessionHandler {
	return &LiveSessionHandler{
		handler: NewHandler(),
		service: service,
	}
}

// StartLiveSessionRequest represents the payload for creating and starting a live session.
type StartLiveSessionRequest struct {
	Slug      string  `json:"slug" validate:"required,min=2,max=255"`
	Title     string  `json:"title" validate:"required,min=2,max=255"`
	Summary   *string `json:"summary,omitempty"`
	Category  *string `json:"category,omitempty" validate:"omitempty,max=100"`
	StreamURL *string `json:"stream_url,omitempty" validate:"omitempty,url"`
}

// StartSession handles POST /api/v1/admin/live-sessions.
func (h *LiveSessionHandler) StartSession(w http.ResponseWriter, r *http.Request) {
	req, ok := r.Context().Value(ValidatedBodyKey).(StartLiveSessionRequest)
	if !ok {
		h.handler.RespondError(w, errors.ErrInternalServer.W("Failed to validate request", ""))
		return
	}

	session, err := h.service.StartSession(r.Context(), entities.CreateLiveSessionParams{
		Slug:      req.Slug,
		Title:     req.Title,
		Summary:   req.Summary,
		Category:  req.Category,
		StreamURL: req.StreamURL,
	})
	if err != nil {
		h.handler.RespondError(w, err)
		return
	}

	h.handler.RespondJSON(w, http.StatusCreated, session)
}

// EndSession handles POST /api/v1/admin/live-sessions/{id}/end.
func (h *LiveSessionHandler) EndSession(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		h.handler.RespondError(w, errors.ErrInvalidInput.W("Invalid live session ID", err.Error()))
		return
	}

	session, err := h.service.EndSession(r.Context(), id)
	if err != nil {
		h.handler.RespondError(w, err)
		return
	}

	h.handler.RespondJSON(w, http.StatusOK, session)
}

// ListActiveSessions handles GET /api/v1/live-sessions.
func (h *LiveSessionHandler) ListActiveSessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := h.service.GetActiveSnapshot(r.Context())
	if err != nil {
		h.handler.RespondError(w, err)
		return
	}

	h.handler.RespondJSON(w, http.StatusOK, sessions)
}

// Stream handles GET /api/v1/live-sessions/stream (Server-Sent Events).
func (h *LiveSessionHandler) Stream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		h.handler.RespondError(w, errors.ErrInternalServer.W("Streaming unsupported", ""))
		return
	}

	// Disable server write deadline for this long-lived SSE connection.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	// Subscribe before reading the snapshot so no transition event is missed.
	eventsCh, unsubscribe := h.service.Subscribe()
	defer unsubscribe()

	snapshot, err := h.service.GetActiveSnapshot(r.Context())
	if err != nil {
		h.handler.RespondError(w, err)
		return
	}

	snapshotJSON, err := json.Marshal(snapshot)
	if err != nil {
		h.handler.RespondError(w, errors.ErrInternalServer.W("Failed to marshal live snapshot", err.Error()))
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	if err := writeSSEEvent(w, flusher, entities.LiveEventSnapshot, snapshotJSON); err != nil {
		return
	}

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case evt, open := <-eventsCh:
			if !open {
				return
			}
			if err := writeSSEEvent(w, flusher, evt.Type, evt.Payload); err != nil {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeSSEEvent(w http.ResponseWriter, flusher http.Flusher, eventType string, data []byte) error {
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventType, data); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}
