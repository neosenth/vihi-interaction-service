package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"vihi-interaction-service/internal/models"
	"vihi-interaction-service/pkg/errutil"
	natspkg "vihi-interaction-service/pkg/nats"
)

// View deduplication key format
const viewDedupeKeyFormat = "view:%s:%s" // view:{user_id}:{video_id}

// ==================== VIEW TRACKING ====================

// TrackVideoViewInput holds input for tracking a view
type TrackVideoViewInput struct {
	VideoID         uuid.UUID
	UserID          *uuid.UUID
	SessionID       string
	Source          string
	ReferrerVideoID *uuid.UUID
	DeviceType      string
	AppVersion      string
	CountryCode     string
}

// TrackVideoViewOutput holds output from tracking a view
type TrackVideoViewOutput struct {
	ViewID    uuid.UUID
	IsNewView bool
}

// TrackVideoView tracks a video view session
func (s *InteractionService) TrackVideoView(ctx context.Context, input TrackVideoViewInput) (*TrackVideoViewOutput, error) {
	if input.SessionID == "" {
		return nil, errutil.ErrInvalidSessionID
	}

	// Check for existing view session (deduplication)
	var isNewView bool
	var existingView *models.VideoView

	if input.UserID != nil {
		// Check Redis for recent view (30-min window)
		dedupeKey := fmt.Sprintf(viewDedupeKeyFormat, input.UserID.String(), input.VideoID.String())
		exists, _ := s.redis.Exists(ctx, dedupeKey).Result()

		if exists > 0 {
			// Get existing view from Redis
			viewIDStr, _ := s.redis.Get(ctx, dedupeKey).Result()
			if viewIDStr != "" {
				viewID, err := uuid.Parse(viewIDStr)
				if err == nil {
					existingView, _ = s.viewRepo.GetByID(ctx, viewID)
				}
			}
		}

		if existingView == nil {
			// Also check database for recent views
			existingView, _ = s.viewRepo.GetRecentViewByUserAndVideo(ctx, *input.UserID, input.VideoID, s.config.ViewSessionWindow)
		}
	}

	if existingView != nil {
		// Continue existing session
		isNewView = false
		return &TrackVideoViewOutput{
			ViewID:    existingView.ID,
			IsNewView: false,
		}, nil
	}

	// Create new view
	isNewView = true
	view := &models.VideoView{
		VideoID:         input.VideoID,
		UserID:          input.UserID,
		SessionID:       input.SessionID,
		ReferrerVideoID: input.ReferrerVideoID,
		IsSoundOn:       true, // Default
	}

	if input.Source != "" {
		view.ViewSource = &input.Source
	}
	if input.DeviceType != "" {
		view.DeviceType = &input.DeviceType
	}
	if input.AppVersion != "" {
		view.AppVersion = &input.AppVersion
	}
	if input.CountryCode != "" {
		view.CountryCode = &input.CountryCode
	}

	if err := s.viewRepo.Create(ctx, view); err != nil {
		return nil, fmt.Errorf("failed to create view: %w", err)
	}

	// Store in Redis for deduplication
	if input.UserID != nil {
		dedupeKey := fmt.Sprintf(viewDedupeKeyFormat, input.UserID.String(), input.VideoID.String())
		s.redis.Set(ctx, dedupeKey, view.ID.String(), s.config.ViewSessionWindow)
	}

	// Publish event
	if s.natsPublisher != nil {
		go func() {
			event := natspkg.ViewEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeViewStarted,
					VideoID:   input.VideoID.String(),
				},
				ViewID:    view.ID.String(),
				SessionID: input.SessionID,
				Source:    input.Source,
				IsNewView: isNewView,
			}
			if input.UserID != nil {
				event.UserID = input.UserID.String()
			}
			if input.ReferrerVideoID != nil {
				event.ReferrerVideoID = input.ReferrerVideoID.String()
			}
			if err := s.natsPublisher.PublishViewEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish view event", "error", err)
			}
		}()
	}

	return &TrackVideoViewOutput{
		ViewID:    view.ID,
		IsNewView: isNewView,
	}, nil
}

