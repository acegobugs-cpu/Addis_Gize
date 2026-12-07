package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"app/internal/pkg/errors"
)

// ContextKey definitions to pass safely down the pipeline
type contextKey string

const ValidatedBodyKey contextKey = "validated_body"

// Handler unifies json utilities, context parsers, and input validation
type Handler struct {
	validator *validator.Validate
}

// NewHandler instances the complete utility toolbelt
func NewHandler() *Handler {
	return &Handler{
		validator: validator.New(),
	}
}

// RespondJSON handles all successful API responses using the unified layout
func (h *Handler) RespondJSON(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	response := errors.AppError{
		Success:    true,
		StatusCode: statusCode,
		Data:       data,
	}

	_ = json.NewEncoder(w).Encode(response)
}

// RespondError maps standard application failures to the exact same response structural layout
func (h *Handler) RespondError(w http.ResponseWriter, err error) {
	appErr := errors.FromAppError(err)

	if appErr == nil {
		panic("appErr is nil!")
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(appErr.GetStatusCode())

	_ = json.NewEncoder(w).Encode(appErr)
}

// ParseJSON acts as a raw parsing fallback if inline validation isn't used
func (h *Handler) ParseJSON(r *http.Request, v interface{}) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 10<<20) // Protects memory size limits
	return json.NewDecoder(r.Body).Decode(v)
}

func (h *Handler) GetUserIDFromContext(r *http.Request) (uuid.UUID, bool) {
	userID, ok := r.Context().Value("user_id").(uuid.UUID)
	return userID, ok
}

func (h *Handler) GetRequestID(r *http.Request) string {
	requestID, ok := r.Context().Value("request_id").(string)
	if !ok {
		return ""
	}
	return requestID
}

// ValidateBody acts as an endpoint-specific inline middleware decorator
func ValidateBody[T any](h *Handler, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req T

		// 1. Centralized bounded reader
		r.Body = http.MaxBytesReader(w, r.Body, 10<<20) // Keeps max upload protection intact

		decoder := json.NewDecoder(r.Body)
		// Disallow unknown fields to prevent silent structural issues
		decoder.DisallowUnknownFields()

		// 2. Decode the first (and only intended) JSON object
		if err := decoder.Decode(&req); err != nil {
			h.RespondError(w, errors.ErrInvalidInput.W("Malformed JSON payload", err.Error()))
			return
		}

		// 3. Prevent multiple objects or massive trailing whitespace bypasses
		// We expect this second decode to hit EOF if the payload is just a single object
		var dummy struct{}
		if err := decoder.Decode(&dummy); err != io.EOF {
			// If we get nil here, there's a second JSON object.
			// If we get an error other than EOF, there's garbage data.
			h.RespondError(w, errors.ErrInvalidInput.W("Payload must contain exactly one JSON object", "Multiple objects or trailing garbage detected"))
			return
		}

		// 4. Centralized Validation Run
		if err := h.validator.Struct(req); err != nil {
			h.RespondError(w, errors.ErrInvalidInput.W("Validation failed", err.Error()))
			return
		}

		// 5. Inject validated schema into Request Context
		ctx := context.WithValue(r.Context(), ValidatedBodyKey, req)
		next(w, r.WithContext(ctx))
	}
}
