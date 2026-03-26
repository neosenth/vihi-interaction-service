package service

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"vihi-interaction-service/internal/client"
	"vihi-interaction-service/internal/models"
	"vihi-interaction-service/internal/repository"
	"vihi-interaction-service/pkg/errutil"
	natspkg "vihi-interaction-service/pkg/nats"
)

var usernameMentionRegex = regexp.MustCompile(`(?:^|[^a-zA-Z0-9._])@([a-zA-Z0-9._]{3,30})`)

const maxMentionsPerComment = 10

type MentionResolver interface {
	ResolveMentionedUserIDs(ctx context.Context, usernames []string) ([]uuid.UUID, error)
}

type userSummaryResolver interface {
	BatchGetUserSummaries(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]*models.UserSummary, error)
}

// Config holds service configuration
type Config struct {
	MaxCommentLength  int
	ViewSessionWindow time.Duration
	DefaultPageSize   int
	MaxPageSize       int
	RedisKeyPrefix    string
	LikeRateLimit     int // per user per minute (0 = disabled)
	CommentRateLimit  int // per user per minute (0 = disabled)
}

// DefaultConfig returns default configuration
func DefaultConfig() Config {
	return Config{
		MaxCommentLength:  1000,
		ViewSessionWindow: 30 * time.Minute,
		DefaultPageSize:   20,
		MaxPageSize:       100,
		LikeRateLimit:     100,
		CommentRateLimit:  30,
	}
}

// InteractionService handles all interaction business logic
type InteractionService struct {
	config          Config
	redis           *redis.Client
	natsPublisher   *natspkg.Publisher
	mentionResolver MentionResolver
	videoClient     *client.VideoClient

	likeRepo     *repository.LikeRepository
	commentRepo  *repository.CommentRepository
	shareRepo    *repository.ShareRepository
	bookmarkRepo *repository.BookmarkRepository
	viewRepo     *repository.ViewRepository
	eventRepo    *repository.EventRepository
	reportRepo   *repository.ReportRepository
	statsRepo    *repository.StatsRepository
	flagsRepo    *repository.InteractionFlagsRepository
}

// NewInteractionService creates a new interaction service
func NewInteractionService(
	config Config,
	redis *redis.Client,
	natsPublisher *natspkg.Publisher,
	likeRepo *repository.LikeRepository,
	commentRepo *repository.CommentRepository,
	shareRepo *repository.ShareRepository,
	bookmarkRepo *repository.BookmarkRepository,
	viewRepo *repository.ViewRepository,
	eventRepo *repository.EventRepository,
	reportRepo *repository.ReportRepository,
	statsRepo *repository.StatsRepository,
	flagsRepo *repository.InteractionFlagsRepository,
) *InteractionService {
	return &InteractionService{
		config:        config,
		redis:         redis,
		natsPublisher: natsPublisher,
		likeRepo:      likeRepo,
		commentRepo:   commentRepo,
		shareRepo:     shareRepo,
		bookmarkRepo:  bookmarkRepo,
		viewRepo:      viewRepo,
		eventRepo:     eventRepo,
		reportRepo:    reportRepo,
		statsRepo:     statsRepo,
		flagsRepo:     flagsRepo,
	}
}

func (s *InteractionService) SetMentionResolver(resolver MentionResolver) {
	s.mentionResolver = resolver
}

// SetVideoClient registers InternalVideoService for enriching NATS events with video thumbnails.
func (s *InteractionService) SetVideoClient(c *client.VideoClient) {
	s.videoClient = c
}

// videoThumbnailURLForEvent resolves a public CDN thumbnail URL for notification payloads (best-effort).
func (s *InteractionService) videoThumbnailURLForEvent(ctx context.Context, videoID uuid.UUID) string {
	if s.videoClient == nil {
		return ""
	}
	u, err := s.videoClient.ThumbnailURL(ctx, videoID.String())
	if err != nil {
		slog.Debug("thumbnail lookup for interaction event", "video_id", videoID, "error", err)
		return ""
	}
	return u
}

