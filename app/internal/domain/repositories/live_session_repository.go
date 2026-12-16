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

// LiveSessionRepository handles Postgres persistence for localized live sessions.
type LiveSessionRepository struct {
	db *database.Postgres
}

// NewLiveSessionRepository creates a new LiveSessionRepository.
func NewLiveSessionRepository(db *database.Postgres) *LiveSessionRepository {
	return &LiveSessionRepository{db: db}
}

const liveSessionColumns = `
	id, stream_url, status, version, started_at, ended_at, created_at, updated_at
`

type rowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func scanLiveSession(row pgx.Row) (*entities.LiveSession, error) {
	var s entities.LiveSession
	err := row.Scan(
		&s.ID,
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
	s.Translations = make([]*entities.LiveSessionLocale, 0)
	return &s, nil
}

func scanLiveSessionLocale(row pgx.Row) (*entities.LiveSessionLocale, error) {
	var l entities.LiveSessionLocale
	err := row.Scan(
		&l.ID,
		&l.LiveSessionID,
		&l.Locale,
		&l.Title,
		&l.Slug,
		&l.Summary,
		&l.CreatedAt,
		&l.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *LiveSessionRepository) loadTranslations(ctx context.Context, q rowQuerier, sessionID uuid.UUID) ([]*entities.LiveSessionLocale, error) {
	rows, err := q.Query(ctx, `
		SELECT id, live_session_id, locale, title, slug, summary, created_at, updated_at
		FROM live_session_locale
		WHERE live_session_id = $1
		ORDER BY created_at ASC
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query live session translations: %w", err)
	}
	defer rows.Close()

	translations := make([]*entities.LiveSessionLocale, 0)
	for rows.Next() {
		tr, err := scanLiveSessionLocale(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan live session translation: %w", err)
		}
		translations = append(translations, tr)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating live session translations: %w", err)
	}
	return translations, nil
}

func (r *LiveSessionRepository) loadCategories(ctx context.Context, q rowQuerier, sessionID uuid.UUID) ([]entities.Cat, error) {
	rows, err := q.Query(ctx, `
		SELECT c.id, cl.id, cl.locale, cl.name, cl.slug
		FROM live_session_category lsc
		JOIN categories c ON c.id = lsc.category_id
		LEFT JOIN category_locale cl ON cl.category_id = c.id
		WHERE lsc.live_session_id = $1
		ORDER BY c.id, cl.locale
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query live session categories: %w", err)
	}
	defer rows.Close()

	catMap := make(map[uuid.UUID]*entities.Cat)
	var catOrder []uuid.UUID

	for rows.Next() {
		var catID uuid.UUID
		var clID *uuid.UUID
		var locale *entities.Locale
		var name, slug *string

		if err := rows.Scan(&catID, &clID, &locale, &name, &slug); err != nil {
			return nil, fmt.Errorf("failed to scan live session category: %w", err)
		}

		cat, exists := catMap[catID]
		if !exists {
			cat = &entities.Cat{
				ID:           catID,
				Translations: make(map[entities.Locale]entities.CatTranslation),
			}
			catMap[catID] = cat
			catOrder = append(catOrder, catID)
		}

		if clID != nil && locale != nil && name != nil && slug != nil {
			cat.Translations[*locale] = entities.CatTranslation{
				ID:     *clID,
				Locale: *locale,
				Name:   *name,
				Slug:   *slug,
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating live session categories: %w", err)
	}

	categories := make([]entities.Cat, 0, len(catOrder))
	for _, id := range catOrder {
		categories = append(categories, *catMap[id])
	}
	return categories, nil
}

func (r *LiveSessionRepository) hydrateSession(ctx context.Context, q rowQuerier, session *entities.LiveSession) error {
	translations, err := r.loadTranslations(ctx, q, session.ID)
	if err != nil {
		return err
	}
	categories, err := r.loadCategories(ctx, q, session.ID)
	if err != nil {
		return err
	}
	session.Translations = translations
	session.Categories = categories
	return nil
}

// CreateAndStart inserts a live session, its localized translations, and its category relations inside a transaction.
func (r *LiveSessionRepository) CreateAndStart(ctx context.Context, params entities.CreateLiveSessionParams) (*entities.LiveSession, error) {
	if len(params.Translations) == 0 {
		return nil, errors.ErrInvalidInput.W("At least one translation is required", "")
	}
	for _, tr := range params.Translations {
		if !tr.Locale.IsValid() {
			return nil, errors.ErrInvalidInput.W("Invalid locale", string(tr.Locale))
		}
	}

	tx, err := r.db.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	sessionQuery := `
		INSERT INTO live_sessions (stream_url, status, started_at)
		VALUES ($1, 'live', CURRENT_TIMESTAMP)
		RETURNING ` + liveSessionColumns

	session, err := scanLiveSession(tx.QueryRow(ctx, sessionQuery, params.StreamURL))
	if err != nil {
		return nil, fmt.Errorf("failed to create live session: %w", err)
	}

	localeQuery := `
		INSERT INTO live_session_locale (live_session_id, locale, title, slug, summary)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, live_session_id, locale, title, slug, summary, created_at, updated_at
	`
	for _, tr := range params.Translations {
		createdLocale, err := scanLiveSessionLocale(tx.QueryRow(
			ctx,
			localeQuery,
			session.ID,
			tr.Locale,
			tr.Title,
			tr.Slug,
			tr.Summary,
		))
		if err != nil {
			var pgErr *pgconn.PgError
			if stdErrors.As(err, &pgErr) && pgErr.Code == "23505" {
				return nil, errors.ErrConflict.W("Live session slug or locale already exists", pgErr.Detail)
			}
			return nil, fmt.Errorf("failed to create live session translation: %w", err)
		}
		session.Translations = append(session.Translations, createdLocale)
	}

	for _, catID := range params.CategoryIDs {
		_, err := tx.Exec(ctx, `
			INSERT INTO live_session_category (live_session_id, category_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, session.ID, catID)
		if err != nil {
			var pgErr *pgconn.PgError
			if stdErrors.As(err, &pgErr) && pgErr.Code == "23503" {
				return nil, errors.ErrInvalidInput.W("Referenced category does not exist", pgErr.Detail)
			}
			return nil, fmt.Errorf("failed to associate category %s: %w", catID, err)
		}
	}

	if len(params.CategoryIDs) > 0 {
		categories, err := r.loadCategories(ctx, tx, session.ID)
		if err != nil {
			return nil, err
		}
		session.Categories = categories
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

	if err := r.hydrateSession(ctx, tx, session); err != nil {
		return nil, err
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

	for _, s := range sessions {
		if err := r.hydrateSession(ctx, r.db.Pool(), s); err != nil {
			return nil, err
		}
	}

	return sessions, nil
}

// FindByID fetches a live session by ID with all translations and categories.
func (r *LiveSessionRepository) FindByID(ctx context.Context, id uuid.UUID) (*entities.LiveSession, error) {
	query := `SELECT ` + liveSessionColumns + ` FROM live_sessions WHERE id = $1`
	session, err := scanLiveSession(r.db.QueryRow(ctx, query, id))
	if err != nil {
		if stdErrors.Is(err, pgx.ErrNoRows) {
			return nil, errors.ErrResourceNotFound.W("Live session not found", "")
		}
		return nil, fmt.Errorf("failed to find live session by ID: %w", err)
	}
	if err := r.hydrateSession(ctx, r.db.Pool(), session); err != nil {
		return nil, err
	}
	return session, nil
}

// AddLocale inserts a new translation for an existing live session and bumps its version.
func (r *LiveSessionRepository) AddLocale(ctx context.Context, sessionID uuid.UUID, params entities.CreateLiveSessionLocaleParams) (*entities.LiveSession, *entities.LiveSessionLocale, error) {
	if !params.Locale.IsValid() {
		return nil, nil, errors.ErrInvalidInput.W("Invalid locale", string(params.Locale))
	}

	tx, err := r.db.BeginTx(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	session, err := scanLiveSession(tx.QueryRow(ctx, `
		UPDATE live_sessions
		SET version = version + 1,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+liveSessionColumns, sessionID))
	if err != nil {
		if stdErrors.Is(err, pgx.ErrNoRows) {
			return nil, nil, errors.ErrResourceNotFound.W("Live session not found", "")
		}
		return nil, nil, fmt.Errorf("failed to update live session version: %w", err)
	}

	createdLocale, err := scanLiveSessionLocale(tx.QueryRow(ctx, `
		INSERT INTO live_session_locale (live_session_id, locale, title, slug, summary)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, live_session_id, locale, title, slug, summary, created_at, updated_at
	`, sessionID, params.Locale, params.Title, params.Slug, params.Summary))
	if err != nil {
		var pgErr *pgconn.PgError
		if stdErrors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, nil, errors.ErrConflict.W("Live session slug or locale already exists", pgErr.Detail)
		}
		return nil, nil, fmt.Errorf("failed to add live session locale: %w", err)
	}

	if err := r.hydrateSession(ctx, tx, session); err != nil {
		return nil, nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, fmt.Errorf("failed to commit add live session locale: %w", err)
	}

	return session, createdLocale, nil
}

// Update applies partial updates to a live session, its category associations, and/or a translation.
func (r *LiveSessionRepository) Update(ctx context.Context, id uuid.UUID, patch entities.LiveSessionPatch) (*entities.LiveSession, error) {
	tx, err := r.db.BeginTx(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var session *entities.LiveSession
	if patch.StreamURL != nil {
		session, err = scanLiveSession(tx.QueryRow(ctx, `
			UPDATE live_sessions
			SET stream_url = NULLIF(BTRIM($2), ''),
			    version = version + 1,
			    updated_at = CURRENT_TIMESTAMP
			WHERE id = $1
			RETURNING `+liveSessionColumns, id, *patch.StreamURL))
	} else {
		session, err = scanLiveSession(tx.QueryRow(ctx, `
			UPDATE live_sessions
			SET version = version + 1,
			    updated_at = CURRENT_TIMESTAMP
			WHERE id = $1
			RETURNING `+liveSessionColumns, id))
	}
	if err != nil {
		if stdErrors.Is(err, pgx.ErrNoRows) {
			return nil, errors.ErrResourceNotFound.W("Live session not found", "")
		}
		return nil, fmt.Errorf("failed to update live session: %w", err)
	}

	if patch.CategoryIDs != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM live_session_category WHERE live_session_id = $1`, id); err != nil {
			return nil, fmt.Errorf("failed to clear live session categories: %w", err)
		}
		for _, catID := range patch.CategoryIDs {
			if _, err := tx.Exec(ctx, `
				INSERT INTO live_session_category (live_session_id, category_id)
				VALUES ($1, $2)
				ON CONFLICT DO NOTHING
			`, id, catID); err != nil {
				var pgErr *pgconn.PgError
				if stdErrors.As(err, &pgErr) && pgErr.Code == "23503" {
					return nil, errors.ErrInvalidInput.W("Referenced category does not exist", pgErr.Detail)
				}
				return nil, fmt.Errorf("failed to associate category %s: %w", catID, err)
			}
		}
	}

	if patch.Translation != nil {
		tp := patch.Translation
		if tp.Locale != nil && !tp.Locale.IsValid() {
			return nil, errors.ErrInvalidInput.W("Invalid locale", string(*tp.Locale))
		}

		var targetID uuid.UUID
		var lookupErr error
		if tp.ID != nil {
			lookupErr = tx.QueryRow(ctx, `SELECT id FROM live_session_locale WHERE id = $1 AND live_session_id = $2`, *tp.ID, id).Scan(&targetID)
		} else if tp.Locale != nil {
			lookupErr = tx.QueryRow(ctx, `SELECT id FROM live_session_locale WHERE live_session_id = $1 AND locale = $2`, id, *tp.Locale).Scan(&targetID)
		} else {
			return nil, errors.ErrInvalidInput.W("Translation patch requires id or locale", "")
		}

		if stdErrors.Is(lookupErr, pgx.ErrNoRows) {
			if tp.Locale == nil || tp.Title == nil || tp.Slug == nil {
				return nil, errors.ErrInvalidInput.W("New translation requires locale, title, and slug", "")
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO live_session_locale (live_session_id, locale, title, slug, summary)
				VALUES ($1, $2, $3, $4, $5)
			`, id, *tp.Locale, *tp.Title, *tp.Slug, tp.Summary); err != nil {
				var pgErr *pgconn.PgError
				if stdErrors.As(err, &pgErr) && pgErr.Code == "23505" {
					return nil, errors.ErrConflict.W("Live session slug or locale already exists", pgErr.Detail)
				}
				return nil, fmt.Errorf("failed to insert live session translation: %w", err)
			}
		} else if lookupErr != nil {
			return nil, fmt.Errorf("failed to lookup live session translation: %w", lookupErr)
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE live_session_locale
				SET title = COALESCE($2, title),
				    slug = COALESCE($3, slug),
				    summary = COALESCE($4, summary),
				    updated_at = CURRENT_TIMESTAMP
				WHERE id = $1
			`, targetID, tp.Title, tp.Slug, tp.Summary); err != nil {
				var pgErr *pgconn.PgError
				if stdErrors.As(err, &pgErr) && pgErr.Code == "23505" {
					return nil, errors.ErrConflict.W("Live session slug already exists", pgErr.Detail)
				}
				return nil, fmt.Errorf("failed to update live session translation: %w", err)
			}
		}
	}

	if err := r.hydrateSession(ctx, tx, session); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit live session update: %w", err)
	}

	return session, nil
}
