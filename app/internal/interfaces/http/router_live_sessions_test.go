package http

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"app/internal/domain/handlers"
	"app/internal/domain/services"
	"app/internal/infra/caching"
	"app/internal/pkg/config"
	"app/internal/pkg/logger"
	"app/internal/pkg/token"
)

func newTestRouter(t *testing.T) *Router {
	t.Helper()
	_ = logger.Init("test")

	cfg := &config.Config{
		Server: config.ServerConfig{
			Environment: "test",
			ReadTimeout: 2 * time.Second,
			IsProd:      false,
		},
		Security: config.SecurityConfig{
			CSRFSecretKey: "12345678901234567890123456789012",
		},
		JWT: config.JWTConfig{
			Secret:         "test-jwt-secret-key-for-unit-tests",
			AccessDuration: 15 * time.Minute,
			Issuer:         "dailytimes-test",
		},
	}

	liveSvc := services.NewLiveSessionService(nil, nil)
	liveHandler := handlers.NewLiveSessionHandler(liveSvc)
	tokenMgr := token.NewTokenManager(cfg.JWT.Secret, cfg.JWT.AccessDuration, cfg.JWT.Issuer)

	return NewRouter(
		cfg,
		&caching.RedisCache{},
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		liveHandler,
		tokenMgr,
	)
}

func TestRouter_AdminLiveSessionsRequireCSRFAndAuth(t *testing.T) {
	r := newTestRouter(t)

	// 1. Missing CSRF token -> 403 Forbidden
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/live-sessions", bytes.NewBufferString(`{"slug":"live-1","title":"Live 1"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when CSRF token is missing, got %d (body=%s)", rec.Code, rec.Body.String())
	}

	// 2. Obtain CSRF token, then call without Authorization header -> 401 Unauthorized
	csrfReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf/token", nil)
	csrfRec := httptest.NewRecorder()
	r.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from /auth/csrf/token, got %d", csrfRec.Code)
	}
	var csrfToken string
	for _, c := range csrfRec.Result().Cookies() {
		if c.Name == "csrf_token" {
			csrfToken = c.Value
			break
		}
	}
	if csrfToken == "" {
		t.Fatal("expected non-empty csrf_token cookie")
	}

	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/live-sessions", bytes.NewBufferString(`{"slug":"live-1","title":"Live 1"}`))
	startReq.Header.Set("Content-Type", "application/json")
	startReq.Header.Set("X-CSRF-Token", csrfToken)
	for _, c := range csrfRec.Result().Cookies() {
		startReq.AddCookie(c)
	}
	startRec := httptest.NewRecorder()
	r.ServeHTTP(startRec, startReq)

	if startRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when Authorization header is missing, got %d (body=%s)", startRec.Code, startRec.Body.String())
	}

	// 3. End session route also requires auth -> 401 Unauthorized with CSRF but no Bearer token
	endReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/live-sessions/11111111-1111-1111-1111-111111111111/end", nil)
	endReq.Header.Set("X-CSRF-Token", csrfToken)
	for _, c := range csrfRec.Result().Cookies() {
		endReq.AddCookie(c)
	}
	endRec := httptest.NewRecorder()
	r.ServeHTTP(endRec, endReq)

	if endRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on end route without Bearer token, got %d (body=%s)", endRec.Code, endRec.Body.String())
	}
}