func (s *InteractionService) resolveActorMetadata(ctx context.Context, userID uuid.UUID) (displayName string, username string, avatarURL string) {
	resolver, ok := s.mentionResolver.(userSummaryResolver)
	if !ok || resolver == nil {
		return "", "", ""
	}
	users, err := resolver.BatchGetUserSummaries(ctx, []uuid.UUID{userID})
	if err != nil {
		return "", "", ""
	}
	summary := users[userID]
	if summary == nil {
		return "", "", ""
	}
	return strings.TrimSpace(summary.DisplayName), strings.TrimSpace(summary.Username), strings.TrimSpace(summary.AvatarURL)
}

// ==================== LIKE OPERATIONS ====================

// LikeVideo likes a video (toggle behavior)
func (s *InteractionService) LikeVideo(ctx context.Context, userID, videoID uuid.UUID) (bool, int64, error) {
	// Check if already liked
	isLiked, err := s.likeRepo.IsVideoLiked(ctx, userID, videoID)
	if err != nil {
		return false, 0, fmt.Errorf("failed to check like status: %w", err)
	}

	var newIsLiked bool
	if isLiked {
		// Unlike
		if err := s.likeRepo.DeleteVideoLike(ctx, userID, videoID); err != nil {
			return false, 0, fmt.Errorf("failed to unlike video: %w", err)
		}
		newIsLiked = false
	} else {
		// Rate limit: new likes only
		if err := s.checkLikeRateLimit(ctx, userID); err != nil {
			return false, 0, err
		}
		// Like
		if _, err := s.likeRepo.CreateVideoLike(ctx, userID, videoID); err != nil {
			return false, 0, fmt.Errorf("failed to like video: %w", err)
		}
		newIsLiked = true
	}

	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetLiked(ctx, userID, videoID, newIsLiked)
	}

	// Get updated count
	count, _ := s.likeRepo.GetVideoLikeCount(ctx, videoID)

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.videoThumbnailURLForEvent(ctx, videoID)
		go func() {
			event := natspkg.LikeEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeLikeCreated,
					UserID:    userID.String(),
					VideoID:   videoID.String(),
				},
				IsLiked:      newIsLiked,
				LikeCount:    count,
				DisplayName:  displayName,
				Username:     username,
				AvatarURL:    avatarURL,
				ThumbnailURL: thumbURL,
			}
			if !newIsLiked {
				event.EventType = natspkg.EventTypeLikeDeleted
			}
			if err := s.natsPublisher.PublishLikeEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish like event", "error", err)
			}
		}()
	}

	return newIsLiked, count, nil
}

// UnlikeVideo explicitly unlikes a video
func (s *InteractionService) UnlikeVideo(ctx context.Context, userID, videoID uuid.UUID) (int64, error) {
	if err := s.likeRepo.DeleteVideoLike(ctx, userID, videoID); err != nil {
		return 0, fmt.Errorf("failed to unlike video: %w", err)
	}
	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetLiked(ctx, userID, videoID, false)
	}

	count, _ := s.likeRepo.GetVideoLikeCount(ctx, videoID)

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.videoThumbnailURLForEvent(ctx, videoID)
		go func() {
			event := natspkg.LikeEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeLikeDeleted,
					UserID:    userID.String(),
					VideoID:   videoID.String(),
				},
				IsLiked:      false,
				LikeCount:    count,
				DisplayName:  displayName,
				Username:     username,
				AvatarURL:    avatarURL,
				ThumbnailURL: thumbURL,
			}
			if err := s.natsPublisher.PublishLikeEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish unlike event", "error", err)
			}
		}()
	}

	return count, nil
}

// IsVideoLiked checks if a user has liked a video
func (s *InteractionService) IsVideoLiked(ctx context.Context, userID, videoID uuid.UUID) (bool, error) {
	return s.likeRepo.IsVideoLiked(ctx, userID, videoID)
}

