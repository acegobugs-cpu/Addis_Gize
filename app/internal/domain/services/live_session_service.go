package services

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"app/internal/domain/entities"
	"app/internal/domain/repositories"
	"app/internal/infra/caching"
	"app/internal/pkg/logger"
)

const (
	// RedisActiveSessionsKey is the Redis Hash mapping session_id -> serialized LiveSession JSON.
	RedisActiveSessionsKey = "live:active_sessions"
	// RedisLiveEventsChannel is the Redis Pub/Sub channel for live session lifecycle events.
	RedisLiveEventsChannel = "channel:live_events"
)

// LiveSessionService coordinates Postgres transactions, Redis snapshot state,
// Redis Pub/Sub fan-out, and local SSE client subscriptions.
type LiveSessionService struct {
	repo  *repositories.LiveSessionRepository
	redis *redis.Client

	mu      sync.RWMutex
	clients map[chan entities.LiveEvent]struct{}

	subMu  sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewLiveSessionService creates a new LiveSessionService.
func NewLiveSessionService(repo *repositories.LiveSessionRepository, cache *caching.RedisCache) *LiveSessionService {
	var rdb *redis.Client
	if cache != nil {
		rdb = cache.Client
	}
	return &LiveSessionService{
		repo:    repo,
		redis:   rdb,
		clients: make(map[chan entities.LiveEvent]struct{}),
	}
}

// StartSession creates and starts a live session in Postgres, updates the Redis
// active-sessions snapshot, and publishes a session_started event.
func (s *LiveSessionService) StartSession(ctx context.Context, params entities.CreateLiveSessionParams) (*entities.LiveSession, error) {
	session, err := s.repo.CreateAndStart(ctx, params)
	if err != nil {
		return nil, err
	}

	sessionJSON, err := json.Marshal(session)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal live session: %w", err)
	}

	if err := s.redis.HSet(ctx, RedisActiveSessionsKey, session.ID.String(), sessionJSON).Err(); err != nil {
		logger.Error("Failed to update Redis active sessions snapshot on start",
			zap.String("session_id", session.ID.String()),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to update Redis active snapshot: %w", err)
	}

	if err := s.publishEvent(ctx, entities.LiveEventSessionStarted, sessionJSON); err != nil {
		logger.Error("Failed to publish session_started event",
			zap.String("session_id", session.ID.String()),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to publish session_started event: %w", err)
	}

	return session, nil
}

// GetSessionByID fetches a single live session with all translations and categories.
func (s *LiveSessionService) GetSessionByID(ctx context.Context, id uuid.UUID) (*entities.LiveSession, error) {
	return s.repo.FindByID(ctx, id)
}

// AddLocale adds a new localized translation to an existing live session.
// If the session is currently live, it refreshes Redis and publishes a session_updated event.
func (s *LiveSessionService) AddLocale(ctx context.Context, sessionID uuid.UUID, params entities.CreateLiveSessionLocaleParams) (*entities.LiveSessionLocale, error) {
	session, createdLocale, err := s.repo.AddLocale(ctx, sessionID, params)
	if err != nil {
		return nil, err
	}

	if session.Status == entities.LiveSessionStatusLive {
		if err := s.syncAndPublishUpdate(ctx, session); err != nil {
			return nil, err
		}
	}

	return createdLocale, nil
}

// UpdateSession updates a live session's metadata, categories, and/or translation.
// If the session is currently live, it refreshes Redis and publishes a session_updated event.
func (s *LiveSessionService) UpdateSession(ctx context.Context, id uuid.UUID, patch entities.LiveSessionPatch) (*entities.LiveSession, error) {
	session, err := s.repo.Update(ctx, id, patch)
	if err != nil {
		return nil, err
	}

	if session.Status == entities.LiveSessionStatusLive {
		if err := s.syncAndPublishUpdate(ctx, session); err != nil {
			return nil, err
		}
	}

	return session, nil
}

func (s *LiveSessionService) syncAndPublishUpdate(ctx context.Context, session *entities.LiveSession) error {
	sessionJSON, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("failed to marshal updated live session: %w", err)
	}

	if err := s.redis.HSet(ctx, RedisActiveSessionsKey, session.ID.String(), sessionJSON).Err(); err != nil {
		logger.Error("Failed to update Redis active sessions snapshot on update",
			zap.String("session_id", session.ID.String()),
			zap.Error(err),
		)
		return fmt.Errorf("failed to update Redis active snapshot: %w", err)
	}

	if err := s.publishEvent(ctx, entities.LiveEventSessionUpdated, sessionJSON); err != nil {
		logger.Error("Failed to publish session_updated event",
			zap.String("session_id", session.ID.String()),
			zap.Error(err),
		)
		return fmt.Errorf("failed to publish session_updated event: %w", err)
	}

	return nil
}

// EndSession marks a live session as ended in Postgres, removes it from the
// Redis active-sessions snapshot, and publishes a session_ended event.
func (s *LiveSessionService) EndSession(ctx context.Context, id uuid.UUID) (*entities.LiveSession, error) {
	session, err := s.repo.EndSession(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.redis.HDel(ctx, RedisActiveSessionsKey, id.String()).Err(); err != nil {
		logger.Error("Failed to remove session from Redis active snapshot",
			zap.String("session_id", id.String()),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to update Redis active snapshot: %w", err)
	}

	payloadJSON, err := json.Marshal(entities.SessionEndedPayload{ID: id})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal session_ended payload: %w", err)
	}

	if err := s.publishEvent(ctx, entities.LiveEventSessionEnded, payloadJSON); err != nil {
		logger.Error("Failed to publish session_ended event",
			zap.String("session_id", id.String()),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to publish session_ended event: %w", err)
	}

	return session, nil
}

// GetActiveSnapshot reads all currently live sessions from the Redis Hash.
func (s *LiveSessionService) GetActiveSnapshot(ctx context.Context) ([]entities.LiveSession, error) {
	rawMap, err := s.redis.HGetAll(ctx, RedisActiveSessionsKey).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to read active sessions from Redis: %w", err)
	}

	sessions := make([]entities.LiveSession, 0, len(rawMap))
	for sessionID, raw := range rawMap {
		var session entities.LiveSession
		if err := json.Unmarshal([]byte(raw), &session); err != nil {
			logger.Warn("Skipping malformed live session entry in Redis",
				zap.String("session_id", sessionID),
				zap.Error(err),
			)
			continue
		}
		sessions = append(sessions, session)
	}

	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].StartedAt == nil && sessions[j].StartedAt == nil {
			return sessions[i].CreatedAt.After(sessions[j].CreatedAt)
		}
		if sessions[i].StartedAt == nil {
			return false
		}
		if sessions[j].StartedAt == nil {
			return true
		}
		return sessions[i].StartedAt.After(*sessions[j].StartedAt)
	})

	return sessions, nil
}

