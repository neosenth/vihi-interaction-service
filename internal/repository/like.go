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

// LikeRepository handles like database operations
type LikeRepository struct {
	db *sqlx.DB
}

// NewLikeRepository creates a new like repository
func NewLikeRepository(db *sqlx.DB) *LikeRepository {
	return &LikeRepository{db: db}
}

// CreateVideoLike creates a new video like
func (r *LikeRepository) CreateVideoLike(ctx context.Context, userID, videoID uuid.UUID) (*models.VideoLike, error) {
	like := &models.VideoLike{
		ID:        uuid.New(),
		UserID:    userID,
		VideoID:   videoID,
		CreatedAt: time.Now(),
	}

	query := `
		INSERT INTO video_likes (id, user_id, video_id, created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, video_id) DO NOTHING
		RETURNING id, created_at
	`

	err := r.db.QueryRowContext(ctx, query, like.ID, like.UserID, like.VideoID, like.CreatedAt).
		Scan(&like.ID, &like.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Already liked - return existing
			return r.GetVideoLike(ctx, userID, videoID)
		}
		return nil, fmt.Errorf("failed to create like: %w", err)
	}

	return like, nil
}

// DeleteVideoLike removes a video like
func (r *LikeRepository) DeleteVideoLike(ctx context.Context, userID, videoID uuid.UUID) error {
	query := `DELETE FROM video_likes WHERE user_id = $1 AND video_id = $2`
	_, err := r.db.ExecContext(ctx, query, userID, videoID)
	return err
}

// GetVideoLike retrieves a specific like
func (r *LikeRepository) GetVideoLike(ctx context.Context, userID, videoID uuid.UUID) (*models.VideoLike, error) {
	query := `SELECT id, user_id, video_id, created_at FROM video_likes WHERE user_id = $1 AND video_id = $2`

	var like models.VideoLike
	if err := r.db.GetContext(ctx, &like, query, userID, videoID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get like: %w", err)
	}

	return &like, nil
}