// GetVideoLikers returns users who liked a video
func (s *InteractionService) GetVideoLikers(ctx context.Context, videoID uuid.UUID, limit, offset int) ([]uuid.UUID, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	return s.likeRepo.GetVideoLikers(ctx, videoID, limit, offset)
}

// GetUserLikes returns videos liked by a user
func (s *InteractionService) GetUserLikes(ctx context.Context, userID uuid.UUID, limit, offset int) ([]models.LikedVideo, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	return s.likeRepo.GetUserLikedVideos(ctx, userID, limit, offset)
}

// ==================== COMMENT OPERATIONS ====================

// CreateComment creates a new comment
func (s *InteractionService) CreateComment(ctx context.Context, userID, videoID uuid.UUID, content string, parentID *uuid.UUID) (*models.Comment, error) {
	if err := s.checkCommentRateLimit(ctx, userID); err != nil {
		return nil, err
	}
	// Validate content
	if err := ValidateCommentContent(content, s.config.MaxCommentLength); err != nil {
		return nil, err
	}

	// Sanitize content
	content = SanitizeCommentContent(content)

	var parentUserID string
	// If this is a reply, verify parent exists
	if parentID != nil {
		parent, err := s.commentRepo.GetByID(ctx, *parentID)
		if err != nil {
			return nil, fmt.Errorf("failed to verify parent comment: %w", err)
		}
		if parent == nil {
			return nil, errutil.ErrCommentNotFound
		}
		parentUserID = parent.UserID.String()
	}

	comment := &models.Comment{
		VideoID:  videoID,
		UserID:   userID,
		ParentID: parentID,
		Content:  content,
	}

	if err := s.commentRepo.Create(ctx, comment); err != nil {
		return nil, fmt.Errorf("failed to create comment: %w", err)
	}
	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetCommented(ctx, userID, videoID, true)
	}

	// Get comment count for event
	count, _ := s.commentRepo.GetVideoCommentCount(ctx, videoID)

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		mentionedUserIDs := s.resolveMentionedUserIDs(ctx, content, userID)
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.videoThumbnailURLForEvent(ctx, videoID)
		go func() {
			event := natspkg.CommentEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeCommentCreated,
					UserID:    userID.String(),
					VideoID:   videoID.String(),
				},
				CommentID:        comment.ID.String(),
				Content:          content,
				CommentCount:     count,
				CountDelta:       1,
				ParentUserID:     parentUserID,
				MentionedUserIDs: mentionedUserIDs,
				DisplayName:      displayName,
				Username:         username,
				AvatarURL:        avatarURL,
				ThumbnailURL:     thumbURL,
			}
			if parentID != nil {
				event.ParentID = parentID.String()
			}
			if err := s.natsPublisher.PublishCommentEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish comment event", "error", err)
			}
			if parentID != nil {
				replyEvent := event
				replyEvent.BaseEvent.EventType = natspkg.EventTypeReplyCreated
				if err := s.natsPublisher.PublishCommentEvent(context.Background(), replyEvent); err != nil {
					slog.Error("Failed to publish reply event", "error", err)
				}
			}
			if len(mentionedUserIDs) > 0 {
				mentionEvent := event
				mentionEvent.BaseEvent.EventType = natspkg.EventTypeMentionCreated
				if err := s.natsPublisher.PublishCommentEvent(context.Background(), mentionEvent); err != nil {
					slog.Error("Failed to publish mention event", "error", err)
				}
			}
		}()
	}

	return comment, nil
}

func extractMentionedUsernames(content string) []string {
	matches := usernameMentionRegex.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(matches))
	usernames := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		username := strings.TrimSpace(m[1])
		if username == "" {
			continue
		}
		key := strings.ToLower(username)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		usernames = append(usernames, username)
		if len(usernames) >= maxMentionsPerComment {
			break
		}
	}
	return usernames
}

