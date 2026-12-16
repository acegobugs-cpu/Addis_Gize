-- +goose Up
-- +goose StatementBegin

CREATE TYPE live_session_status AS ENUM ('draft', 'scheduled', 'live', 'ended');

CREATE TABLE IF NOT EXISTS live_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    stream_url TEXT,

    status live_session_status NOT NULL DEFAULT 'draft',
    version BIGINT NOT NULL DEFAULT 1,

    started_at TIMESTAMP WITH TIME ZONE,
    ended_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_live_sessions_version_positive CHECK (version >= 1),
    CONSTRAINT chk_live_sessions_time_order CHECK (
        ended_at IS NULL OR started_at IS NULL OR ended_at >= started_at
    )
);

-- Fast query for all currently active live sessions (ordered by most recently started)
CREATE INDEX IF NOT EXISTS idx_live_sessions_live_started_at
    ON live_sessions(started_at DESC)
    WHERE status = 'live';

-- General status + recency index for admin/dashboard/archive listings
CREATE INDEX IF NOT EXISTS idx_live_sessions_status_created_at
    ON live_sessions(status, created_at DESC);

CREATE TABLE IF NOT EXISTS live_session_locale (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    live_session_id UUID NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
    locale VARCHAR(10) NOT NULL,
    title VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL,
    summary TEXT,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT uq_live_session_locale_session_locale UNIQUE (live_session_id, locale),
    CONSTRAINT uq_live_session_locale_locale_slug UNIQUE (locale, slug),
    CONSTRAINT chk_live_session_locale_slug_nonempty CHECK (length(btrim(slug)) > 0),
    CONSTRAINT chk_live_session_locale_title_nonempty CHECK (length(btrim(title)) > 0)
);

CREATE INDEX IF NOT EXISTS idx_live_session_locale_session_id
    ON live_session_locale(live_session_id);
CREATE INDEX IF NOT EXISTS idx_live_session_locale_locale
    ON live_session_locale(locale);
CREATE INDEX IF NOT EXISTS idx_live_session_locale_locale_slug
    ON live_session_locale(locale, slug);

CREATE TABLE IF NOT EXISTS live_session_category (
    live_session_id UUID NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    PRIMARY KEY (live_session_id, category_id)
);

CREATE INDEX IF NOT EXISTS idx_live_session_category_session_id
    ON live_session_category(live_session_id);
CREATE INDEX IF NOT EXISTS idx_live_session_category_category_id
    ON live_session_category(category_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS live_session_category;
DROP TABLE IF EXISTS live_session_locale;
DROP INDEX IF EXISTS idx_live_sessions_status_created_at;
DROP INDEX IF EXISTS idx_live_sessions_live_started_at;
DROP TABLE IF EXISTS live_sessions;
DROP TYPE IF EXISTS live_session_status;

-- +goose StatementEnd
