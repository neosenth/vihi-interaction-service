package models

import (
	"time"

	"github.com/google/uuid"
)

// VideoLike represents a user's like on a video
type VideoLike struct {
	ID        uuid.UUID `db:"id"`
	UserID    uuid.UUID `db:"user_id"`
	VideoID   uuid.UUID `db:"video_id"`
	CreatedAt time.Time `db:"created_at"`
}

// CommentLike represents a user's like on a comment
type CommentLike struct {
	ID        uuid.UUID `db:"id"`
	UserID    uuid.UUID `db:"user_id"`
	CommentID uuid.UUID `db:"comment_id"`
	CreatedAt time.Time `db:"created_at"`
}

// LikedVideo represents a video that a user has liked
type LikedVideo struct {
	VideoID uuid.UUID `db:"video_id"`
	LikedAt time.Time `db:"created_at"`
}