func (s *InteractionService) resolveMentionedUserIDs(
	ctx context.Context,
	content string,
	authorID uuid.UUID,
) []string {
	if s.mentionResolver == nil {
		return nil
	}
	usernames := extractMentionedUsernames(content)
	if len(usernames) == 0 {
		return nil
	}
	ids, err := s.mentionResolver.ResolveMentionedUserIDs(ctx, usernames)
	if err != nil || len(ids) == 0 {
		return nil
	}
	result := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil || id == authorID {
			continue
		}
		key := id.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, key)
	}
	return result
}

// UpdateComment updates a comment
func (s *InteractionService) UpdateComment(ctx context.Context, userID, commentID uuid.UUID, content string) (*models.Comment, error) {
	// Get comment
	comment, err := s.commentRepo.GetByID(ctx, commentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get comment: %w", err)
	}
	if comment == nil {
		return nil, errutil.ErrCommentNotFound
	}

	// Verify ownership
	if comment.UserID != userID {
		return nil, errutil.ErrNotOwner
	}

	// Check if deleted
	if comment.IsDeleted {
		return nil, errutil.ErrCommentDeleted
	}

	// Validate content
	if err := ValidateCommentContent(content, s.config.MaxCommentLength); err != nil {
		return nil, err
	}

	// Sanitize and update
	content = SanitizeCommentContent(content)
	if err := s.commentRepo.Update(ctx, commentID, content); err != nil {
		return nil, fmt.Errorf("failed to update comment: %w", err)
	}

	comment.Content = content

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		go func() {
			event := natspkg.CommentEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeCommentUpdated,
					UserID:    userID.String(),
					VideoID:   comment.VideoID.String(),
				},
				CommentID:   commentID.String(),
				DisplayName: displayName,
				Username:    username,
				AvatarURL:   avatarURL,
			}
			if err := s.natsPublisher.PublishCommentEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish comment update event", "error", err)
			}
		}()
	}

	return comment, nil
}

// DeleteComment deletes/tombstones a comment and returns authoritative counters.
func (s *InteractionService) DeleteComment(ctx context.Context, userID, commentID uuid.UUID) (int64, int64, error) {
	// Get comment
	comment, err := s.commentRepo.GetByID(ctx, commentID)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to get comment: %w", err)
	}
	if comment == nil {
		return 0, 0, errutil.ErrCommentNotFound
	}

	// Verify ownership
	if comment.UserID != userID {
		return 0, 0, errutil.ErrNotOwner
	}

	if comment.IsDeleted {
		return 0, 0, errutil.ErrCommentDeleted
	}

	afterCount, countDelta, err := s.commentRepo.DeleteAndReconcileCounts(ctx, commentID, comment.VideoID)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to delete/reconcile comment counts: %w", err)
	}

	// If user has no other non-deleted comments on this video, clear is_commented flag
	if s.flagsRepo != nil {
		hasOther, _ := s.commentRepo.HasUserCommented(ctx, userID, comment.VideoID)
		if !hasOther {
			_ = s.flagsRepo.SetCommented(ctx, userID, comment.VideoID, false)
		}
	}

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		go func() {
			event := natspkg.CommentEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeCommentDeleted,
					UserID:    userID.String(),
					VideoID:   comment.VideoID.String(),
				},
				CommentID:    commentID.String(),
				CommentCount: afterCount,
				CountDelta:   countDelta,
				DisplayName:  displayName,
				Username:     username,
				AvatarURL:    avatarURL,
			}
			if err := s.natsPublisher.PublishCommentEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish comment delete event", "error", err)
			}
		}()
	}

	return afterCount, countDelta, nil
}

// GetVideoComments returns comments for a video
func (s *InteractionService) GetVideoComments(ctx context.Context, videoID uuid.UUID, sortBy string, limit, offset int) ([]*models.Comment, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	sort := models.ValidateCommentSortBy(sortBy)
	return s.commentRepo.GetVideoComments(ctx, videoID, sort, limit, offset)
}

// GetCommentReplies returns replies to a comment
func (s *InteractionService) GetCommentReplies(ctx context.Context, commentID uuid.UUID, limit, offset int) ([]*models.Comment, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	return s.commentRepo.GetCommentReplies(ctx, commentID, limit, offset)
}