// SyncSnapshotFromDB rebuilds the Redis active-sessions Hash from Postgres.
func (s *LiveSessionService) SyncSnapshotFromDB(ctx context.Context) error {
	sessions, err := s.repo.ListLive(ctx)
	if err != nil {
		return err
	}

	pipe := s.redis.TxPipeline()
	pipe.Del(ctx, RedisActiveSessionsKey)
	if len(sessions) > 0 {
		fields := make(map[string]any, len(sessions))
		for _, session := range sessions {
			b, err := json.Marshal(session)
			if err != nil {
				return fmt.Errorf("failed to marshal live session %s: %w", session.ID, err)
			}
			fields[session.ID.String()] = b
		}
		pipe.HSet(ctx, RedisActiveSessionsKey, fields)
	}

	_, err = pipe.Exec(ctx)
	return err
}

// Subscribe registers a new SSE client channel and returns an idempotent unsubscribe function.
func (s *LiveSessionService) Subscribe() (<-chan entities.LiveEvent, func()) {
	ch := make(chan entities.LiveEvent, 32)

	s.mu.Lock()
	s.clients[ch] = struct{}{}
	s.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.clients, ch)
			close(ch)
			s.mu.Unlock()
		})
	}

	return ch, unsubscribe
}

// StartSubscriber begins listening to Redis Pub/Sub channel:live_events in the background
// and fans out received events to all connected SSE clients on this instance.
func (s *LiveSessionService) StartSubscriber(ctx context.Context) {
	s.subMu.Lock()
	if s.cancel != nil {
		s.subMu.Unlock()
		return
	}
	subCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	s.cancel = cancel
	s.done = done
	s.subMu.Unlock()

	go func() {
		defer close(done)

		for {
			if subCtx.Err() != nil {
				return
			}

			pubsub := s.redis.Subscribe(subCtx, RedisLiveEventsChannel)
			if _, err := pubsub.Receive(subCtx); err != nil {
				_ = pubsub.Close()
				if subCtx.Err() != nil {
					return
				}
				logger.Warn("Redis Pub/Sub subscribe failed, retrying",
					zap.String("channel", RedisLiveEventsChannel),
					zap.Error(err),
				)
				select {
				case <-subCtx.Done():
					return
				case <-time.After(time.Second):
					continue
				}
			}

			msgCh := pubsub.Channel()
			for {
				select {
				case <-subCtx.Done():
					_ = pubsub.Close()
					return
				case msg, ok := <-msgCh:
					if !ok {
						_ = pubsub.Close()
						goto reconnect
					}
					var evt entities.LiveEvent
					if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
						logger.Warn("Failed to unmarshal Redis live event",
							zap.Error(err),
						)
						continue
					}
					s.broadcast(evt)
				}
			}

		reconnect:
			if subCtx.Err() != nil {
				return
			}
			logger.Warn("Redis Pub/Sub channel closed, reconnecting",
				zap.String("channel", RedisLiveEventsChannel),
			)
			select {
			case <-subCtx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}()
}

// StopSubscriber stops the Redis Pub/Sub listener and waits for it to exit.
func (s *LiveSessionService) StopSubscriber() {
	s.subMu.Lock()
	cancel := s.cancel
	done := s.done
	s.cancel = nil
	s.done = nil
	s.subMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (s *LiveSessionService) publishEvent(ctx context.Context, eventType string, payload json.RawMessage) error {
	evt := entities.LiveEvent{
		Type:    eventType,
		Payload: payload,
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return s.redis.Publish(ctx, RedisLiveEventsChannel, data).Err()
}

func (s *LiveSessionService) broadcast(evt entities.LiveEvent) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for ch := range s.clients {
		select {
		case ch <- evt:
		default:
			logger.Warn("Dropping live event for slow SSE client",
				zap.String("event_type", evt.Type),
			)
		}
	}
}
