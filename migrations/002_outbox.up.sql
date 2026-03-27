CREATE TABLE IF NOT EXISTS interaction_event_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type VARCHAR(100) NOT NULL,
    content_id UUID NOT NULL,
    user_id UUID,
    aggregate_id UUID,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_interaction_event_log_content_created
    ON interaction_event_log(content_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_interaction_event_log_event_type_created
    ON interaction_event_log(event_type, created_at DESC);

CREATE TABLE IF NOT EXISTS interaction_outbox_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    interaction_event_id UUID NOT NULL REFERENCES interaction_event_log(id) ON DELETE CASCADE,
    subject VARCHAR(255) NOT NULL,
    message_key VARCHAR(255) NOT NULL,
    idempotency_key VARCHAR(255) NOT NULL UNIQUE,
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(32) NOT NULL DEFAULT 'pending',
    attempt_count INTEGER NOT NULL DEFAULT 0,
    available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lease_owner VARCHAR(128),
    lease_expires_at TIMESTAMPTZ,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    dispatched_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_interaction_outbox_pending
    ON interaction_outbox_events(status, available_at, created_at);
