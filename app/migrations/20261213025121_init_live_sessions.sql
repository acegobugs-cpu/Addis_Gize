-- +goose Up
SELECT 'up SQL query';
-- +goose StatementBegin

CREATE TYPE live_session_status AS ENUM ('draft', 'scheduled', 'live', 'ended');

CREATE TABLE IF NOT EXISTS live_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug VARCHAR(255) NOT NULL UNIQUE,
    title VARCHAR(255) NOT NULL,
    summary TEXT,
    category VARCHAR(100),
    stream_url TEXT,

    status live_session_status NOT NULL DEFAULT 'draft',
    version BIGINT NOT NULL DEFAULT 1,

    started_at TIMESTAMP WITH TIME ZONE,
    ended_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_live_sessions_version_positive CHECK (version >= 1),
    CONSTRAINT chk_live_sessions_slug_nonempty CHECK (length(btrim(slug)) > 0),
    CONSTRAINT chk_live_sessions_title_nonempty CHECK (length(btrim(title)) > 0),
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

-- +goose StatementEnd

-- +goose Down
SELECT 'down SQL query';
-- +goose StatementBegin

DROP INDEX IF EXISTS idx_live_sessions_status_created_at;
DROP INDEX IF EXISTS idx_live_sessions_live_started_at;
DROP TABLE IF EXISTS live_sessions;
DROP TYPE IF EXISTS live_session_status;

-- +goose StatementEnd
