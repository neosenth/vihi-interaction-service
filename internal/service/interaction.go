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

type blockStatusResolver interface {
	GetBlockedUserIDs(ctx context.Context, requesterID uuid.UUID, targetIDs []uuid.UUID) (map[uuid.UUID]bool, error)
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
	contentClient   *client.ContentClient
	blockResolver   blockStatusResolver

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

func (s *InteractionService) SetBlockResolver(resolver blockStatusResolver) {
	s.blockResolver = resolver
}

// SetContentClient registers InternalContentService for enriching NATS events with canonical thumbnails.
func (s *InteractionService) SetContentClient(c *client.ContentClient) {
	s.contentClient = c
}

// contentThumbnailURLForEvent resolves a canonical hero thumbnail URL for notification payloads (best-effort).
func (s *InteractionService) contentThumbnailURLForEvent(ctx context.Context, contentID uuid.UUID) string {
	if s.contentClient == nil {
		return ""
	}
	u, err := s.contentClient.ThumbnailURL(ctx, contentID.String())
	if err != nil {
		slog.Debug("content thumbnail lookup for interaction event", "content_id", contentID, "error", err)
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

func (s *InteractionService) resolveContentCreatorID(ctx context.Context, contentID uuid.UUID) (uuid.UUID, error) {
	if contentID == uuid.Nil || s.contentClient == nil {
		return uuid.Nil, nil
	}
	items, err := s.contentClient.BatchGetContentsByIDs(ctx, []string{contentID.String()})
	if err != nil {
		return uuid.Nil, fmt.Errorf("load content creator: %w", err)
	}
	item := items[contentID.String()]
	if item == nil || strings.TrimSpace(item.GetCreatorId()) == "" {
		return uuid.Nil, errutil.ErrVideoNotFound
	}
	creatorID, err := uuid.Parse(strings.TrimSpace(item.GetCreatorId()))
	if err != nil {
		return uuid.Nil, errutil.ErrVideoNotFound
	}
	return creatorID, nil
}

func (s *InteractionService) ensureUsersNotBlocked(ctx context.Context, requesterID uuid.UUID, targetIDs ...uuid.UUID) error {
	if requesterID == uuid.Nil || s.blockResolver == nil || len(targetIDs) == 0 {
		return nil
	}
	blockedMap, err := s.blockResolver.GetBlockedUserIDs(ctx, requesterID, targetIDs)
	if err != nil {
		return fmt.Errorf("resolve block status: %w", err)
	}
	for _, targetID := range targetIDs {
		if targetID == uuid.Nil || targetID == requesterID {
			continue
		}
		if blockedMap[targetID] {
			return fmt.Errorf("%w: blocked user relationship", errutil.ErrForbidden)
		}
	}
	return nil
}

func (s *InteractionService) ensureContentInteractionAllowed(ctx context.Context, requesterID, contentID uuid.UUID) error {
	creatorID, err := s.resolveContentCreatorID(ctx, contentID)
	if err != nil {
		return err
	}
	return s.ensureUsersNotBlocked(ctx, requesterID, creatorID)
}

// ==================== LIKE OPERATIONS ====================

// LikeVideo likes a video (toggle behavior)
func (s *InteractionService) LikeVideo(ctx context.Context, userID, contentID uuid.UUID) (bool, int64, error) {
	// Check if already liked
	isLiked, err := s.likeRepo.IsContentLiked(ctx, userID, contentID)
	if err != nil {
		return false, 0, fmt.Errorf("failed to check like status: %w", err)
	}

	var newIsLiked bool
	if isLiked {
		// Unlike
		if err := s.likeRepo.DeleteContentLike(ctx, userID, contentID); err != nil {
			return false, 0, fmt.Errorf("failed to unlike video: %w", err)
		}
		newIsLiked = false
	} else {
		if err := s.ensureContentInteractionAllowed(ctx, userID, contentID); err != nil {
			return false, 0, err
		}
		// Rate limit: new likes only
		if err := s.checkLikeRateLimit(ctx, userID); err != nil {
			return false, 0, err
		}
		// Like
		if _, err := s.likeRepo.CreateContentLike(ctx, userID, contentID); err != nil {
			return false, 0, fmt.Errorf("failed to like video: %w", err)
		}
		newIsLiked = true
	}

	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetLiked(ctx, userID, contentID, newIsLiked)
	}

	// Get updated count
	count, _ := s.likeRepo.GetContentLikeCount(ctx, contentID)

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.contentThumbnailURLForEvent(ctx, contentID)
		go func() {
			event := natspkg.LikeEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeLikeCreated,
					UserID:    userID.String(),
					ContentID: contentID.String(),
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
func (s *InteractionService) UnlikeVideo(ctx context.Context, userID, contentID uuid.UUID) (int64, error) {
	if err := s.likeRepo.DeleteContentLike(ctx, userID, contentID); err != nil {
		return 0, fmt.Errorf("failed to unlike video: %w", err)
	}
	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetLiked(ctx, userID, contentID, false)
	}

	count, _ := s.likeRepo.GetContentLikeCount(ctx, contentID)

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.contentThumbnailURLForEvent(ctx, contentID)
		go func() {
			event := natspkg.LikeEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeLikeDeleted,
					UserID:    userID.String(),
					ContentID: contentID.String(),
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

// IsContentLiked checks if a user has liked a video
func (s *InteractionService) IsContentLiked(ctx context.Context, userID, contentID uuid.UUID) (bool, error) {
	return s.likeRepo.IsContentLiked(ctx, userID, contentID)
}

// GetContentLikers returns users who liked a video
func (s *InteractionService) GetContentLikers(ctx context.Context, contentID uuid.UUID, limit, offset int) ([]uuid.UUID, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	return s.likeRepo.GetContentLikers(ctx, contentID, limit, offset)
}

// GetUserLikes returns videos liked by a user
func (s *InteractionService) GetUserLikes(ctx context.Context, userID uuid.UUID, limit, offset int) ([]models.LikedContent, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	return s.likeRepo.GetUserLikedContents(ctx, userID, limit, offset)
}

// ==================== COMMENT OPERATIONS ====================

// CreateComment creates a new comment
func (s *InteractionService) CreateComment(ctx context.Context, userID, contentID uuid.UUID, content string, parentID *uuid.UUID) (*models.Comment, error) {
	if err := s.ensureContentInteractionAllowed(ctx, userID, contentID); err != nil {
		return nil, err
	}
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
		if err := s.ensureUsersNotBlocked(ctx, userID, parent.UserID); err != nil {
			return nil, err
		}
		parentUserID = parent.UserID.String()
	}

	comment := &models.Comment{
		ContentID: contentID,
		UserID:    userID,
		ParentID:  parentID,
		Content:   content,
	}

	if err := s.commentRepo.Create(ctx, comment); err != nil {
		return nil, fmt.Errorf("failed to create comment: %w", err)
	}
	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetCommented(ctx, userID, contentID, true)
	}

	// Get comment count for event
	count, _ := s.commentRepo.GetContentCommentCount(ctx, contentID)

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		mentionedUserIDs := s.resolveMentionedUserIDs(ctx, content, userID)
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.contentThumbnailURLForEvent(ctx, contentID)
		go func() {
			event := natspkg.CommentEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeCommentCreated,
					UserID:    userID.String(),
					ContentID: contentID.String(),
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
					ContentID: comment.ContentID.String(),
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

	afterCount, countDelta, err := s.commentRepo.DeleteAndReconcileCounts(ctx, commentID, comment.ContentID)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to delete/reconcile comment counts: %w", err)
	}

	// If user has no other non-deleted comments on this video, clear is_commented flag
	if s.flagsRepo != nil {
		hasOther, _ := s.commentRepo.HasUserCommented(ctx, userID, comment.ContentID)
		if !hasOther {
			_ = s.flagsRepo.SetCommented(ctx, userID, comment.ContentID, false)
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
					ContentID: comment.ContentID.String(),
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

// GetContentComments returns comments for a content item.
func (s *InteractionService) GetContentComments(ctx context.Context, contentID uuid.UUID, sortBy string, limit, offset int) ([]*models.Comment, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	sort := models.ValidateCommentSortBy(sortBy)
	return s.commentRepo.GetContentComments(ctx, contentID, sort, limit, offset)
}

// GetCommentReplies returns replies to a comment
func (s *InteractionService) GetCommentReplies(ctx context.Context, commentID uuid.UUID, limit, offset int) ([]*models.Comment, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	return s.commentRepo.GetCommentReplies(ctx, commentID, limit, offset)
}

// GetContentCommentCount returns visible comment count (top-level + replies).
func (s *InteractionService) GetContentCommentCount(ctx context.Context, contentID uuid.UUID) (int64, error) {
	return s.commentRepo.GetContentCommentCount(ctx, contentID)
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
		comment, err := s.commentRepo.GetByID(ctx, commentID)
		if err != nil {
			return false, 0, fmt.Errorf("failed to load comment: %w", err)
		}
		if comment == nil {
			return false, 0, errutil.ErrCommentNotFound
		}
		if err := s.ensureContentInteractionAllowed(ctx, userID, comment.ContentID); err != nil {
			return false, 0, err
		}
		if err := s.ensureUsersNotBlocked(ctx, userID, comment.UserID); err != nil {
			return false, 0, err
		}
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
func (s *InteractionService) ShareVideo(ctx context.Context, userID, contentID uuid.UUID, platform string, recipientUserID *uuid.UUID) (int64, error) {
	// Validate platform
	if err := ValidateSharePlatform(platform); err != nil {
		return 0, err
	}
	if err := s.ensureContentInteractionAllowed(ctx, userID, contentID); err != nil {
		return 0, err
	}
	if recipientUserID != nil {
		if err := s.ensureUsersNotBlocked(ctx, userID, *recipientUserID); err != nil {
			return 0, err
		}
	}

	share := &models.ContentShare{
		UserID:          userID,
		ContentID:       contentID,
		Platform:        platform,
		RecipientUserID: recipientUserID,
	}

	if err := s.shareRepo.Create(ctx, share); err != nil {
		return 0, fmt.Errorf("failed to create share: %w", err)
	}

	count, _ := s.shareRepo.GetContentShareCount(ctx, contentID)

	// Publish event (if NATS is configured)
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.contentThumbnailURLForEvent(ctx, contentID)
		go func() {
			event := natspkg.ShareEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeShareCreated,
					UserID:    userID.String(),
					ContentID: contentID.String(),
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

// GetContentShares returns share statistics for a video
func (s *InteractionService) GetContentShares(ctx context.Context, contentID uuid.UUID) (*models.ShareStats, error) {
	return s.shareRepo.GetContentShareStats(ctx, contentID)
}

// ==================== BOOKMARK OPERATIONS ====================

// BookmarkVideo bookmarks a video (toggle behavior)
func (s *InteractionService) BookmarkVideo(ctx context.Context, userID, contentID uuid.UUID, collectionID *uuid.UUID) (bool, int64, error) {
	// Check if already bookmarked
	isBookmarked, err := s.bookmarkRepo.IsBookmarked(ctx, userID, contentID)
	if err != nil {
		return false, 0, fmt.Errorf("failed to check bookmark status: %w", err)
	}

	var newIsBookmarked bool
	if isBookmarked {
		// Remove bookmark
		if err := s.bookmarkRepo.Delete(ctx, userID, contentID); err != nil {
			return false, 0, fmt.Errorf("failed to remove bookmark: %w", err)
		}
		newIsBookmarked = false
	} else {
		if err := s.ensureContentInteractionAllowed(ctx, userID, contentID); err != nil {
			return false, 0, err
		}
		// Add bookmark
		bookmark := &models.Bookmark{
			UserID:       userID,
			ContentID:    contentID,
			CollectionID: collectionID,
		}
		if err := s.bookmarkRepo.Create(ctx, bookmark); err != nil {
			return false, 0, fmt.Errorf("failed to create bookmark: %w", err)
		}
		newIsBookmarked = true
	}

	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetBookmarked(ctx, userID, contentID, newIsBookmarked)
	}
	count, _ := s.bookmarkRepo.GetContentBookmarkCount(ctx, contentID)

	// Publish bookmark events so downstream projections can stay in sync.
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.contentThumbnailURLForEvent(ctx, contentID)
		go func() {
			event := natspkg.BookmarkEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeBookmarkCreated,
					UserID:    userID.String(),
					ContentID: contentID.String(),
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
func (s *InteractionService) RemoveBookmark(ctx context.Context, userID, contentID uuid.UUID) (int64, error) {
	if err := s.bookmarkRepo.Delete(ctx, userID, contentID); err != nil {
		return 0, fmt.Errorf("failed to remove bookmark: %w", err)
	}
	if s.flagsRepo != nil {
		_ = s.flagsRepo.SetBookmarked(ctx, userID, contentID, false)
	}
	count, _ := s.bookmarkRepo.GetContentBookmarkCount(ctx, contentID)

	// Keep projection consumers consistent for explicit remove calls.
	if s.natsPublisher != nil {
		displayName, username, avatarURL := s.resolveActorMetadata(ctx, userID)
		thumbURL := s.contentThumbnailURLForEvent(ctx, contentID)
		go func() {
			event := natspkg.BookmarkEvent{
				BaseEvent: natspkg.BaseEvent{
					EventType: natspkg.EventTypeBookmarkDeleted,
					UserID:    userID.String(),
					ContentID: contentID.String(),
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

// IsContentBookmarked checks if a content item is bookmarked.
func (s *InteractionService) IsContentBookmarked(ctx context.Context, userID, contentID uuid.UUID) (bool, error) {
	return s.bookmarkRepo.IsBookmarked(ctx, userID, contentID)
}

// GetUserBookmarks returns a user's bookmarked content items.
func (s *InteractionService) GetUserBookmarks(ctx context.Context, userID uuid.UUID, collectionID *uuid.UUID, limit, offset int) ([]models.BookmarkedContent, int64, error) {
	limit, offset = s.normalizePagination(limit, offset)
	return s.bookmarkRepo.GetUserBookmarks(ctx, userID, collectionID, limit, offset)
}

// ==================== REPORT OPERATIONS ====================

// ReportVideo reports a video
func (s *InteractionService) ReportVideo(ctx context.Context, userID, contentID uuid.UUID, reason string, details string) (string, error) {
	if err := ValidateContentReportReason(reason); err != nil {
		return "", err
	}

	details = ValidateReportDetails(details)

	// Check if already reported
	alreadyReported, _ := s.reportRepo.HasUserReported(ctx, userID, string(models.ContentTypeVideo), contentID)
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
		ContentID:      contentID,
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