// GetVideoCommentCount returns visible comment count (top-level + replies).
func (s *InteractionService) GetVideoCommentCount(ctx context.Context, videoID uuid.UUID) (int64, error) {
	return s.commentRepo.GetVideoCommentCount(ctx, videoID)
}

// LikeComment likes a comment (toggle behavior)
func (s *InteractionService) LikeComment(ctx context.Context, userID, commentID uuid.UUID) (bool, int64, error) {
	// Check if already liked
	isLiked, err := s.likeRepo.IsCommentLiked(ctx, userID, commentID)
	if err != nil {
		return false, 0, fmt.Errorf("failed to check like status: %w", err)
	}

	if isLiked {
		// Unlike
		if err := s.likeRepo.DeleteCommentLike(ctx, userID, commentID); err != nil {
			return false, 0, fmt.Errorf("failed to unlike comment: %w", err)
		}
	} else {
		// Like
		if _, err := s.likeRepo.CreateCommentLike(ctx, userID, commentID); err != nil {
			return false, 0, fmt.Errorf("failed to like comment: %w", err)
		}
	}

	// Get updated count
	count, _ := s.commentRepo.GetCommentLikeCount(ctx, commentID)

	return !isLiked, count, nil
}

// UnlikeComment unlikes a comment
func (s *InteractionService) UnlikeComment(ctx context.Context, userID, commentID uuid.UUID) (int64, error) {
	if err := s.likeRepo.DeleteCommentLike(ctx, userID, commentID); err != nil {
		return 0, fmt.Errorf("failed to unlike comment: %w", err)
	}

	count, _ := s.commentRepo.GetCommentLikeCount(ctx, commentID)
	return count, nil
}

// ==================== SHARE OPERATIONS ====================

// ShareVideo records a share
func (s *InteractionService) ShareVideo(ctx context.Context, userID, videoID uuid.UUID, platform string, recipientUserID *uuid.UUID) (int64, error) {
	// Validate platform
	if err := ValidateSharePlatform(platform); err != nil {
		return 0, err
	}

	share := &models.VideoShare{
		UserID:          userID,
		VideoID:         videoID,
		Platform:        platform,
		RecipientUserID: recipientUserID,
	}

	if err := s.shareRepo.Create(ctx, share); err != nil {
		return 0, fmt.Errorf("failed to create share: %w", err)
	}

	count, _ := s.shareRepo.GetVideoShareCount(ctx, videoID)

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.videoThumbnailURLForEvent(ctx, videoID)
		go func() {
			event := natspkg.ShareEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeShareCreated,
					UserID:    userID.String(),
					VideoID:   videoID.String(),
				},
				Platform:     platform,
				ShareCount:   count,
				DisplayName:  displayName,
				Username:     username,
				AvatarURL:    avatarURL,
				ThumbnailURL: thumbURL,
			}
			if recipientUserID != nil {
				event.RecipientID = recipientUserID.String()
			}
			if err := s.natsPublisher.PublishShareEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish share event", "error", err)
			}
		}()
	}

	return count, nil
}

// GetVideoShares returns share statistics for a video
func (s *InteractionService) GetVideoShares(ctx context.Context, videoID uuid.UUID) (*models.ShareStats, error) {
	return s.shareRepo.GetVideoShareStats(ctx, videoID)
}

// ==================== BOOKMARK OPERATIONS ====================

