-- ============================================================================
-- Interactions Service: Initial Schema Migration
-- ============================================================================
-- This migration creates the complete schema for the Interactions Service
-- Handles all user interactions: likes, comments, shares, bookmarks, views, 
-- and behavioral events
-- ============================================================================

-- ============================================================================
-- LIKES
-- ============================================================================

CREATE TABLE IF NOT EXISTS video_likes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    video_id UUID NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    
    -- Ensure one like per user per video
    CONSTRAINT unique_user_video_like UNIQUE (user_id, video_id)
);

-- Indexes for efficient lookups
CREATE INDEX idx_video_likes_video_id ON video_likes(video_id);
CREATE INDEX idx_video_likes_user_id ON video_likes(user_id);
CREATE INDEX idx_video_likes_created_at ON video_likes(created_at DESC);

-- ============================================================================
-- COMMENTS
-- ============================================================================

CREATE TABLE IF NOT EXISTS comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id UUID NOT NULL,
    user_id UUID NOT NULL,
    parent_id UUID REFERENCES comments(id) ON DELETE CASCADE,
    content TEXT NOT NULL,
    like_count BIGINT DEFAULT 0,
    reply_count BIGINT DEFAULT 0,
    is_pinned BOOLEAN DEFAULT FALSE,
    is_creator_liked BOOLEAN DEFAULT FALSE,
    is_deleted BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    deleted_at TIMESTAMP WITH TIME ZONE
);

-- Indexes for comments
CREATE INDEX idx_comments_video_id ON comments(video_id) WHERE is_deleted = FALSE;
CREATE INDEX idx_comments_user_id ON comments(user_id);
CREATE INDEX idx_comments_parent_id ON comments(parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX idx_comments_video_popular ON comments(video_id, like_count DESC) WHERE is_deleted = FALSE AND parent_id IS NULL;
CREATE INDEX idx_comments_video_newest ON comments(video_id, created_at DESC) WHERE is_deleted = FALSE AND parent_id IS NULL;

-- Comment likes
CREATE TABLE IF NOT EXISTS comment_likes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    comment_id UUID NOT NULL REFERENCES comments(id) ON DELETE CASCADE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    
    CONSTRAINT unique_user_comment_like UNIQUE (user_id, comment_id)
);

CREATE INDEX idx_comment_likes_comment_id ON comment_likes(comment_id);
CREATE INDEX idx_comment_likes_user_id ON comment_likes(user_id);

-- ============================================================================
-- SHARES
-- ============================================================================

CREATE TABLE IF NOT EXISTS video_shares (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    video_id UUID NOT NULL,
    platform VARCHAR(50) NOT NULL,  -- 'internal', 'whatsapp', 'instagram', etc.
    recipient_user_id UUID,         -- For internal shares (DMs)
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_video_shares_video_id ON video_shares(video_id);
CREATE INDEX idx_video_shares_user_id ON video_shares(user_id);
CREATE INDEX idx_video_shares_platform ON video_shares(video_id, platform);
CREATE INDEX idx_video_shares_created_at ON video_shares(created_at DESC);

-- ============================================================================
-- BOOKMARKS
-- ============================================================================

CREATE TABLE IF NOT EXISTS bookmarks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    video_id UUID NOT NULL,
    collection_id UUID,  -- For organizing into collections (future feature)
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    
    CONSTRAINT unique_user_video_bookmark UNIQUE (user_id, video_id)
);

CREATE INDEX idx_bookmarks_user_id ON bookmarks(user_id);
CREATE INDEX idx_bookmarks_video_id ON bookmarks(video_id);
CREATE INDEX idx_bookmarks_user_created ON bookmarks(user_id, created_at DESC);
CREATE INDEX idx_bookmarks_collection ON bookmarks(user_id, collection_id) WHERE collection_id IS NOT NULL;

-- ============================================================================
-- REPORTS
-- ============================================================================

CREATE TABLE IF NOT EXISTS reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reporter_user_id UUID NOT NULL,
    content_type VARCHAR(20) NOT NULL,  -- 'video', 'comment', 'user'
    content_id UUID NOT NULL,
    reason VARCHAR(50) NOT NULL,
    details TEXT,
    status VARCHAR(20) DEFAULT 'pending',  -- 'pending', 'reviewed', 'actioned', 'dismissed'
    reviewed_by UUID,
    reviewed_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_reports_content ON reports(content_type, content_id);
CREATE INDEX idx_reports_status ON reports(status) WHERE status = 'pending';
CREATE INDEX idx_reports_reporter ON reports(reporter_user_id);

