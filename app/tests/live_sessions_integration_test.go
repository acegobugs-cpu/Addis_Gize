package tests

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	stdErrors "errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"app/internal/domain/entities"
	"app/internal/domain/handlers"
	"app/internal/domain/repositories"
	"app/internal/domain/services"
	"app/internal/infra/caching"
	"app/internal/infra/database"
	httpInterface "app/internal/interfaces/http"
	"app/internal/pkg/config"
	"app/internal/pkg/errors"
	"app/internal/pkg/logger"
	"app/internal/pkg/token"
)

func setupLiveSessionsTestInfra(t *testing.T) (*database.Postgres, *caching.RedisCache) {
	t.Helper()
	_ = logger.Init("test")

	connStr := "postgres://postgres:postgres@localhost:5432/dailytimes_test?sslmode=disable"
	migrationDB, err := sql.Open("pgx", connStr)
	if err != nil {
		t.Fatalf("failed to open migration DB connection: %v", err)
	}
	if err := goose.Up(migrationDB, "../migrations"); err != nil {
		_ = migrationDB.Close()
		t.Fatalf("goose migrations failed: %v", err)
	}
	_ = migrationDB.Close()

	dbCfg := &config.DatabaseConfig{
		Host:            "localhost",
		Port:            5432,
		User:            "postgres",
		Password:        "postgres",
		DBName:          "dailytimes_test",
		SSLMode:         "disable",
		MaxOpenConns:    5,
		MaxIdleConns:    2,
		ConnMaxLifetime: 300,
	}

	pgDB, err := database.NewPostgres(dbCfg)
	if err != nil {
		t.Fatalf("failed to connect to test Postgres: %v", err)
	}

	cache, err := caching.NewRedisCache("localhost", 6379, "", 15)
	if err != nil {
		_ = pgDB.Close(context.Background())
		t.Fatalf("failed to connect to test Redis (DB 15): %v", err)
	}

	ctx := context.Background()
	if err := pgDB.Exec(ctx, "TRUNCATE TABLE live_sessions, categories CASCADE"); err != nil {
		_ = cache.Client.Close()
		_ = pgDB.Close(ctx)
		t.Fatalf("failed to truncate tables: %v", err)
	}
	if err := cache.Client.FlushDB(ctx).Err(); err != nil {
		_ = cache.Client.Close()
		_ = pgDB.Close(ctx)
		t.Fatalf("failed to flush test Redis DB: %v", err)
	}

	t.Cleanup(func() {
		_ = cache.Client.FlushDB(context.Background()).Err()
		_ = cache.Client.Close()
		_ = pgDB.Close(context.Background())
	})

	return pgDB, cache
}

func seedTestCategory(t *testing.T, pgDB *database.Postgres) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	catRepo := repositories.NewCategoryRepository(pgDB)

	catLoc := entities.NewCategory(entities.LocaleEnglish, "Politics", "politics")
	if err := catRepo.Create(ctx, catLoc); err != nil {
		t.Fatalf("failed to seed category: %v", err)
	}

	// Find parent category ID from category_locale
	var catID uuid.UUID
	if err := pgDB.QueryRow(ctx, `SELECT category_id FROM category_locale WHERE id = $1`, catLoc.ID).Scan(&catID); err != nil {
		t.Fatalf("failed to look up seeded category_id: %v", err)
	}
	if err := catRepo.AddLocale(ctx, entities.NewCategory(entities.LocaleAmharic, "ፖለቲካ", "politics-am"), catID); err != nil {
		t.Fatalf("failed to add Amharic category locale: %v", err)
	}
	return catID
}