// BookmarkVideo bookmarks a video (toggle behavior)
func (s *InteractionService) BookmarkVideo(ctx context.Context, userID, videoID uuid.UUID, collectionID *uuid.UUID) (bool, int64, error) {
	// Check if already bookmarked
	isBookmarked, err := s.bookmarkRepo.IsBookmarked(ctx, userID, videoID)
	if err != nil {
		return false, 0, fmt.Errorf("failed to check bookmark status: %w", err)
	}

	var newIsBookmarked bool
	if isBookmarked {
		// Remove bookmark
		if err := s.bookmarkRepo.Delete(ctx, userID, videoID); err != nil {
			return false, 0, fmt.Errorf("failed to remove bookmark: %w", err)
		}
		newIsBookmarked = false
	} else {
		// Add bookmark
		bookmark := &models.Bookmark{
			UserID:       userID,
			VideoID:      videoID,
			CollectionID: collectionID,
		}
		if err := s.bookmarkRepo.Create(ctx, bookmark); err != nil {
			return false, 0, fmt.Errorf("failed to create bookmark: %w", err)
		}
		newIsBookmarked = true
	}

	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetBookmarked(ctx, userID, videoID, newIsBookmarked)
	}
	count, _ := s.bookmarkRepo.GetVideoBookmarkCount(ctx, videoID)

	// Publish bookmark events so downstream projections can stay in sync.
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.videoThumbnailURLForEvent(ctx, videoID)
		go func() {
			event := natspkg.BookmarkEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeBookmarkCreated,
					UserID:    userID.String(),
					VideoID:   videoID.String(),
				},
				IsBookmarked:  newIsBookmarked,
				BookmarkCount: count,
				DisplayName:   displayName,
				Username:      username,
				AvatarURL:     avatarURL,
				ThumbnailURL:  thumbURL,
			}
			if !newIsBookmarked {
				event.EventType = natspkg.EventTypeBookmarkDeleted
			}
			if err := s.natsPublisher.PublishBookmarkEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish bookmark event", "error", err)
			}
		}()
	}

	return newIsBookmarked, count, nil
}

// RemoveBookmark removes a bookmark
func (s *InteractionService) RemoveBookmark(ctx context.Context, userID, videoID uuid.UUID) (int64, error) {
	if err := s.bookmarkRepo.Delete(ctx, userID, videoID); err != nil {
		return 0, fmt.Errorf("failed to remove bookmark: %w", err)
	}
	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetBookmarked(ctx, userID, videoID, false)
	}
	count, _ := s.bookmarkRepo.GetVideoBookmarkCount(ctx, videoID)

	// Keep projection consumers consistent for explicit remove calls.
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.videoThumbnailURLForEvent(ctx, videoID)
		go func() {
			event := natspkg.BookmarkEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeBookmarkDeleted,
					UserID:    userID.String(),
					VideoID:   videoID.String(),
				},
				IsBookmarked:  false,
				BookmarkCount: count,
				DisplayName:   displayName,
				Username:      username,
				AvatarURL:     avatarURL,
				ThumbnailURL:  thumbURL,
			}
			if err := s.natsPublisher.PublishBookmarkEvent(context.Background(), event); err != nil {
				slog.Error("Failed to publish remove bookmark event", "error", err)
			}
		}()
	}

	return count, nil
}

// IsVideoBookmarked checks if a video is bookmarked
func (s *InteractionService) IsVideoBookmarked(ctx context.Context, userID, videoID uuid.UUID) (bool, error) {
	return s.bookmarkRepo.IsBookmarked(ctx, userID, videoID)
}

// GetUserBookmarks returns user's bookmarked videos
func (s *InteractionService) GetUserBookmarks(ctx context.Context, userID uuid.UUID, collectionID *uuid.UUID, limit, offset int) ([]models.BookmarkedVideo, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	return s.bookmarkRepo.GetUserBookmarks(ctx, userID, collectionID, limit, offset)
}

// ==================== REPORT OPERATIONS ====================

// ReportVideo reports a video
func (s *InteractionService) ReportVideo(ctx context.Context, userID, videoID uuid.UUID, reason string, details string) (string, error) {
	if err := ValidateContentReportReason(reason); err != nil {
		return "", err
	}

	details = ValidateReportDetails(details)

	// Check if already reported
	alreadyReported, _ := s.reportRepo.HasUserReported(ctx, userID, string(models.ContentTypeVideo), videoID)
	if alreadyReported {
		return "", errutil.ErrAlreadyReported
	}

	var detailsPtr *string
	if details != "" {
		detailsPtr = &details
	}

	report := &models.Report{
		ReporterUserID: userID,
		ContentType:    string(models.ContentTypeVideo),
		ContentID:      videoID,
		Reason:         reason,
		Details:        detailsPtr,
	}

	if err := s.reportRepo.Create(ctx, report); err != nil {
		return "", fmt.Errorf("failed to create report: %w", err)
	}

	return report.ID.String(), nil
}

