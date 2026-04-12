-- Rebuild content_events as a Timescale hypertable. This migration is
-- intentionally destructive and requires the timescaledb extension to already
-- be installed by platform bootstrap.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'timescaledb') THEN
        RAISE EXCEPTION 'timescaledb extension is required before running migration 003_content_events_storage';
    END IF;
END $$;

DROP TABLE IF EXISTS content_events CASCADE;

CREATE TABLE content_events (
    id UUID DEFAULT gen_random_uuid(),
    content_id UUID NOT NULL,
    user_id UUID,
    session_id VARCHAR(100) NOT NULL,
    view_id UUID REFERENCES content_views(id) ON DELETE SET NULL,

    event_type VARCHAR(50) NOT NULL,
    playback_position_ms INTEGER,
    client_timestamp TIMESTAMP WITH TIME ZONE NOT NULL,
    server_timestamp TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),

    metadata JSONB,

    PRIMARY KEY (id, server_timestamp)
);

SELECT create_hypertable(
    'content_events',
    'server_timestamp',
    chunk_time_interval => INTERVAL '7 days',
    if_not_exists => TRUE
);

CREATE INDEX idx_content_events_content_id ON content_events(content_id, server_timestamp DESC);
CREATE INDEX idx_content_events_user_id ON content_events(user_id, server_timestamp DESC) WHERE user_id IS NOT NULL;
CREATE INDEX idx_content_events_session ON content_events(session_id, server_timestamp DESC);
CREATE INDEX idx_content_events_type ON content_events(event_type, server_timestamp DESC);
CREATE INDEX idx_content_events_view_id ON content_events(view_id) WHERE view_id IS NOT NULL;