// IsVideoLiked checks if a user has liked a video
func (r *LikeRepository) IsVideoLiked(ctx context.Context, userID, videoID uuid.UUID) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM video_likes WHERE user_id = $1 AND video_id = $2)`

	var exists bool
	if err := r.db.GetContext(ctx, &exists, query, userID, videoID); err != nil {
		return false, fmt.Errorf("failed to check like: %w", err)
	}

	return exists, nil
}

// GetVideoLikeCount returns the like count for a video
func (r *LikeRepository) GetVideoLikeCount(ctx context.Context, videoID uuid.UUID) (int64, error) {
	query := `SELECT COUNT(*) FROM video_likes WHERE video_id = $1`

	var count int64
	if err := r.db.GetContext(ctx, &count, query, videoID); err != nil {
		return 0, fmt.Errorf("failed to get like count: %w", err)
	}

	return count, nil
}

// GetVideoLikers returns users who liked a video with pagination
func (r *LikeRepository) GetVideoLikers(ctx context.Context, videoID uuid.UUID, limit, offset int) ([]uuid.UUID, int64, error) {
	// Get total count
	countQuery := `SELECT COUNT(*) FROM video_likes WHERE video_id = $1`
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, videoID); err != nil {
		return nil, 0, fmt.Errorf("failed to count likers: %w", err)
	}

	// Get user IDs
	query := `
		SELECT user_id FROM video_likes 
		WHERE video_id = $1 
		ORDER BY created_at DESC 
		LIMIT $2 OFFSET $3
	`

	var userIDs []uuid.UUID
	if err := r.db.SelectContext(ctx, &userIDs, query, videoID, limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to get likers: %w", err)
	}

	return userIDs, total, nil
}

// GetUserLikedVideos returns videos liked by a user with pagination
func (r *LikeRepository) GetUserLikedVideos(ctx context.Context, userID uuid.UUID, limit, offset int) ([]models.LikedVideo, int64, error) {
	// Get total count
	countQuery := `SELECT COUNT(*) FROM video_likes WHERE user_id = $1`
	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, userID); err != nil {
		return nil, 0, fmt.Errorf("failed to count liked videos: %w", err)
	}

	// Get liked videos
	query := `
		SELECT video_id, created_at FROM video_likes 
		WHERE user_id = $1 
		ORDER BY created_at DESC 
		LIMIT $2 OFFSET $3
	`

	var videos []models.LikedVideo
	if err := r.db.SelectContext(ctx, &videos, query, userID, limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to get liked videos: %w", err)
	}

	return videos, total, nil
}

// BatchCheckVideoLikes checks if a user has liked multiple videos
func (r *LikeRepository) BatchCheckVideoLikes(ctx context.Context, userID uuid.UUID, videoIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	if len(videoIDs) == 0 {
		return make(map[uuid.UUID]bool), nil
	}

	query, args, err := sqlx.In(`
		SELECT video_id FROM video_likes 
		WHERE user_id = ? AND video_id IN (?)
	`, userID, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	query = r.db.Rebind(query)

	var likedVideoIDs []uuid.UUID
	if err := r.db.SelectContext(ctx, &likedVideoIDs, query, args...); err != nil {
		return nil, fmt.Errorf("failed to batch check likes: %w", err)
	}

	result := make(map[uuid.UUID]bool)
	for _, id := range videoIDs {
		result[id] = false
	}
	for _, id := range likedVideoIDs {
		result[id] = true
	}

	return result, nil
}

// CreateCommentLike creates a new comment like
func (r *LikeRepository) CreateCommentLike(ctx context.Context, userID, commentID uuid.UUID) (*models.CommentLike, error) {
	like := &models.CommentLike{
		ID:        uuid.New(),
		UserID:    userID,
		CommentID: commentID,
		CreatedAt: time.Now(),
	}

	query := `
		INSERT INTO comment_likes (id, user_id, comment_id, created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, comment_id) DO NOTHING
	`

	_, err := r.db.ExecContext(ctx, query, like.ID, like.UserID, like.CommentID, like.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create comment like: %w", err)
	}

	return like, nil
}

// DeleteCommentLike removes a comment like
func (r *LikeRepository) DeleteCommentLike(ctx context.Context, userID, commentID uuid.UUID) error {
	query := `DELETE FROM comment_likes WHERE user_id = $1 AND comment_id = $2`
	_, err := r.db.ExecContext(ctx, query, userID, commentID)
	return err
}

// IsCommentLiked checks if a user has liked a comment
func (r *LikeRepository) IsCommentLiked(ctx context.Context, userID, commentID uuid.UUID) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM comment_likes WHERE user_id = $1 AND comment_id = $2)`

	var exists bool
	if err := r.db.GetContext(ctx, &exists, query, userID, commentID); err != nil {
		return false, fmt.Errorf("failed to check comment like: %w", err)
	}

	return exists, nil
}

// BatchCheckCommentLikes checks if a user has liked multiple comments
func (r *LikeRepository) BatchCheckCommentLikes(ctx context.Context, userID uuid.UUID, commentIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	if len(commentIDs) == 0 {
		return make(map[uuid.UUID]bool), nil
	}

	query, args, err := sqlx.In(`
		SELECT comment_id FROM comment_likes 
		WHERE user_id = ? AND comment_id IN (?)
	`, userID, commentIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to build query: %w", err)
	}

	query = r.db.Rebind(query)

	var likedCommentIDs []uuid.UUID
	if err := r.db.SelectContext(ctx, &likedCommentIDs, query, args...); err != nil {
		return nil, fmt.Errorf("failed to batch check comment likes: %w", err)
	}

	result := make(map[uuid.UUID]bool)
	for _, id := range commentIDs {
		result[id] = false
	}
	for _, id := range likedCommentIDs {
		result[id] = true
	}

	return result, nil
}

