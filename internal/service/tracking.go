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
const viewDedupeKeyFormat = "view:%s:%s" // view:{user_id}:{content_id}

// ==================== VIEW TRACKING ====================

// TrackContentViewInput holds input for tracking a view
type TrackContentViewInput struct {
	ContentID         uuid.UUID
	UserID            *uuid.UUID
	SessionID         string
	Source            string
	ReferrerContentID *uuid.UUID
	DeviceType        string
	AppVersion        string
	CountryCode       string
}

// TrackContentViewOutput holds output from tracking a view
type TrackContentViewOutput struct {
	ViewID    uuid.UUID
	IsNewView bool
}

// TrackContentView tracks a video view session
func (s *InteractionService) TrackContentView(ctx context.Context, input TrackContentViewInput) (*TrackContentViewOutput, error) {
	if input.SessionID == "" {
		return nil, errutil.ErrInvalidSessionID
	}

	// Check for existing view session (deduplication)
	var isNewView bool
	var existingView *models.ContentView

	if input.UserID != nil {
		// Check Redis for recent view (30-min window)
		dedupeKey := fmt.Sprintf(viewDedupeKeyFormat, input.UserID.String(), input.ContentID.String())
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
			existingView, _ = s.viewRepo.GetRecentViewByUserAndContent(ctx, *input.UserID, input.ContentID, s.config.ViewSessionWindow)
		}
	}

	if existingView != nil {
		// Continue existing session
		isNewView = false
		return &TrackContentViewOutput{
			ViewID:    existingView.ID,
			IsNewView: false,
		}, nil
	}

	// Create new view
	isNewView = true
	view := &models.ContentView{
		ContentID:         input.ContentID,
		UserID:            input.UserID,
		SessionID:         input.SessionID,
		ReferrerContentID: input.ReferrerContentID,
		IsSoundOn:         true, // Default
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
		dedupeKey := fmt.Sprintf(viewDedupeKeyFormat, input.UserID.String(), input.ContentID.String())
		s.redis.Set(ctx, dedupeKey, view.ID.String(), s.config.ViewSessionWindow)
	}

	// Publish event
	if s.natsPublisher != nil {
		go func() {
			event := natspkg.ViewEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeViewStarted,
					ContentID: input.ContentID.String(),
				},
				ViewID:    view.ID.String(),
				SessionID: input.SessionID,
				Source:    input.Source,
				IsNewView: isNewView,
			}
			if input.UserID != nil {
				event.UserID = input.UserID.String()
			}
			if input.ReferrerContentID != nil {
				event.ReferrerContentID = input.ReferrerContentID.String()
			}
			if err := s.natsPublisher.PublishViewEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish view event", "error", err)
			}
		}()
	}

	return &TrackContentViewOutput{
		ViewID:    view.ID,
		IsNewView: isNewView,
	}, nil
}

// UpdateViewProgressInput holds input for updating view progress
type UpdateViewProgressInput struct {
	ViewID          uuid.UUID
	WatchTimeMs     int32
	MediaDurationMs int32
	WatchPercentage float32
	IsSoundOn       bool
	IsFullscreen    bool
}

