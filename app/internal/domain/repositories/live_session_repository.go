package repositories

import (
	"context"
	stdErrors "errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"app/internal/domain/entities"
	"app/internal/infra/database"
	"app/internal/pkg/errors"
)

// LiveSessionRepository handles Postgres persistence for live sessions.
type LiveSessionRepository struct {
	db *database.Postgres
}

// NewLiveSessionRepository creates a new LiveSessionRepository.
func NewLiveSessionRepository(db *database.Postgres) *LiveSessionRepository {
	return &LiveSessionRepository{db: db}
}

const liveSessionColumns = `
	id, slug, title, summary, category, stream_url,
	status, version, started_at, ended_at, created_at, updated_at
`

func scanLiveSession(row pgx.Row) (*entities.LiveSession, error) {
	var s entities.LiveSession
	err := row.Scan(
		&s.ID,
		&s.Slug,
		&s.Title,
		&s.Summary,
		&s.Category,
		&s.StreamURL,
		&s.Status,
		&s.Version,
		&s.StartedAt,
		&s.EndedAt,
		&s.CreatedAt,
		&s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// CreateAndStart inserts a new live session with status = 'live' inside a transaction.
func (r *LiveSessionRepository) CreateAndStart(ctx context.Context, params entities.CreateLiveSessionParams) (*entities.LiveSession, error) {
	tx, err := r.db.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		INSERT INTO live_sessions (slug, title, summary, category, stream_url, status, started_at)
		VALUES ($1, $2, $3, $4, $5, 'live', CURRENT_TIMESTAMP)
		RETURNING ` + liveSessionColumns

	session, err := scanLiveSession(tx.QueryRow(
		ctx,
		query,
		params.Slug,
		params.Title,
		params.Summary,
		params.Category,
		params.StreamURL,
	))
	if err != nil {
		var pgErr *pgconn.PgError
		if stdErrors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, errors.ErrConflict.W("Live session slug already exists", pgErr.Detail)
		}
		return nil, fmt.Errorf("failed to create live session: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit live session creation: %w", err)
	}

	return session, nil
}

// EndSession transitions a live session to 'ended' inside a transaction.
func (r *LiveSessionRepository) EndSession(ctx context.Context, id uuid.UUID) (*entities.LiveSession, error) {
	tx, err := r.db.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
		UPDATE live_sessions
		SET status = 'ended',
		    ended_at = CURRENT_TIMESTAMP,
		    updated_at = CURRENT_TIMESTAMP,
		    version = version + 1
		WHERE id = $1 AND status <> 'ended'
		RETURNING ` + liveSessionColumns

	session, err := scanLiveSession(tx.QueryRow(ctx, query, id))
	if err != nil {
		if stdErrors.Is(err, pgx.ErrNoRows) {
			var currentStatus entities.LiveSessionStatus
			checkErr := tx.QueryRow(ctx, `SELECT status FROM live_sessions WHERE id = $1`, id).Scan(&currentStatus)
			if stdErrors.Is(checkErr, pgx.ErrNoRows) {
				return nil, errors.ErrResourceNotFound.W("Live session not found", "")
			}
			if checkErr != nil {
				return nil, fmt.Errorf("failed to check live session status: %w", checkErr)
			}
			return nil, errors.ErrConflict.W("Live session has already ended", "")
		}
		return nil, fmt.Errorf("failed to end live session: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit live session end: %w", err)
	}

	return session, nil
}

// ListLive returns all currently active live sessions ordered by started_at DESC.
func (r *LiveSessionRepository) ListLive(ctx context.Context) ([]*entities.LiveSession, error) {
	query := `
		SELECT ` + liveSessionColumns + `
		FROM live_sessions
		WHERE status = 'live'
		ORDER BY started_at DESC
	`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list live sessions: %w", err)
	}
	defer rows.Close()

	sessions := make([]*entities.LiveSession, 0)
	for rows.Next() {
		s, err := scanLiveSession(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan live session: %w", err)
		}
		sessions = append(sessions, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating live sessions: %w", err)
	}

	return sessions, nil
}