-- ============================================================================
-- VIDEO VIEWS
-- ============================================================================

CREATE TABLE IF NOT EXISTS video_views (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id UUID NOT NULL,
    user_id UUID,                    -- Nullable for anonymous views
    session_id VARCHAR(100) NOT NULL,
    view_source VARCHAR(50),         -- 'fyp', 'following', 'profile', 'search', 'hashtag', 'sound'
    referrer_video_id UUID,          -- Previous video in feed
    
    -- Watch metrics
    watch_time_ms INTEGER DEFAULT 0,
    video_duration_ms INTEGER,
    watch_percentage REAL DEFAULT 0,
    replay_count INTEGER DEFAULT 0,
    loop_count INTEGER DEFAULT 0,
    
    -- Context
    is_sound_on BOOLEAN DEFAULT TRUE,
    is_fullscreen BOOLEAN DEFAULT FALSE,
    exit_reason VARCHAR(50),
    
    -- Timestamps
    started_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    completed_at TIMESTAMP WITH TIME ZONE,
    
    -- Device/context info
    device_type VARCHAR(20),         -- 'ios', 'android', 'web'
    app_version VARCHAR(20),
    country_code VARCHAR(5)
);

-- Indexes for video views
CREATE INDEX idx_video_views_video_id ON video_views(video_id);
CREATE INDEX idx_video_views_user_id ON video_views(user_id) WHERE user_id IS NOT NULL;
CREATE INDEX idx_video_views_session ON video_views(session_id);
CREATE INDEX idx_video_views_started_at ON video_views(started_at DESC);
CREATE INDEX idx_video_views_user_video ON video_views(user_id, video_id, started_at DESC) WHERE user_id IS NOT NULL;
CREATE INDEX idx_video_views_source ON video_views(view_source, started_at DESC);

-- Dedupe index for session-based view counting
CREATE UNIQUE INDEX idx_video_views_dedupe ON video_views(user_id, video_id, session_id) WHERE user_id IS NOT NULL;

-- ============================================================================
-- VIDEO EVENTS (Behavioral Tracking)
-- ============================================================================

-- Using partitioning by time for efficient data management
CREATE TABLE IF NOT EXISTS video_events (
    id UUID DEFAULT gen_random_uuid(),
    video_id UUID NOT NULL,
    user_id UUID,
    session_id VARCHAR(100) NOT NULL,
    view_id UUID REFERENCES video_views(id) ON DELETE SET NULL,
    
    event_type VARCHAR(50) NOT NULL,
    video_position_ms INTEGER,
    client_timestamp TIMESTAMP WITH TIME ZONE NOT NULL,
    server_timestamp TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    
    -- Event-specific metadata as JSONB
    metadata JSONB,
    
    PRIMARY KEY (id, server_timestamp)
) PARTITION BY RANGE (server_timestamp);

-- Create partitions for the current month and next few months
-- In production, use pg_partman or a cron job to manage partitions
CREATE TABLE IF NOT EXISTS video_events_2026_01 PARTITION OF video_events
    FOR VALUES FROM ('2026-01-01') TO ('2026-02-01');

CREATE TABLE IF NOT EXISTS video_events_2026_02 PARTITION OF video_events
    FOR VALUES FROM ('2026-02-01') TO ('2026-03-01');

CREATE TABLE IF NOT EXISTS video_events_2026_03 PARTITION OF video_events
    FOR VALUES FROM ('2026-03-01') TO ('2026-04-01');

-- Indexes for video events
CREATE INDEX idx_video_events_video_id ON video_events(video_id, server_timestamp DESC);
CREATE INDEX idx_video_events_user_id ON video_events(user_id, server_timestamp DESC) WHERE user_id IS NOT NULL;
CREATE INDEX idx_video_events_session ON video_events(session_id, server_timestamp DESC);
CREATE INDEX idx_video_events_type ON video_events(event_type, server_timestamp DESC);
CREATE INDEX idx_video_events_view_id ON video_events(view_id) WHERE view_id IS NOT NULL;

-- ============================================================================
-- AGGREGATED STATS TABLES
-- ============================================================================