// UpdateViewProgress updates the watch progress for a view
func (s *InteractionService) UpdateViewProgress(ctx context.Context, input UpdateViewProgressInput) error {
	// Calculate percentage if not provided
	watchPercentage := input.WatchPercentage
	if watchPercentage == 0 && input.MediaDurationMs > 0 {
		watchPercentage = float32(input.WatchTimeMs) / float32(input.MediaDurationMs)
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
					ContentID: view.ContentID.String(),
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

// TrackContentEventInput holds input for tracking a video event
type TrackContentEventInput struct {
	ContentID          uuid.UUID
	UserID             *uuid.UUID
	SessionID          string
	ViewID             *uuid.UUID
	EventType          string
	PlaybackPositionMs int32
	ClientTimestamp    time.Time
	Metadata           map[string]string
}

// TrackContentEvent tracks a single video event
func (s *InteractionService) TrackContentEvent(ctx context.Context, input TrackContentEventInput) error {
	// Validate event type
	if err := ValidateEventType(input.EventType); err != nil {
		return err
	}

	event := &models.ContentEvent{
		ContentID:       input.ContentID,
		UserID:          input.UserID,
		SessionID:       input.SessionID,
		ViewID:          input.ViewID,
		EventType:       input.EventType,
		ClientTimestamp: input.ClientTimestamp,
	}

	if input.PlaybackPositionMs > 0 {
		event.PlaybackPositionMs = &input.PlaybackPositionMs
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
					ContentID: input.ContentID.String(),
				},
				SessionID:          input.SessionID,
				BehaviorType:       input.EventType,
				PlaybackPositionMs: input.PlaybackPositionMs,
				Metadata:           input.Metadata,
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
	Events    []TrackContentEventInput
	SessionID string
}

// BatchTrackEvents tracks multiple events in a batch
func (s *InteractionService) BatchTrackEvents(ctx context.Context, input BatchTrackEventsInput) (int, int, error) {
	if len(input.Events) == 0 {
		return 0, 0, nil
	}

	events := make([]*models.ContentEvent, 0, len(input.Events))
	natsEvents := make([]natspkg.BehavioralEvent, 0, len(input.Events))
	rejected := 0

	for _, e := range input.Events {
		// Validate event type
		if err := ValidateEventType(e.EventType); err != nil {
			rejected++
			continue
		}

		event := &models.ContentEvent{
			ContentID:       e.ContentID,
			UserID:          e.UserID,
			SessionID:       input.SessionID,
			ViewID:          e.ViewID,
			EventType:       e.EventType,
			ClientTimestamp: e.ClientTimestamp,
		}

		if e.PlaybackPositionMs > 0 {
			event.PlaybackPositionMs = &e.PlaybackPositionMs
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
				ContentID: e.ContentID.String(),
			},
			SessionID:          input.SessionID,
			BehaviorType:       e.EventType,
			PlaybackPositionMs: e.PlaybackPositionMs,
			Metadata:           e.Metadata,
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

// GetContentInteractionState returns all interaction states for a video
func (s *InteractionService) GetContentInteractionState(ctx context.Context, userID, contentID uuid.UUID) (*models.ContentInteractionState, error) {
	state := &models.ContentInteractionState{}
	if s.flagsRepo != nil {
		m, _ := s.flagsRepo.GetBatch(ctx, userID, []uuid.UUID{contentID})
		if st := m[contentID]; st != nil {
			state.IsLiked = st.IsLiked
			state.IsBookmarked = st.IsBookmarked
			state.HasCommented = st.HasCommented
		}
	} else {
		isLiked, _ := s.likeRepo.IsContentLiked(ctx, userID, contentID)
		state.IsLiked = isLiked
		isBookmarked, _ := s.bookmarkRepo.IsBookmarked(ctx, userID, contentID)
		state.IsBookmarked = isBookmarked
		hasCommented, _ := s.commentRepo.HasUserCommented(ctx, userID, contentID)
		state.HasCommented = hasCommented
	}

	// Get counts
	likeCount, _ := s.likeRepo.GetContentLikeCount(ctx, contentID)
	state.LikeCount = likeCount

	commentCount, _ := s.commentRepo.GetContentCommentCount(ctx, contentID)
	state.CommentCount = commentCount

	shareCount, _ := s.shareRepo.GetContentShareCount(ctx, contentID)
	state.ShareCount = shareCount

	bookmarkCount, _ := s.bookmarkRepo.GetContentBookmarkCount(ctx, contentID)
	state.BookmarkCount = bookmarkCount

	viewCount, _ := s.viewRepo.GetContentViewCount(ctx, contentID)
	state.ViewCount = viewCount

	return state, nil
}

// BatchGetContentInteractionStates returns interaction states for multiple videos (single read from user_content_interaction_flags).
func (s *InteractionService) BatchGetContentInteractionStates(ctx context.Context, userID uuid.UUID, contentIDs []uuid.UUID) (map[uuid.UUID]*models.ContentInteractionState, error) {
	if len(contentIDs) == 0 {
		return make(map[uuid.UUID]*models.ContentInteractionState), nil
	}
	if s.flagsRepo != nil {
		return s.flagsRepo.GetBatch(ctx, userID, contentIDs)
	}
	// Fallback: no flags table (e.g. before migration)
	result := make(map[uuid.UUID]*models.ContentInteractionState)
	for _, contentID := range contentIDs {
		result[contentID] = &models.ContentInteractionState{}
	}
	return result, nil
}

// GetContentEngagementStats returns engagement statistics for a video
func (s *InteractionService) GetContentEngagementStats(ctx context.Context, contentID uuid.UUID) (*models.ContentEngagementStats, error) {
	// Try to get from stats table first
	stats, err := s.statsRepo.GetContentEngagementStats(ctx, contentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get video stats: %w", err)
	}

	if stats != nil {
		return stats, nil
	}

	// Calculate stats on the fly if not cached
	viewStats, _ := s.viewRepo.GetContentViewStats(ctx, contentID)
	likeCount, _ := s.likeRepo.GetContentLikeCount(ctx, contentID)
	commentCount, _ := s.commentRepo.GetContentCommentCount(ctx, contentID)
	shareCount, _ := s.shareRepo.GetContentShareCount(ctx, contentID)
	bookmarkCount, _ := s.bookmarkRepo.GetContentBookmarkCount(ctx, contentID)

	stats = &models.ContentEngagementStats{
		ContentID:     contentID,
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

// BatchGetContentEngagementStats returns engagement stats for multiple videos (for discovery).
// Videos not in the stats table are omitted from the map; caller may treat missing as zero counts.
func (s *InteractionService) BatchGetContentEngagementStats(ctx context.Context, contentIDs []uuid.UUID) (map[uuid.UUID]*models.ContentEngagementStats, error) {
	return s.statsRepo.GetContentEngagementStatsBatch(ctx, contentIDs)
}

// GetUserEngagementProfile returns the engagement profile for a user
func (s *InteractionService) GetUserEngagementProfile(ctx context.Context, userID uuid.UUID) (*models.UserEngagementProfile, error) {
	return s.statsRepo.GetUserEngagementProfile(ctx, userID)
}