// ReportComment reports a comment
func (s *InteractionService) ReportComment(ctx context.Context, userID, commentID uuid.UUID, reason string, details string) (string, error) {
	if err := ValidateContentReportReason(reason); err != nil {
		return "", err
	}

	details = ValidateReportDetails(details)

	// Check if already reported
	alreadyReported, _ := s.reportRepo.HasUserReported(ctx, userID, string(models.ContentTypeComment), commentID)
	if alreadyReported {
		return "", errutil.ErrAlreadyReported
	}

	var detailsPtr *string
	if details != "" {
		detailsPtr = &details
	}

	report := &models.Report{
		ReporterUserID: userID,
		ContentType:    string(models.ContentTypeComment),
		ContentID:      commentID,
		Reason:         reason,
		Details:        detailsPtr,
	}

	if err := s.reportRepo.Create(ctx, report); err != nil {
		return "", fmt.Errorf("failed to create report: %w", err)
	}

	return report.ID.String(), nil
}

// ReportUser reports a user
func (s *InteractionService) ReportUser(ctx context.Context, userID, reportedUserID uuid.UUID, reason string, details string) (string, error) {
	if err := ValidateUserReportReason(reason); err != nil {
		return "", err
	}

	details = ValidateReportDetails(details)

	// Check if already reported
	alreadyReported, _ := s.reportRepo.HasUserReported(ctx, userID, string(models.ContentTypeUser), reportedUserID)
	if alreadyReported {
		return "", errutil.ErrAlreadyReported
	}

	var detailsPtr *string
	if details != "" {
		detailsPtr = &details
	}

	report := &models.Report{
		ReporterUserID: userID,
		ContentType:    string(models.ContentTypeUser),
		ContentID:      reportedUserID,
		Reason:         reason,
		Details:        detailsPtr,
	}

	if err := s.reportRepo.Create(ctx, report); err != nil {
		return "", fmt.Errorf("failed to create report: %w", err)
	}

	return report.ID.String(), nil
}

// ==================== HELPER METHODS ====================

const rateLimitWindow = 60 * time.Second

func (s *InteractionService) checkLikeRateLimit(ctx context.Context, userID uuid.UUID) error {
	if s.config.LikeRateLimit <= 0 {
		return nil
	}
	key := fmt.Sprintf("%s:ratelimit:like:%s", s.config.RedisKeyPrefix, userID.String())
	n, err := s.redis.Incr(ctx, key).Result()
	if err != nil {
		return nil // allow on Redis failure to avoid blocking
	}
	if n == 1 {
		s.redis.Expire(ctx, key, rateLimitWindow)
	}
	if n > int64(s.config.LikeRateLimit) {
		return errutil.ErrRateLimitExceeded
	}
	return nil
}

func (s *InteractionService) checkCommentRateLimit(ctx context.Context, userID uuid.UUID) error {
	if s.config.CommentRateLimit <= 0 {
		return nil
	}
	key := fmt.Sprintf("%s:ratelimit:comment:%s", s.config.RedisKeyPrefix, userID.String())
	n, err := s.redis.Incr(ctx, key).Result()
	if err != nil {
		return nil
	}
	if n == 1 {
		s.redis.Expire(ctx, key, rateLimitWindow)
	}
	if n > int64(s.config.CommentRateLimit) {
		return errutil.ErrRateLimitExceeded
	}
	return nil
}

func (s *InteractionService) normalizePagination(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = s.config.DefaultPageSize
	}
	if limit > s.config.MaxPageSize {
		limit = s.config.MaxPageSize
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
