package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"vihi-interaction-service/internal/models"
)

// ViewRepository handles view database operations
type ViewRepository struct {
	db *sqlx.DB
}

// NewViewRepository creates a new view repository
func NewViewRepository(db *sqlx.DB) *ViewRepository {
	return &ViewRepository{db: db}
}

// Create inserts a new view record
func (r *ViewRepository) Create(ctx context.Context, view *models.VideoView) error {
	if view.ID == uuid.Nil {
		view.ID = uuid.New()
	}
	view.StartedAt = time.Now()

	query := `
		INSERT INTO video_views (
			id, video_id, user_id, session_id, view_source, referrer_video_id,
			watch_time_ms, video_duration_ms, watch_percentage, replay_count, loop_count,
			is_sound_on, is_fullscreen, exit_reason, started_at,
			device_type, app_version, country_code
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18
		)
		ON CONFLICT (user_id, video_id, session_id) WHERE user_id IS NOT NULL
		DO UPDATE SET
			watch_time_ms = GREATEST(video_views.watch_time_ms, EXCLUDED.watch_time_ms),
			watch_percentage = GREATEST(video_views.watch_percentage, EXCLUDED.watch_percentage)
		RETURNING id
	`

	err := r.db.QueryRowContext(ctx, query,
		view.ID, view.VideoID, view.UserID, view.SessionID, view.ViewSource, view.ReferrerVideoID,
		view.WatchTimeMs, view.VideoDurationMs, view.WatchPercentage, view.ReplayCount, view.LoopCount,
		view.IsSoundOn, view.IsFullscreen, view.ExitReason, view.StartedAt,
		view.DeviceType, view.AppVersion, view.CountryCode,
	).Scan(&view.ID)

	if err != nil {
		return fmt.Errorf("failed to create view: %w", err)
	}

	return nil
}

// GetByID retrieves a view by ID
func (r *ViewRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.VideoView, error) {
	query := `
		SELECT id, video_id, user_id, session_id, view_source, referrer_video_id,
		       watch_time_ms, video_duration_ms, watch_percentage, replay_count, loop_count,
		       is_sound_on, is_fullscreen, exit_reason, started_at, completed_at,
		       device_type, app_version, country_code
		FROM video_views WHERE id = $1
	`

	var view models.VideoView
	if err := r.db.GetContext(ctx, &view, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get view: %w", err)
	}

	return &view, nil
}

// GetRecentViewByUserAndVideo checks for a recent view session
func (r *ViewRepository) GetRecentViewByUserAndVideo(ctx context.Context, userID, videoID uuid.UUID, sessionWindow time.Duration) (*models.VideoView, error) {
	query := `
		SELECT id, video_id, user_id, session_id, view_source, referrer_video_id,
		       watch_time_ms, video_duration_ms, watch_percentage, replay_count, loop_count,
		       is_sound_on, is_fullscreen, exit_reason, started_at, completed_at,
		       device_type, app_version, country_code
		FROM video_views 
		WHERE user_id = $1 AND video_id = $2 AND started_at > $3
		ORDER BY started_at DESC
		LIMIT 1
	`

	cutoff := time.Now().Add(-sessionWindow)

	var view models.VideoView
	if err := r.db.GetContext(ctx, &view, query, userID, videoID, cutoff); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get recent view: %w", err)
	}

	return &view, nil
}

// UpdateProgress updates the watch progress for a view
func (r *ViewRepository) UpdateProgress(ctx context.Context, viewID uuid.UUID, watchTimeMs int32, watchPercentage float32, isSoundOn, isFullscreen bool) error {
	query := `
		UPDATE video_views SET
			watch_time_ms = GREATEST(watch_time_ms, $2),
			watch_percentage = GREATEST(watch_percentage, $3),
			is_sound_on = $4,
			is_fullscreen = $5
		WHERE id = $1
	`

	_, err := r.db.ExecContext(ctx, query, viewID, watchTimeMs, watchPercentage, isSoundOn, isFullscreen)
	return err
}