// UpdateViewProgressInput holds input for updating view progress
type UpdateViewProgressInput struct {
	ViewID          uuid.UUID
	WatchTimeMs     int32
	VideoDurationMs int32
	WatchPercentage float32
	IsSoundOn       bool
	IsFullscreen    bool
}

// UpdateViewProgress updates the watch progress for a view
func (s *InteractionService) UpdateViewProgress(ctx context.Context, input UpdateViewProgressInput) error {
	// Calculate percentage if not provided
	watchPercentage := input.WatchPercentage
	if watchPercentage == 0 && input.VideoDurationMs > 0 {
		watchPercentage = float32(input.WatchTimeMs) / float32(input.VideoDurationMs)
	}

	return s.viewRepo.UpdateProgress(ctx, input.ViewID, input.WatchTimeMs, watchPercentage, input.IsSoundOn, input.IsFullscreen)
}

// CompleteViewSessionInput holds input for completing a view session
type CompleteViewSessionInput struct {
	ViewID            uuid.UUID
	FinalWatchTimeMs  int32
	FinalWatchPercent float32
	ReplayCount       int32
	LoopCount         int32
	ExitReason        string
}

// CompleteViewSession completes a view session
func (s *InteractionService) CompleteViewSession(ctx context.Context, input CompleteViewSessionInput) error {
	// Get view to retrieve video info for event
	view, err := s.viewRepo.GetByID(ctx, input.ViewID)
	if err != nil {
		return fmt.Errorf("failed to get view: %w", err)
	}
	if view == nil {
		return errutil.ErrViewNotFound
	}

	// Complete the view
	if err := s.viewRepo.Complete(ctx, input.ViewID, input.FinalWatchTimeMs, input.FinalWatchPercent, input.ReplayCount, input.LoopCount, input.ExitReason); err != nil {
		return fmt.Errorf("failed to complete view: %w", err)
	}

	// Publish completion event
	if s.natsPublisher != nil {
		go func() {
			event := natspkg.ViewEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeViewCompleted,
					VideoID:   view.VideoID.String(),
				},
				ViewID:          input.ViewID.String(),
				SessionID:       view.SessionID,
				WatchTimeMs:     input.FinalWatchTimeMs,
				WatchPercentage: input.FinalWatchPercent,
				ReplayCount:     input.ReplayCount,
				LoopCount:       input.LoopCount,
				ExitReason:      input.ExitReason,
			}
			if view.UserID != nil {
				event.UserID = view.UserID.String()
			}
			if view.ViewSource != nil {
				event.Source = *view.ViewSource
			}
			if err := s.natsPublisher.PublishViewEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish view completion event", "error", err)
			}
		}()
	}

	return nil
}

// ==================== BEHAVIORAL EVENT TRACKING ====================

// TrackVideoEventInput holds input for tracking a video event
type TrackVideoEventInput struct {
	VideoID         uuid.UUID
	UserID          *uuid.UUID
	SessionID       string
	ViewID          *uuid.UUID
	EventType       string
	VideoPositionMs int32
	ClientTimestamp time.Time
	Metadata        map[string]string
}

// TrackVideoEvent tracks a single video event
func (s *InteractionService) TrackVideoEvent(ctx context.Context, input TrackVideoEventInput) error {
	// Validate event type
	if err := ValidateEventType(input.EventType); err != nil {
		return err
	}

	event := &models.VideoEvent{
		VideoID:         input.VideoID,
		UserID:          input.UserID,
		SessionID:       input.SessionID,
		ViewID:          input.ViewID,
		EventType:       input.EventType,
		ClientTimestamp: input.ClientTimestamp,
	}

	if input.VideoPositionMs > 0 {
		event.VideoPositionMs = &input.VideoPositionMs
	}

	if len(input.Metadata) > 0 {
		event.Metadata = make(models.JSONMap)
		for k, v := range input.Metadata {
			event.Metadata[k] = v
		}
	}

	if err := s.eventRepo.Create(ctx, event); err != nil {
		return fmt.Errorf("failed to create event: %w", err)
	}

	// Publish behavioral event for ML pipeline
	if s.natsPublisher != nil {
		go func() {
			natsEvent := natspkg.BehavioralEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeBehavioral,
					VideoID:   input.VideoID.String(),
				},
				SessionID:       input.SessionID,
				BehaviorType:    input.EventType,
				VideoPositionMs: input.VideoPositionMs,
				Metadata:        input.Metadata,
			}
			if input.UserID != nil {
				natsEvent.UserID = input.UserID.String()
			}
			if input.ViewID != nil {
				natsEvent.ViewID = input.ViewID.String()
			}
			if err := s.natsPublisher.PublishBehavioralEvent(context.Background(), natsEvent); err != nil {
				slog.Error("Failed to publish behavioral event", "error", err)
			}
		}()
	}

	return nil
}