-- Video engagement stats (updated periodically by background job)
CREATE TABLE IF NOT EXISTS video_engagement_stats (
    video_id UUID PRIMARY KEY,
    view_count BIGINT DEFAULT 0,
    unique_viewers BIGINT DEFAULT 0,
    total_watch_time_ms BIGINT DEFAULT 0,
    avg_watch_percentage REAL DEFAULT 0,
    completion_rate REAL DEFAULT 0,      -- % watched >90%
    replay_count BIGINT DEFAULT 0,
    skip_count BIGINT DEFAULT 0,         -- Views <2s
    like_count BIGINT DEFAULT 0,
    comment_count BIGINT DEFAULT 0,
    share_count BIGINT DEFAULT 0,
    bookmark_count BIGINT DEFAULT 0,
    engagement_rate REAL DEFAULT 0,
    last_calculated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- User engagement profile (updated periodically by background job)
CREATE TABLE IF NOT EXISTS user_engagement_profiles (
    user_id UUID PRIMARY KEY,
    
    -- Aggregated metrics
    total_watch_time_ms BIGINT DEFAULT 0,
    total_videos_watched BIGINT DEFAULT 0,
    total_likes BIGINT DEFAULT 0,
    total_comments BIGINT DEFAULT 0,
    total_shares BIGINT DEFAULT 0,
    total_bookmarks BIGINT DEFAULT 0,
    
    -- Computed rates
    avg_watch_time_seconds REAL DEFAULT 0,
    avg_session_duration_minutes REAL DEFAULT 0,
    avg_videos_per_session INTEGER DEFAULT 0,
    like_rate REAL DEFAULT 0,
    comment_rate REAL DEFAULT 0,
    share_rate REAL DEFAULT 0,
    
    -- Preferences (stored as JSONB for flexibility)
    content_preferences JSONB DEFAULT '[]',
    preferred_hashtags JSONB DEFAULT '[]',
    preferred_sounds JSONB DEFAULT '[]',
    preferred_creators JSONB DEFAULT '[]',
    
    last_calculated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- ============================================================================
-- USER VIDEO INTERACTION FLAGS (for fast BatchGetVideoInteractionStates)
-- ============================================================================
-- Denormalized flags per (user_id, video_id). Kept in sync on like/bookmark/comment.

CREATE TABLE IF NOT EXISTS user_video_interaction_flags (
    user_id UUID NOT NULL,
    video_id UUID NOT NULL,
    is_liked BOOLEAN NOT NULL DEFAULT FALSE,
    is_bookmarked BOOLEAN NOT NULL DEFAULT FALSE,
    is_commented BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    PRIMARY KEY (user_id, video_id)
);

CREATE INDEX idx_user_video_interaction_flags_user_id ON user_video_interaction_flags(user_id);

-- ============================================================================
-- COUNTER CACHE TABLE
-- ============================================================================
-- For real-time counter updates (synced from Redis periodically)

CREATE TABLE IF NOT EXISTS interaction_counters (
    entity_type VARCHAR(20) NOT NULL,  -- 'video', 'comment'
    entity_id UUID NOT NULL,
    counter_type VARCHAR(20) NOT NULL,  -- 'like', 'comment', 'share', 'bookmark', 'view'
    count BIGINT DEFAULT 0,
    last_synced_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    
    PRIMARY KEY (entity_type, entity_id, counter_type)
);

CREATE INDEX idx_interaction_counters_entity ON interaction_counters(entity_type, entity_id);

-- ============================================================================
-- FUNCTIONS
-- ============================================================================

-- Function to update comment reply count
CREATE OR REPLACE FUNCTION update_comment_reply_count()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'INSERT' AND NEW.parent_id IS NOT NULL THEN
        UPDATE comments SET reply_count = reply_count + 1 WHERE id = NEW.parent_id;
    ELSIF TG_OP = 'UPDATE'
          AND OLD.is_deleted = FALSE
          AND NEW.is_deleted = TRUE
          AND NEW.parent_id IS NOT NULL
          AND NOT EXISTS (
              SELECT 1 FROM comments child
              WHERE child.parent_id = NEW.id AND child.is_deleted = FALSE
          ) THEN
        UPDATE comments
        SET reply_count = GREATEST(0, reply_count - 1)
        WHERE id = NEW.parent_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Function to update comment like count
CREATE OR REPLACE FUNCTION update_comment_like_count()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        UPDATE comments SET like_count = like_count + 1 WHERE id = NEW.comment_id;
    ELSIF TG_OP = 'DELETE' THEN
        UPDATE comments SET like_count = like_count - 1 WHERE id = OLD.comment_id;
    END IF;
    RETURN COALESCE(NEW, OLD);
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- TRIGGERS
-- ============================================================================

CREATE TRIGGER trigger_update_comment_reply_count
AFTER INSERT OR UPDATE ON comments
FOR EACH ROW EXECUTE FUNCTION update_comment_reply_count();

CREATE TRIGGER trigger_update_comment_like_count
AFTER INSERT OR DELETE ON comment_likes
FOR EACH ROW EXECUTE FUNCTION update_comment_like_count();