// Complete marks a view session as completed
func (r *ViewRepository) Complete(ctx context.Context, viewID uuid.UUID, watchTimeMs int32, watchPercentage float32, replayCount, loopCount int32, exitReason string) error {
	now := time.Now()
	query := `
		UPDATE video_views SET
			watch_time_ms = $2,
			watch_percentage = $3,
			replay_count = $4,
			loop_count = $5,
			exit_reason = $6,
			completed_at = $7
		WHERE id = $1
	`

	_, err := r.db.ExecContext(ctx, query, viewID, watchTimeMs, watchPercentage, replayCount, loopCount, exitReason, now)
	return err
}

// GetVideoViewCount returns the total view count for a video
func (r *ViewRepository) GetVideoViewCount(ctx context.Context, videoID uuid.UUID) (int64, error) {
	query := `SELECT COUNT(*) FROM video_views WHERE video_id = $1`

	var count int64
	if err := r.db.GetContext(ctx, &count, query, videoID); err != nil {
		return 0, fmt.Errorf("failed to get view count: %w", err)
	}

	return count, nil
}

// GetVideoUniqueViewerCount returns the unique viewer count for a video
func (r *ViewRepository) GetVideoUniqueViewerCount(ctx context.Context, videoID uuid.UUID) (int64, error) {
	query := `SELECT COUNT(DISTINCT user_id) FROM video_views WHERE video_id = $1 AND user_id IS NOT NULL`

	var count int64
	if err := r.db.GetContext(ctx, &count, query, videoID); err != nil {
		return 0, fmt.Errorf("failed to get unique viewer count: %w", err)
	}

	return count, nil
}

// GetVideoViewStats returns aggregate view statistics for a video
func (r *ViewRepository) GetVideoViewStats(ctx context.Context, videoID uuid.UUID) (*VideoViewStats, error) {
	query := `
		SELECT 
			COUNT(*) as view_count,
			COUNT(DISTINCT user_id) FILTER (WHERE user_id IS NOT NULL) as unique_viewers,
			COALESCE(SUM(watch_time_ms), 0) as total_watch_time_ms,
			COALESCE(AVG(watch_percentage), 0) as avg_watch_percentage,
			COUNT(*) FILTER (WHERE watch_percentage >= 0.9) as completion_count,
			COALESCE(SUM(replay_count), 0) as total_replays,
			COUNT(*) FILTER (WHERE watch_time_ms < 2000) as skip_count
		FROM video_views 
		WHERE video_id = $1
	`

	var stats VideoViewStats
	if err := r.db.GetContext(ctx, &stats, query, videoID); err != nil {
		return nil, fmt.Errorf("failed to get view stats: %w", err)
	}

	return &stats, nil
}

// VideoViewStats holds aggregate view statistics
type VideoViewStats struct {
	ViewCount          int64   `db:"view_count"`
	UniqueViewers      int64   `db:"unique_viewers"`
	TotalWatchTimeMs   int64   `db:"total_watch_time_ms"`
	AvgWatchPercentage float32 `db:"avg_watch_percentage"`
	CompletionCount    int64   `db:"completion_count"`
	TotalReplays       int64   `db:"total_replays"`
	SkipCount          int64   `db:"skip_count"`
}

// GetUserViewHistory returns a user's recent view history
func (r *ViewRepository) GetUserViewHistory(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*models.VideoView, error) {
	query := `
		SELECT id, video_id, user_id, session_id, view_source, referrer_video_id,
		       watch_time_ms, video_duration_ms, watch_percentage, replay_count, loop_count,
		       is_sound_on, is_fullscreen, exit_reason, started_at, completed_at,
		       device_type, app_version, country_code
		FROM video_views 
		WHERE user_id = $1
		ORDER BY started_at DESC 
		LIMIT $2 OFFSET $3
	`

	var views []*models.VideoView
	if err := r.db.SelectContext(ctx, &views, query, userID, limit, offset); err != nil {
		return nil, fmt.Errorf("failed to get user view history: %w", err)
	}

	return views, nil
}