// BatchTrackEventsInput holds input for batch event tracking
type BatchTrackEventsInput struct {
	Events    []TrackVideoEventInput
	SessionID string
}

// BatchTrackEvents tracks multiple events in a batch
func (s *InteractionService) BatchTrackEvents(ctx context.Context, input BatchTrackEventsInput) (int, int, error) {
	if len(input.Events) == 0 {
		return 0, 0, nil
	}

	events := make([]*models.VideoEvent, 0, len(input.Events))
	natsEvents := make([]natspkg.BehavioralEvent, 0, len(input.Events))
	rejected := 0

	for _, e := range input.Events {
		// Validate event type
		if err := ValidateEventType(e.EventType); err != nil {
			rejected++
			continue
		}

		event := &models.VideoEvent{
			VideoID:         e.VideoID,
			UserID:          e.UserID,
			SessionID:       input.SessionID,
			ViewID:          e.ViewID,
			EventType:       e.EventType,
			ClientTimestamp: e.ClientTimestamp,
		}

		if e.VideoPositionMs > 0 {
			event.VideoPositionMs = &e.VideoPositionMs
		}

		if len(e.Metadata) > 0 {
			event.Metadata = make(models.JSONMap)
			for k, v := range e.Metadata {
				event.Metadata[k] = v
			}
		}

		events = append(events, event)

		// Prepare NATS event
		natsEvent := natspkg.BehavioralEvent{
			BaseEvent: natspkg.BaseEvent{
				EventType: natspkg.EventTypeBehavioral,
				VideoID:   e.VideoID.String(),
			},
			SessionID:       input.SessionID,
			BehaviorType:    e.EventType,
			VideoPositionMs: e.VideoPositionMs,
			Metadata:        e.Metadata,
		}
		if e.UserID != nil {
			natsEvent.UserID = e.UserID.String()
		}
		if e.ViewID != nil {
			natsEvent.ViewID = e.ViewID.String()
		}
		natsEvents = append(natsEvents, natsEvent)
	}

	// Batch insert to database
	inserted, err := s.eventRepo.BatchCreate(ctx, events)
	if err != nil {
		return 0, len(input.Events), fmt.Errorf("failed to batch create events: %w", err)
	}

	// Batch publish to NATS
	if s.natsPublisher != nil {
		go func() {
			if err := s.natsPublisher.PublishBehavioralEvents(context.Background(), natsEvents); err != nil {
				slog.Error("Failed to publish batch behavioral events", "error", err)
			}
		}()
	}

	return inserted, rejected, nil
}

// ==================== ANALYTICS ====================

// GetVideoInteractionState returns all interaction states for a video
func (s *InteractionService) GetVideoInteractionState(ctx context.Context, userID, videoID uuid.UUID) (*models.VideoInteractionState, error) {
	state := &models.VideoInteractionState{}
	if s.flagsRepo != nil {
		m, _ := s.flagsRepo.GetBatch(ctx, userID, []uuid.UUID{videoID})
		if st := m[videoID]; st != nil {
			state.IsLiked = st.IsLiked
			state.IsBookmarked = st.IsBookmarked
			state.HasCommented = st.HasCommented
		}
	} else {
		isLiked, _ := s.likeRepo.IsVideoLiked(ctx, userID, videoID)
		state.IsLiked = isLiked
		isBookmarked, _ := s.bookmarkRepo.IsBookmarked(ctx, userID, videoID)
		state.IsBookmarked = isBookmarked
		hasCommented, _ := s.commentRepo.HasUserCommented(ctx, userID, videoID)
		state.HasCommented = hasCommented
	}

	// Get counts
	likeCount, _ := s.likeRepo.GetVideoLikeCount(ctx, videoID)
	state.LikeCount = likeCount

	commentCount, _ := s.commentRepo.GetVideoCommentCount(ctx, videoID)
	state.CommentCount = commentCount

	shareCount, _ := s.shareRepo.GetVideoShareCount(ctx, videoID)
	state.ShareCount = shareCount

	bookmarkCount, _ := s.bookmarkRepo.GetVideoBookmarkCount(ctx, videoID)
	state.BookmarkCount = bookmarkCount

	viewCount, _ := s.viewRepo.GetVideoViewCount(ctx, videoID)
	state.ViewCount = viewCount

	return state, nil
}

