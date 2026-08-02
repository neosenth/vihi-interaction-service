-- Guest-funnel analytics: anonymous pre-signup funnel events plus the
-- device->account stitch written at signup for conversion attribution.

-- guest_funnel_events is a plain Postgres table (mirrors content_events):
-- append-only, time-ordered on server_timestamp, PK is (id, server_timestamp).
CREATE TABLE IF NOT EXISTS guest_funnel_events (
    id UUID DEFAULT gen_random_uuid(),
    device_id TEXT NOT NULL,            -- client install id (non-authoritative)
    event_name TEXT NOT NULL,           -- guest_enter, guest_view_catalog, ...
    session_id TEXT,                    -- client-generated session window
    properties JSONB,                   -- free-form context (category_id, provider_id, ...)
    client_timestamp TIMESTAMP WITH TIME ZONE, -- client-supplied occurred_at
    server_timestamp TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    PRIMARY KEY (id, server_timestamp)
);

-- Standalone time index: carries the [from, to) window scans in
-- FunnelRepository.GetGuestFunnel.
CREATE INDEX IF NOT EXISTS idx_guest_funnel_events_server_timestamp
    ON guest_funnel_events(server_timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_guest_funnel_events_device
    ON guest_funnel_events(device_id, server_timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_guest_funnel_events_name
    ON guest_funnel_events(event_name, server_timestamp DESC);

-- device_account_links is a plain table: one row per device that converted to an
-- account. First conversion wins (ON CONFLICT DO NOTHING in the writer), so
-- linked_at marks when the device first became an account.
CREATE TABLE IF NOT EXISTS device_account_links (
    device_id TEXT PRIMARY KEY,
    user_id UUID NOT NULL,
    linked_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_device_account_links_user
    ON device_account_links(user_id);
CREATE INDEX IF NOT EXISTS idx_device_account_links_linked_at
    ON device_account_links(linked_at DESC);