func TestLiveSessionRepository_Integration(t *testing.T) {
	pgDB, _ := setupLiveSessionsTestInfra(t)
	repo := repositories.NewLiveSessionRepository(pgDB)
	ctx := context.Background()

	catID := seedTestCategory(t, pgDB)
	summaryEn := "Live coverage from Addis Ababa"
	summaryAm := "ቀጥታ ስርጭት ከአዲስ አበባ"
	streamURL := "https://cdn.example.com/live/addis.m3u8"

	// 1. CreateAndStart inserts a localized live session + category relation
	s1, err := repo.CreateAndStart(ctx, entities.CreateLiveSessionParams{
		StreamURL:   &streamURL,
		CategoryIDs: []uuid.UUID{catID},
		Translations: []entities.CreateLiveSessionLocaleParams{
			{Locale: entities.LocaleEnglish, Slug: "addis-live-1", Title: "Addis Live 1", Summary: &summaryEn},
			{Locale: entities.LocaleAmharic, Slug: "addis-live-1-am", Title: "አዲስ ቀጥታ 1", Summary: &summaryAm},
		},
	})
	if err != nil {
		t.Fatalf("CreateAndStart failed: %v", err)
	}
	if s1.Status != entities.LiveSessionStatusLive || s1.Version != 1 || s1.StartedAt == nil || s1.EndedAt != nil {
		t.Fatalf("unexpected created session state: %+v", s1)
	}
	if len(s1.Translations) != 2 {
		t.Fatalf("expected 2 translations, got %d", len(s1.Translations))
	}
	if len(s1.Categories) != 1 || s1.Categories[0].ID != catID || s1.Categories[0].Translations[entities.LocaleAmharic].Name != "ፖለቲካ" {
		t.Fatalf("unexpected categories on created session: %+v", s1.Categories)
	}

	// 2. Duplicate (locale, slug) returns ErrConflict
	_, err = repo.CreateAndStart(ctx, entities.CreateLiveSessionParams{
		Translations: []entities.CreateLiveSessionLocaleParams{
			{Locale: entities.LocaleEnglish, Slug: "addis-live-1", Title: "Duplicate Slug"},
		},
	})
	var appErr *errors.AppError
	if !stdErrors.As(err, &appErr) || appErr.StatusCode != errors.ErrConflict.StatusCode {
		t.Fatalf("expected ErrConflict on duplicate (locale, slug), got %v", err)
	}

	// 3. Create a second live session (ordered newer)
	time.Sleep(10 * time.Millisecond)
	s2, err := repo.CreateAndStart(ctx, entities.CreateLiveSessionParams{
		Translations: []entities.CreateLiveSessionLocaleParams{
			{Locale: entities.LocaleEnglish, Slug: "addis-live-2", Title: "Addis Live 2"},
		},
	})
	if err != nil {
		t.Fatalf("CreateAndStart second session failed: %v", err)
	}

	// 4. ListLive returns both ordered by started_at DESC with translations & categories
	liveList, err := repo.ListLive(ctx)
	if err != nil {
		t.Fatalf("ListLive failed: %v", err)
	}
	if len(liveList) != 2 || liveList[0].ID != s2.ID || liveList[1].ID != s1.ID {
		t.Fatalf("unexpected ListLive order/count: %+v", liveList)
	}
	if len(liveList[1].Translations) != 2 || len(liveList[1].Categories) != 1 {
		t.Fatalf("expected hydrated translations and categories on ListLive: %+v", liveList[1])
	}

	// 5. EndSession transitions to ended and bumps version
	ended, err := repo.EndSession(ctx, s1.ID)
	if err != nil {
		t.Fatalf("EndSession failed: %v", err)
	}
	if ended.Status != entities.LiveSessionStatusEnded || ended.Version != 2 || ended.EndedAt == nil {
		t.Fatalf("unexpected ended session state: %+v", ended)
	}

	// 6. Ending again returns ErrConflict
	_, err = repo.EndSession(ctx, s1.ID)
	if !stdErrors.As(err, &appErr) || appErr.StatusCode != errors.ErrConflict.StatusCode {
		t.Fatalf("expected ErrConflict when ending already-ended session, got %v", err)
	}

	// 7. Ending non-existent ID returns ErrResourceNotFound
	_, err = repo.EndSession(ctx, uuid.New())
	if !stdErrors.As(err, &appErr) || appErr.StatusCode != errors.ErrResourceNotFound.StatusCode {
		t.Fatalf("expected ErrResourceNotFound for unknown ID, got %v", err)
	}
}