// BatchGetVideoInteractionStates returns interaction states for multiple videos (single read from user_video_interaction_flags).
func (s *InteractionService) BatchGetVideoInteractionStates(ctx context.Context, userID uuid.UUID, videoIDs []uuid.UUID) (map[uuid.UUID]*models.VideoInteractionState, error) {
	if len(videoIDs) == 0 {
		return make(map[uuid.UUID]*models.VideoInteractionState), nil
	}
	if s.flagsRepo != nil {
		return s.flagsRepo.GetBatch(ctx, userID, videoIDs)
	}
	// Fallback: no flags table (e.g. before migration)
	result := make(map[uuid.UUID]*models.VideoInteractionState)
	for _, videoID := range videoIDs {
		result[videoID] = &models.VideoInteractionState{}
	}
	return result, nil
}

// GetVideoEngagementStats returns engagement statistics for a video
func (s *InteractionService) GetVideoEngagementStats(ctx context.Context, videoID uuid.UUID) (*models.VideoEngagementStats, error) {
	// Try to get from stats table first
	stats, err := s.statsRepo.GetVideoEngagementStats(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video stats: %w", err)
	}

	if stats != nil {
		return stats, nil
	}

	// Calculate stats on the fly if not cached
	viewStats, _ := s.viewRepo.GetVideoViewStats(ctx, videoID)
	likeCount, _ := s.likeRepo.GetVideoLikeCount(ctx, videoID)
	commentCount, _ := s.commentRepo.GetVideoCommentCount(ctx, videoID)
	shareCount, _ := s.shareRepo.GetVideoShareCount(ctx, videoID)
	bookmarkCount, _ := s.bookmarkRepo.GetVideoBookmarkCount(ctx, videoID)

	stats = &models.VideoEngagementStats{
		VideoID:       videoID,
		LikeCount:     likeCount,
		CommentCount:  commentCount,
		ShareCount:    shareCount,
		BookmarkCount: bookmarkCount,
	}

	if viewStats != nil {
		stats.ViewCount = viewStats.ViewCount
		stats.UniqueViewers = viewStats.UniqueViewers
		stats.TotalWatchTimeMs = viewStats.TotalWatchTimeMs
		stats.AvgWatchPercentage = viewStats.AvgWatchPercentage
		stats.ReplayCount = viewStats.TotalReplays
		stats.SkipCount = viewStats.SkipCount

		if viewStats.ViewCount > 0 {
			stats.CompletionRate = float32(viewStats.CompletionCount) / float32(viewStats.ViewCount)
			stats.EngagementRate = float32(likeCount+commentCount+shareCount) / float32(viewStats.ViewCount)
		}
	}

	return stats, nil
}

// BatchGetVideoEngagementStats returns engagement stats for multiple videos (for discovery).
// Videos not in the stats table are omitted from the map; caller may treat missing as zero counts.
func (s *InteractionService) BatchGetVideoEngagementStats(ctx context.Context, videoIDs []uuid.UUID) (map[uuid.UUID]*models.VideoEngagementStats, error) {
	return s.statsRepo.GetVideoEngagementStatsBatch(ctx, videoIDs)
}

// GetUserEngagementProfile returns the engagement profile for a user
func (s *InteractionService) GetUserEngagementProfile(ctx context.Context, userID uuid.UUID) (*models.UserEngagementProfile, error) {
	return s.statsRepo.GetUserEngagementProfile(ctx, userID)
}
