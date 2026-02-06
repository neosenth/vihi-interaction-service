package models

import (
	"time"

	"github.com/google/uuid"
)

// Bookmark represents a saved/bookmarked video
type Bookmark struct {
	ID           uuid.UUID  `db:"id"`
	UserID       uuid.UUID  `db:"user_id"`
	VideoID      uuid.UUID  `db:"video_id"`
	CollectionID *uuid.UUID `db:"collection_id"`
	CreatedAt    time.Time  `db:"created_at"`
}

// BookmarkedVideo represents a video that a user has bookmarked
type BookmarkedVideo struct {
	VideoID      uuid.UUID  `db:"video_id"`
	CollectionID *uuid.UUID `db:"collection_id"`
	BookmarkedAt time.Time  `db:"created_at"`
}

// BookmarkCollection represents a user's collection for organizing bookmarks
type BookmarkCollection struct {
	ID        uuid.UUID `db:"id"`
	UserID    uuid.UUID `db:"user_id"`
	Name      string    `db:"name"`
	Count     int64     `db:"count"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

