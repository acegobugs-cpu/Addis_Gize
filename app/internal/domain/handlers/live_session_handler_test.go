package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"app/internal/pkg/errors"
)

func TestWriteSSEEvent(t *testing.T) {
	rec := httptest.NewRecorder()
	payload := []byte(`{"id":"123"}`)

	if err := writeSSEEvent(rec, rec, "session_ended", payload); err != nil {
		t.Fatalf("writeSSEEvent returned error: %v", err)
	}

	if !rec.Flushed {
		t.Fatal("expected ResponseRecorder to be flushed")
	}

	want := "event: session_ended\ndata: {\"id\":\"123\"}\n\n"
	if rec.Body.String() != want {
		t.Fatalf("unexpected SSE output:\ngot:  %q\nwant: %q", rec.Body.String(), want)
	}
}

func TestLiveSessionHandler_StartSession_MissingValidatedBody(t *testing.T) {
	h := NewLiveSessionHandler(nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/live-sessions", nil)
	rec := httptest.NewRecorder()

	h.StartSession(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestLiveSessionHandler_EndSession_InvalidUUID(t *testing.T) {
	h := NewLiveSessionHandler(nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/live-sessions/not-a-uuid/end", nil)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", "not-a-uuid")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	rec := httptest.NewRecorder()
	h.EndSession(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}

	var resp errors.AppError
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}
	if resp.StatusCode != errors.ErrInvalidInput.StatusCode {
		t.Fatalf("expected app status %d, got %d", errors.ErrInvalidInput.StatusCode, resp.StatusCode)
	}
}