func TestLiveSessionService_RedisSnapshotAndMultiInstancePubSub_Integration(t *testing.T) {
	pgDB, cache := setupLiveSessionsTestInfra(t)
	ctx := context.Background()

	catID := seedTestCategory(t, pgDB)
	repo := repositories.NewLiveSessionRepository(pgDB)
	svcA := services.NewLiveSessionService(repo, cache)
	svcB := services.NewLiveSessionService(repo, cache)

	svcA.StartSubscriber(ctx)
	defer svcA.StopSubscriber()
	time.Sleep(100 * time.Millisecond)

	subCh, unsub := svcA.Subscribe()
	defer unsub()

	// Instance B starts a localized session -> Instance A's subscriber receives session_started.
	started, err := svcB.StartSession(ctx, entities.CreateLiveSessionParams{
		CategoryIDs: []uuid.UUID{catID},
		Translations: []entities.CreateLiveSessionLocaleParams{
			{Locale: entities.LocaleEnglish, Slug: "election-desk", Title: "Election Desk Live"},
			{Locale: entities.LocaleAmharic, Slug: "mircha-desk", Title: "የምርጫ ዴስክ ቀጥታ"},
		},
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}

	rawVal, err := cache.Client.HGet(ctx, services.RedisActiveSessionsKey, started.ID.String()).Result()
	if err != nil {
		t.Fatalf("expected session in Redis Hash %s: %v", services.RedisActiveSessionsKey, err)
	}
	var cached entities.LiveSession
	if err := json.Unmarshal([]byte(rawVal), &cached); err != nil {
		t.Fatalf("failed to unmarshal Redis Hash value: %v", err)
	}
	if cached.ID != started.ID || len(cached.Translations) != 2 || len(cached.Categories) != 1 {
		t.Fatalf("Redis Hash mismatch: got %+v, want %+v", cached, started)
	}

	select {
	case evt := <-subCh:
		if evt.Type != entities.LiveEventSessionStarted {
			t.Fatalf("expected event %q, got %q", entities.LiveEventSessionStarted, evt.Type)
		}
		var payload entities.LiveSession
		if err := json.Unmarshal(evt.Payload, &payload); err != nil {
			t.Fatalf("failed to unmarshal session_started payload: %v", err)
		}
		if payload.ID != started.ID || len(payload.Translations) != 2 {
			t.Fatalf("expected localized session ID %s, got %+v", started.ID, payload)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for session_started on Instance A")
	}

	// Verify SyncSnapshotFromDB restores Redis Hash after Redis flush.
	if err := cache.Client.Del(ctx, services.RedisActiveSessionsKey).Err(); err != nil {
		t.Fatalf("failed to delete Redis snapshot key: %v", err)
	}
	if err := svcA.SyncSnapshotFromDB(ctx); err != nil {
		t.Fatalf("SyncSnapshotFromDB failed: %v", err)
	}
	snapshot, err := svcA.GetActiveSnapshot(ctx)
	if err != nil {
		t.Fatalf("GetActiveSnapshot failed: %v", err)
	}
	if len(snapshot) != 1 || snapshot[0].ID != started.ID || len(snapshot[0].Categories) != 1 {
		t.Fatalf("expected snapshot with 1 localized session after SyncSnapshotFromDB, got %+v", snapshot)
	}

	// Instance B ends the session -> Redis HDEL + Instance A receives session_ended.
	if _, err := svcB.EndSession(ctx, started.ID); err != nil {
		t.Fatalf("EndSession failed: %v", err)
	}

	exists, err := cache.Client.HExists(ctx, services.RedisActiveSessionsKey, started.ID.String()).Result()
	if err != nil {
		t.Fatalf("HExists failed: %v", err)
	}
	if exists {
		t.Fatal("expected ended session to be deleted from Redis Hash")
	}

	select {
	case evt := <-subCh:
		if evt.Type != entities.LiveEventSessionEnded {
			t.Fatalf("expected event %q, got %q", entities.LiveEventSessionEnded, evt.Type)
		}
		var payload entities.SessionEndedPayload
		if err := json.Unmarshal(evt.Payload, &payload); err != nil {
			t.Fatalf("failed to unmarshal session_ended payload: %v", err)
		}
		if payload.ID != started.ID {
			t.Fatalf("expected ended ID %s, got %s", started.ID, payload.ID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for session_ended on Instance A")
	}
}

type parsedSSEEvent struct {
	Event string
	Data  string
}

func readNextSSEEvent(t *testing.T, scanner *bufio.Scanner, timeout time.Duration) parsedSSEEvent {
	t.Helper()
	ch := make(chan parsedSSEEvent, 1)
	errCh := make(chan error, 1)

	go func() {
		var eventName string
		var dataLines []string
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if eventName != "" || len(dataLines) > 0 {
					ch <- parsedSSEEvent{
						Event: eventName,
						Data:  strings.Join(dataLines, "\n"),
					}
					return
				}
				continue
			}
			if strings.HasPrefix(line, ":") {
				continue
			}
			if strings.HasPrefix(line, "event:") {
				eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if strings.HasPrefix(line, "data:") {
				dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
		if err := scanner.Err(); err != nil {
			errCh <- err
			return
		}
		errCh <- fmt.Errorf("SSE stream closed unexpectedly")
	}()

	select {
	case evt := <-ch:
		return evt
	case err := <-errCh:
		t.Fatalf("SSE read error: %v", err)
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for SSE event after %s", timeout)
	}
	return parsedSSEEvent{}
}

func TestLiveSessions_HTTP_And_SSE_EndToEnd_Integration(t *testing.T) {
	pgDB, cache := setupLiveSessionsTestInfra(t)
	ctx := context.Background()

	catID := seedTestCategory(t, pgDB)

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
			Secret:         "integration-test-jwt-secret",
			AccessDuration: 15 * time.Minute,
			Issuer:         "dailytimes-test",
		},
	}

	repo := repositories.NewLiveSessionRepository(pgDB)
	liveSvc := services.NewLiveSessionService(repo, cache)
	liveSvc.StartSubscriber(ctx)
	defer liveSvc.StopSubscriber()
	time.Sleep(100 * time.Millisecond)

	liveHandler := handlers.NewLiveSessionHandler(liveSvc)
	tokenMgr := token.NewTokenManager(cfg.JWT.Secret, cfg.JWT.AccessDuration, cfg.JWT.Issuer)

	router := httpInterface.NewRouter(
		cfg,
		cache,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		liveHandler,
		tokenMgr,
	)

	srv := httptest.NewServer(router)
	defer srv.Close()

	accessToken, _, err := tokenMgr.GenerateAccessToken(&entities.User{ID: uuid.New()})
	if err != nil {
		t.Fatalf("failed to generate access token: %v", err)
	}

	csrfResp, err := http.Get(srv.URL + "/api/v1/auth/csrf/token")
	if err != nil {
		t.Fatalf("failed to get CSRF token: %v", err)
	}
	csrfResp.Body.Close()
	csrfCookies := csrfResp.Cookies()
	var csrfToken string
	for _, c := range csrfCookies {
		if c.Name == "csrf_token" {
			csrfToken = c.Value
			break
		}
	}
	if csrfToken == "" {
		t.Fatal("expected non-empty csrf_token cookie")
	}

	doAdminPost := func(path string, body []byte) *http.Response {
		req, err := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewReader(body))
		if err != nil {
			t.Fatalf("NewRequest failed: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("X-CSRF-Token", csrfToken)
		for _, c := range csrfCookies {
			req.AddCookie(c)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST %s failed: %v", path, err)
		}
		return resp
	}

	// 1. Admin starts Session 1 with localized translation and category_ids
	body1 := fmt.Sprintf(`{
		"category_ids": ["%s"],
		"translations": [
			{"locale": "am", "slug": "morning-brief-am", "title": "የጠዋት ዜና"}
		]
	}`, catID)
	resp1 := doAdminPost("/api/v1/admin/live-sessions", []byte(body1))
	if resp1.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating session 1, got %d", resp1.StatusCode)
	}
	var env1 struct {
		Data entities.LiveSession `json:"data"`
	}
	if err := json.NewDecoder(resp1.Body).Decode(&env1); err != nil {
		resp1.Body.Close()
		t.Fatalf("failed to decode session 1 response: %v", err)
	}
	resp1.Body.Close()
	session1 := env1.Data

	// 2. Client connects to SSE stream and immediately receives snapshot with Session 1
	sseResp, err := http.Get(srv.URL + "/api/v1/live-sessions/stream")
	if err != nil {
		t.Fatalf("failed to connect to SSE stream: %v", err)
	}
	defer sseResp.Body.Close()

	if ct := sseResp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("expected Content-Type text/event-stream, got %q", ct)
	}

	scanner := bufio.NewScanner(sseResp.Body)
	snapEvt := readNextSSEEvent(t, scanner, 3*time.Second)
	if snapEvt.Event != entities.LiveEventSnapshot {
		t.Fatalf("expected initial event %q, got %q", entities.LiveEventSnapshot, snapEvt.Event)
	}
	var snapSessions []entities.LiveSession
	if err := json.Unmarshal([]byte(snapEvt.Data), &snapSessions); err != nil {
		t.Fatalf("failed to unmarshal snapshot data: %v", err)
	}
	if len(snapSessions) != 1 || snapSessions[0].ID != session1.ID || len(snapSessions[0].Categories) != 1 {
		t.Fatalf("unexpected initial snapshot: %+v", snapSessions)
	}

	// 3. Admin starts Session 2 -> open SSE client receives session_started
	resp2 := doAdminPost("/api/v1/admin/live-sessions", []byte(`{
		"translations": [
			{"locale": "en", "slug": "evening-news", "title": "Evening News"}
		]
	}`))
	if resp2.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating session 2, got %d", resp2.StatusCode)
	}
	var env2 struct {
		Data entities.LiveSession `json:"data"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&env2); err != nil {
		resp2.Body.Close()
		t.Fatalf("failed to decode session 2 response: %v", err)
	}
	resp2.Body.Close()
	session2 := env2.Data

	startedEvt := readNextSSEEvent(t, scanner, 3*time.Second)
	if startedEvt.Event != entities.LiveEventSessionStarted {
		t.Fatalf("expected %q event, got %q", entities.LiveEventSessionStarted, startedEvt.Event)
	}
	var startedPayload entities.LiveSession
	if err := json.Unmarshal([]byte(startedEvt.Data), &startedPayload); err != nil {
		t.Fatalf("failed to unmarshal session_started data: %v", err)
	}
	if startedPayload.ID != session2.ID || len(startedPayload.Translations) != 1 {
		t.Fatalf("expected session 2 ID %s, got %+v", session2.ID, startedPayload)
	}

	// 4. Admin adds a locale to Session 1 -> open SSE client receives session_updated
	addLocaleBody := fmt.Sprintf(`{
		"live_session_id": "%s",
		"locale": "en",
		"slug": "morning-brief-en",
		"title": "Morning Brief EN"
	}`, session1.ID)
	addLocaleResp := doAdminPost("/api/v1/admin/live-sessions/locale", []byte(addLocaleBody))
	addLocaleResp.Body.Close()
	if addLocaleResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 adding locale to session 1, got %d", addLocaleResp.StatusCode)
	}

	updatedEvt1 := readNextSSEEvent(t, scanner, 3*time.Second)
	if updatedEvt1.Event != entities.LiveEventSessionUpdated {
		t.Fatalf("expected %q event after add-locale, got %q", entities.LiveEventSessionUpdated, updatedEvt1.Event)
	}
	var updatedPayload1 entities.LiveSession
	if err := json.Unmarshal([]byte(updatedEvt1.Data), &updatedPayload1); err != nil {
		t.Fatalf("failed to unmarshal session_updated data: %v", err)
	}
	if updatedPayload1.ID != session1.ID || len(updatedPayload1.Translations) != 2 {
		t.Fatalf("expected 2 translations on session 1 after add-locale, got %+v", updatedPayload1)
	}

	// 5. Admin updates Session 1 via PATCH -> open SSE client receives session_updated
	patchReq, err := http.NewRequest(http.MethodPatch, srv.URL+"/api/v1/admin/live-sessions/"+session1.ID.String(), bytes.NewBufferString(`{
		"translation": {"locale": "en", "title": "Morning Brief EN Updated"}
	}`))
	if err != nil {
		t.Fatalf("NewRequest PATCH failed: %v", err)
	}
	patchReq.Header.Set("Content-Type", "application/json")
	patchReq.Header.Set("Authorization", "Bearer "+accessToken)
	patchReq.Header.Set("X-CSRF-Token", csrfToken)
	for _, c := range csrfCookies {
		patchReq.AddCookie(c)
	}
	patchResp, err := http.DefaultClient.Do(patchReq)
	if err != nil {
		t.Fatalf("PATCH failed: %v", err)
	}
	patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 patching session 1, got %d", patchResp.StatusCode)
	}

	updatedEvt2 := readNextSSEEvent(t, scanner, 3*time.Second)
	if updatedEvt2.Event != entities.LiveEventSessionUpdated {
		t.Fatalf("expected %q event after patch, got %q", entities.LiveEventSessionUpdated, updatedEvt2.Event)
	}
	var updatedPayload2 entities.LiveSession
	if err := json.Unmarshal([]byte(updatedEvt2.Data), &updatedPayload2); err != nil {
		t.Fatalf("failed to unmarshal session_updated data: %v", err)
	}
	enTr := updatedPayload2.TranslationForLocale(entities.LocaleEnglish)
	if enTr == nil || enTr.Title != "Morning Brief EN Updated" {
		t.Fatalf("expected updated EN title, got %+v", enTr)
	}

	// 6. Admin ends Session 1 -> open SSE client receives session_ended
	endResp := doAdminPost("/api/v1/admin/live-sessions/"+session1.ID.String()+"/end", nil)
	endResp.Body.Close()
	if endResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 ending session 1, got %d", endResp.StatusCode)
	}

	endedEvt := readNextSSEEvent(t, scanner, 3*time.Second)
	if endedEvt.Event != entities.LiveEventSessionEnded {
		t.Fatalf("expected %q event, got %q", entities.LiveEventSessionEnded, endedEvt.Event)
	}
	var endedPayload entities.SessionEndedPayload
	if err := json.Unmarshal([]byte(endedEvt.Data), &endedPayload); err != nil {
		t.Fatalf("failed to unmarshal session_ended data: %v", err)
	}
	if endedPayload.ID != session1.ID {
		t.Fatalf("expected ended ID %s, got %s", session1.ID, endedPayload.ID)
	}

	// 5. Reconnecting SSE client receives snapshot containing only Session 2
	sseResp2, err := http.Get(srv.URL + "/api/v1/live-sessions/stream")
	if err != nil {
		t.Fatalf("failed to reconnect to SSE stream: %v", err)
	}
	defer sseResp2.Body.Close()

	scanner2 := bufio.NewScanner(sseResp2.Body)
	snapEvt2 := readNextSSEEvent(t, scanner2, 3*time.Second)
	if snapEvt2.Event != entities.LiveEventSnapshot {
		t.Fatalf("expected %q on reconnect, got %q", entities.LiveEventSnapshot, snapEvt2.Event)
	}
	var snapSessions2 []entities.LiveSession
	if err := json.Unmarshal([]byte(snapEvt2.Data), &snapSessions2); err != nil {
		t.Fatalf("failed to unmarshal reconnect snapshot: %v", err)
	}
	if len(snapSessions2) != 1 || snapSessions2[0].ID != session2.ID {
		t.Fatalf("expected only session 2 in reconnect snapshot, got %+v", snapSessions2)
	}
}
