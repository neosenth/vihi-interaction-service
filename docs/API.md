# Vihi Interactions Service - API Documentation

**Service:** `vihi-interaction-service`
**Base URL:** `http://localhost:8003`
**Protocol:** Connect-RPC (gRPC-compatible)
**Version:** v1

---

## Table of Contents

1. [Overview](#overview)
2. [Authentication](#authentication)
3. [Common Types](#common-types)
4. [Like APIs](#like-apis)
5. [Comment APIs](#comment-apis)
6. [Share APIs](#share-apis)
7. [Bookmark APIs](#bookmark-apis)
8. [Report APIs](#report-apis)
9. [View Tracking APIs](#view-tracking-apis)
10. [Event Tracking APIs](#event-tracking-apis)
11. [Analytics APIs](#analytics-apis)
12. [Error Codes](#error-codes)

---

## Overview

The Interactions Service handles all user interactions with videos including:
- **Explicit interactions**: Likes, comments, shares, bookmarks, reports
- **Implicit tracking**: View sessions, watch time, behavioral events
- **Analytics**: Engagement stats, user profiles for ML recommendations

**Total APIs:** 29 endpoints

---

## Authentication

Most endpoints require authentication via JWT token passed in the `Authorization` header:

```bash
Authorization: Bearer <your-jwt-token>
```

The auth middleware extracts `user_id` from the token and makes it available to handlers.

**Public endpoints** (no auth required):
- `GetContentLikes`
- `GetContentComments`
- `GetCommentReplies`
- `GetContentShares`
- `GetContentEngagementStats`

---

## Common Types

### PaginationRequest
```json
{
  "page": 1,
  "page_size": 20
}
```

### PaginationResponse
```json
{
  "total_items": 1234,
  "page": 1,
  "page_size": 20,
  "total_pages": 62,
  "has_next": true,
  "has_previous": false
}
```

### UserSummary
```json
{
  "id": "uuid",
  "username": "john_doe",
  "display_name": "John Doe",
  "avatar_url": "https://...",
  "is_verified": false
}
```

---

## Like APIs

### 1. LikeVideo

**POST** `/ixns.v1.InteractionsService/LikeVideo`

Like a video with toggle behavior - if already liked, it will unlike.

**Auth:** Required
**Handler:** `handler/ixns.go:49`

**Request:**
```json
{
  "video_id": "123e4567-e89b-12d3-a456-426614174000"
}
```

**Response:**
```json
{
  "is_liked": true,
  "like_count": 1234
}
```

**Fields:**
- `is_liked` (bool): New like state after toggle
- `like_count` (int64): Updated total likes

**Business Logic:**
- Toggle: liked → unliked, unliked → liked
- Publishes to NATS subject `ixns.likes`
- Unique constraint prevents duplicate likes

---

### 2. UnlikeVideo

**POST** `/ixns.v1.InteractionsService/UnlikeVideo`

Explicitly remove a like from a video.

**Auth:** Required
**Handler:** `handler/ixns.go:74`

**Request:**
```json
{
  "video_id": "123e4567-e89b-12d3-a456-426614174000"
}
```

**Response:**
```json
{
  "success": true,
  "like_count": 1233
}
```

**Business Logic:**
- Idempotent - no error if like doesn't exist
- Publishes unlike event to NATS

---

### 3. IsVideoLiked

**POST** `/ixns.v1.InteractionsService/IsVideoLiked`

Check if the authenticated user has liked a video.

**Auth:** Required
**Handler:** `handler/ixns.go:99`

**Request:**
```json
{
  "video_id": "123e4567-e89b-12d3-a456-426614174000"
}
```

**Response:**
```json
{
  "is_liked": true
}
```

---

### 4. GetContentLikes

**POST** `/ixns.v1.InteractionsService/GetContentLikes`

Get a paginated list of users who liked a video.

**Auth:** Optional
**Handler:** `handler/ixns.go:123`

**Request:**
```json
{
  "video_id": "123e4567-e89b-12d3-a456-426614174000",
  "pagination": {
    "page": 1,
    "page_size": 20
  }
}
```

**Response:**
```json
{
  "users": [
    {
      "id": "user-uuid",
      "username": "john_doe",
      "display_name": "John Doe",
      "avatar_url": "https://...",
      "is_verified": false
    }
  ],
  "total_count": 1234,
  "pagination": {
    "total_items": 1234,
    "page": 1,
    "page_size": 20,
    "total_pages": 62,
    "has_next": true,
    "has_previous": false
  }
}
```

**Notes:**
- Returns users in reverse chronological order
- Default page size: 20, max: 100

---

### 5. GetUserLikes

**POST** `/ixns.v1.InteractionsService/GetUserLikes`

Get videos that a user has liked.

**Auth:** Optional (can query any user)
**Handler:** `handler/ixns.go:152`

**Request:**
```json
{
  "user_id": "optional-uuid",  // defaults to authenticated user
  "pagination": {
    "page": 1,
    "page_size": 20
  }
}
```

**Response:**
```json
{
  "videos": [
    {
      "video_id": "video-uuid",
      "liked_at": 1704067200
    }
  ],
  "pagination": { /* ... */ }
}
```

---

## Comment APIs

### 6. CreateComment

**POST** `/ixns.v1.InteractionsService/CreateComment`

Create a new comment or reply on a video.

**Auth:** Required
**Handler:** `handler/ixns.go:194`

**Request:**
```json
{
  "video_id": "123e4567-e89b-12d3-a456-426614174000",
  "content": "Great video!",
  "parent_id": "optional-comment-uuid"  // for replies
}
```

**Response:**
```json
{
  "comment": {
    "id": "comment-uuid",
    "video_id": "video-uuid",
    "user_id": "user-uuid",
    "parent_id": null,
    "content": "Great video!",
    "like_count": 0,
    "reply_count": 0,
    "is_liked": false,
    "is_pinned": false,
    "is_creator_liked": false,
    "created_at": 1704067200,
    "updated_at": 1704067200,
    "user": {
      "id": "user-uuid",
      "username": "john_doe",
      "display_name": "John Doe",
      "avatar_url": "https://...",
      "is_verified": false
    }
  }
}
```

**Validation:**
- Max length: 1000 characters (configurable)
- Content is trimmed and sanitized
- Parent comment must exist if `parent_id` is provided

**Business Logic:**
- Supports nested replies (parent_id)
- Updates parent's `reply_count` via database trigger
- Publishes to NATS subject `ixns.comments`

---

### 7. UpdateComment

**POST** `/ixns.v1.InteractionsService/UpdateComment`

Update an existing comment (ownership verified).

**Auth:** Required
**Handler:** `handler/ixns.go:227`

**Request:**
```json
{
  "comment_id": "comment-uuid",
  "content": "Updated content"
}
```

**Response:**
```json
{
  "comment": { /* Comment object */ }
}
```

**Business Logic:**
- Only comment owner can update
- Cannot update deleted comments
- Content validation and sanitization applied

**Errors:**
- `NOT_FOUND`: Comment doesn't exist
- `PERMISSION_DENIED`: User doesn't own comment
- `FAILED_PRECONDITION`: Comment is deleted

---

### 8. DeleteComment

**POST** `/ixns.v1.InteractionsService/DeleteComment`

Delete a comment (soft delete).

**Auth:** Required
**Handler:** `handler/ixns.go:251`

**Request:**
```json
{
  "comment_id": "comment-uuid"
}
```

**Response:**
```json
{
  "success": true
}
```

**Business Logic:**
- Soft delete - sets `is_deleted = true`
- Only owner can delete
- Updates parent's `reply_count` if it's a reply
- Publishes delete event to NATS

---

### 9. GetContentComments

**POST** `/ixns.v1.InteractionsService/GetContentComments`

Get paginated comments for a video.

**Auth:** Optional
**Handler:** `handler/ixns.go:274`

**Request:**
```json
{
  "video_id": "video-uuid",
  "sort_by": "popular",  // "popular", "newest", "oldest"
  "pagination": {
    "page": 1,
    "page_size": 20
  }
}
```

**Response:**
```json
{
  "comments": [
    {
      "id": "comment-uuid",
      "video_id": "video-uuid",
      "user_id": "user-uuid",
      "content": "Great video!",
      "like_count": 42,
      "reply_count": 5,
      "is_liked": false,
      "is_pinned": false,
      "is_creator_liked": false,
      "created_at": 1704067200,
      "updated_at": 1704067200,
      "user": { /* UserSummary */ }
    }
  ],
  "total_count": 156,
  "pagination": { /* ... */ }
}
```

**Sort Options:**
- `popular`: Sorted by like_count DESC
- `newest`: Sorted by created_at DESC (default)
- `oldest`: Sorted by created_at ASC

**Notes:**
- Only returns top-level comments (parent_id IS NULL)
- Excludes deleted comments

---

### 10. GetCommentReplies

**POST** `/ixns.v1.InteractionsService/GetCommentReplies`

Get paginated replies to a comment.

**Auth:** Optional
**Handler:** `handler/ixns.go:302`

**Request:**
```json
{
  "comment_id": "comment-uuid",
  "pagination": {
    "page": 1,
    "page_size": 20
  }
}
```

**Response:**
```json
{
  "replies": [
    { /* Comment objects */ }
  ],
  "total_count": 5,
  "pagination": { /* ... */ }
}
```

**Notes:**
- Returns comments where `parent_id = comment_id`
- Sorted by created_at ASC (oldest first)

---

### 11. LikeComment

**POST** `/ixns.v1.InteractionsService/LikeComment`

Like a comment with toggle behavior.

**Auth:** Required
**Handler:** `handler/ixns.go:330`

**Request:**
```json
{
  "comment_id": "comment-uuid"
}
```

**Response:**
```json
{
  "is_liked": true,
  "like_count": 43
}
```

**Business Logic:**
- Toggle: liked → unliked, unliked → liked
- Updates `comments.like_count` via trigger

---

### 12. UnlikeComment

**POST** `/ixns.v1.InteractionsService/UnlikeComment`

Remove a like from a comment.

**Auth:** Required
**Handler:** `handler/ixns.go:355`

**Request:**
```json
{
  "comment_id": "comment-uuid"
}
```

**Response:**
```json
{
  "success": true,
  "like_count": 42
}
```

---

## Share APIs

### 13. ShareVideo

**POST** `/ixns.v1.InteractionsService/ShareVideo`

Record a video share event.

**Auth:** Required
**Handler:** `handler/ixns.go:382`

**Request:**
```json
{
  "video_id": "video-uuid",
  "platform": "SHARE_PLATFORM_WHATSAPP",
  "recipient_user_id": "optional-user-uuid"  // for internal shares
}
```

**Platforms:**
- `SHARE_PLATFORM_INTERNAL` - Within app (DM)
- `SHARE_PLATFORM_COPY_LINK` - Copied link
- `SHARE_PLATFORM_WHATSAPP`
- `SHARE_PLATFORM_INSTAGRAM`
- `SHARE_PLATFORM_TWITTER`
- `SHARE_PLATFORM_FACEBOOK`
- `SHARE_PLATFORM_TELEGRAM`
- `SHARE_PLATFORM_SNAPCHAT`
- `SHARE_PLATFORM_SMS`
- `SHARE_PLATFORM_EMAIL`

**Response:**
```json
{
  "success": true,
  "share_count": 89,
  "share_url": "https://vihi.app/v/video-uuid"
}
```

**Business Logic:**
- Tracks share count per platform
- Publishes to NATS subject `ixns.shares`
- Generates shareable URL

---

### 14. GetContentShares

**POST** `/ixns.v1.InteractionsService/GetContentShares`

Get share statistics for a video.

**Auth:** Optional
**Handler:** `handler/ixns.go:421`

**Request:**
```json
{
  "video_id": "video-uuid"
}
```

**Response:**
```json
{
  "total_shares": 89,
  "platform_breakdown": {
    "whatsapp": 45,
    "instagram": 20,
    "copy_link": 15,
    "twitter": 9
  }
}
```

---

## Bookmark APIs

### 15. BookmarkVideo

**POST** `/ixns.v1.InteractionsService/BookmarkVideo`

Bookmark a video with toggle behavior.

**Auth:** Required
**Handler:** `handler/ixns.go:443`

**Request:**
```json
{
  "video_id": "video-uuid",
  "collection_id": "optional-collection-uuid"  // future feature
}
```

**Response:**
```json
{
  "is_bookmarked": true,
  "bookmark_count": 234
}
```

**Business Logic:**
- Toggle: bookmarked → unbookmarked, unbookmarked → bookmarked
- Supports collections for organizing bookmarks (future)

---

### 16. RemoveBookmark

**POST** `/ixns.v1.InteractionsService/RemoveBookmark`

Remove a bookmark from a video.

**Auth:** Required
**Handler:** `handler/ixns.go:476`

**Request:**
```json
{
  "video_id": "video-uuid"
}
```

**Response:**
```json
{
  "success": true,
  "bookmark_count": 233
}
```

---

### 17. IsContentBookmarked

**POST** `/ixns.v1.InteractionsService/IsContentBookmarked`

Check if user has bookmarked a video.

**Auth:** Required
**Handler:** `handler/ixns.go:501`

**Request:**
```json
{
  "video_id": "video-uuid"
}
```

**Response:**
```json
{
  "is_bookmarked": true
}
```

---

### 18. GetUserBookmarks

**POST** `/ixns.v1.InteractionsService/GetUserBookmarks`

Get user's bookmarked content items.

**Auth:** Required
**Handler:** `handler/ixns.go:525`

**Request:**
```json
{
  "collection_id": "optional-uuid",
  "pagination": {
    "page": 1,
    "page_size": 20
  }
}
```

**Response:**
```json
{
  "videos": [
    {
      "video_id": "video-uuid",
      "bookmarked_at": 1704067200,
      "collection_id": "collection-uuid"
    }
  ],
  "pagination": { /* ... */ }
}
```

**Notes:**
- Filter by collection_id if provided
- Returns in reverse chronological order

---

## Report APIs

### 19. ReportVideo

**POST** `/ixns.v1.InteractionsService/ReportVideo`

Report a video for policy violations.

**Auth:** Required
**Handler:** `handler/ixns.go:569`

**Request:**
```json
{
  "video_id": "video-uuid",
  "reason": "CONTENT_REPORT_REASON_FAKE_OR_MISLEADING",
  "details": "Optional additional details (max 500 chars)"
}
```

**Report Reasons:**
- `CONTENT_REPORT_REASON_FAKE_OR_MISLEADING`
- `CONTENT_REPORT_REASON_SCAM_OR_FRAUD_ATTEMPT`
- `CONTENT_REPORT_REASON_INAPPROPRIATE_OR_OFFENSIVE_CONTENT`
- `CONTENT_REPORT_REASON_DANGEROUS_OR_ILLEGAL_ACTIVITY`
- `CONTENT_REPORT_REASON_HARASSMENT_OR_ABUSIVE_LANGUAGE`
- `CONTENT_REPORT_REASON_NUDITY_OR_SEXUAL_ACTIVITY`
- `CONTENT_REPORT_REASON_PRIVACY_VIOLATION`
- `CONTENT_REPORT_REASON_OTHER`

**Response:**
```json
{
  "success": true,
  "report_id": "report-uuid"
}
```

**Business Logic:**
- Prevents duplicate reports (same user + content)
- Details truncated to 500 chars
- Creates report with status "pending"

**Errors:**
- `ALREADY_EXISTS`: User already reported this content

---

### 20. ReportComment

**POST** `/ixns.v1.InteractionsService/ReportComment`

Report a comment for policy violations.

**Auth:** Required
**Handler:** `handler/ixns.go:596`

**Request:**
```json
{
  "comment_id": "comment-uuid",
  "reason": "CONTENT_REPORT_REASON_HARASSMENT_OR_ABUSIVE_LANGUAGE",
  "details": "Optional details"
}
```

**Response:**
```json
{
  "success": true,
  "report_id": "report-uuid"
}
```

**Same business logic as ReportVideo**

---

## View Tracking APIs

### 21. TrackVideoView

**POST** `/ixns.v1.InteractionsService/TrackVideoView`

Start tracking a video view session.

**Auth:** Optional (supports anonymous views)
**Handler:** `handler/ixns.go:625`

**Request:**
```json
{
  "video_id": "video-uuid",
  "session_id": "client-session-uuid",
  "source": "fyp",
  "referrer_video_id": "optional-previous-video-uuid"
}
```

**View Sources:**
- `fyp` - For You Page
- `following` - Following feed
- `profile` - User profile
- `search` - Search results
- `hashtag` - Hashtag page
- `sound` - Sound/music page
- `direct` - Direct link
- `share` - Shared link

**Response:**
```json
{
  "view_id": "view-uuid",
  "is_new_view": true
}
```

**Business Logic:**
- **30-minute deduplication window**: Same user + video within 30 mins = same view
- Uses Redis for fast deduplication check
- Falls back to database if Redis unavailable
- Creates new view record with metrics
- Publishes to NATS subject `ixns.views`

**Notes:**
- `is_new_view = false` means view session already exists
- Anonymous views supported (user_id optional)

---

### 22. UpdateViewProgress

**POST** `/ixns.v1.InteractionsService/UpdateViewProgress`

Update watch progress during a view session.

**Auth:** Optional
**Handler:** `handler/ixns.go:666`

**Request:**
```json
{
  "view_id": "view-uuid",
  "watch_time_ms": 15000,
  "video_duration_ms": 30000,
  "watch_percentage": 0.5,
  "is_sound_on": true,
  "is_fullscreen": false
}
```

**Response:**
```json
{
  "success": true
}
```

**Business Logic:**
- Updates view metrics in real-time
- Calculates watch percentage if not provided
- No NATS event (too high volume)

**Notes:**
- Call periodically during playback (e.g., every 5 seconds)
- Used for ML signals: watch time, completion rate

---

### 23. CompleteViewSession

**POST** `/ixns.v1.InteractionsService/CompleteViewSession`

Mark a view session as complete and record final metrics.

**Auth:** Optional
**Handler:** `handler/ixns.go:693`

**Request:**
```json
{
  "view_id": "view-uuid",
  "final_watch_time_ms": 28000,
  "final_watch_percentage": 0.93,
  "replay_count": 2,
  "loop_count": 1,
  "exit_reason": "VIDEO_EXIT_REASON_SCROLL_NEXT"
}
```

**Exit Reasons:**
- `VIDEO_EXIT_REASON_SCROLL_NEXT` - User scrolled to next video
- `VIDEO_EXIT_REASON_SCROLL_PREV` - User scrolled to previous video
- `VIDEO_EXIT_REASON_BACK` - User went back
- `VIDEO_EXIT_REASON_PROFILE_TAP` - Tapped creator profile
- `VIDEO_EXIT_REASON_EXTERNAL` - External link
- `VIDEO_EXIT_REASON_APP_BACKGROUND` - App backgrounded
- `VIDEO_EXIT_REASON_OTHER`

**Response:**
```json
{
  "success": true
}
```

**Business Logic:**
- Records final watch metrics
- Marks view as completed
- Publishes completion event to NATS
- **ML signals**:
  - Replay (strong interest)
  - Skip (<2s = negative signal)
  - Complete (>90% = positive signal)

---

## Event Tracking APIs

### 24. TrackVideoEvent

**POST** `/ixns.v1.InteractionsService/TrackVideoEvent`

Track a single behavioral event during video playback.

**Auth:** Optional
**Handler:** `handler/ixns.go:722`

**Request:**
```json
{
  "session_id": "client-session-uuid",
  "event": {
    "video_id": "video-uuid",
    "event_type": "VIDEO_EVENT_TYPE_PAUSE",
    "video_position_ms": 12000,
    "timestamp": 1704067200000,
    "metadata": {
      "custom_key": "custom_value"
    }
  }
}
```

**Event Types:**
- `VIDEO_EVENT_TYPE_PLAY` - Started playing
- `VIDEO_EVENT_TYPE_PAUSE` - User paused
- `VIDEO_EVENT_TYPE_RESUME` - User resumed
- `VIDEO_EVENT_TYPE_SEEK` - User seeked
- `VIDEO_EVENT_TYPE_REPLAY` - User replayed
- `VIDEO_EVENT_TYPE_SKIP` - Skipped (<2s)
- `VIDEO_EVENT_TYPE_COMPLETE` - Completed playback
- `VIDEO_EVENT_TYPE_SOUND_ON` - Turned sound on
- `VIDEO_EVENT_TYPE_SOUND_OFF` - Turned sound off
- `VIDEO_EVENT_TYPE_FULLSCREEN_ENTER` - Entered fullscreen
- `VIDEO_EVENT_TYPE_FULLSCREEN_EXIT` - Exited fullscreen
- `VIDEO_EVENT_TYPE_SHARE_INTENT` - Opened share sheet
- `VIDEO_EVENT_TYPE_COMMENT_OPEN` - Opened comments
- `VIDEO_EVENT_TYPE_PROFILE_TAP` - Tapped profile
- `VIDEO_EVENT_TYPE_HASHTAG_TAP` - Tapped hashtag
- `VIDEO_EVENT_TYPE_SOUND_TAP` - Tapped sound
- `VIDEO_EVENT_TYPE_LOOP` - Video looped

**Response:**
```json
{
  "success": true
}
```

**Business Logic:**
- Stores in partitioned `video_events` table
- Publishes to NATS subject `ixns.events`
- Used for ML behavioral analysis
- Supports custom metadata (JSONB)

---

### 25. BatchTrackEvents

**POST** `/ixns.v1.InteractionsService/BatchTrackEvents`

Track multiple behavioral events in a single request (more efficient).

**Auth:** Optional
**Handler:** `handler/ixns.go:760`

**Request:**
```json
{
  "session_id": "client-session-uuid",
  "events": [
    {
      "video_id": "video-uuid",
      "event_type": "VIDEO_EVENT_TYPE_PLAY",
      "video_position_ms": 0,
      "timestamp": 1704067200000
    },
    {
      "video_id": "video-uuid",
      "event_type": "VIDEO_EVENT_TYPE_PAUSE",
      "video_position_ms": 5000,
      "timestamp": 1704067205000
    }
  ]
}
```

**Response:**
```json
{
  "accepted_count": 2,
  "rejected_count": 0
}
```

**Business Logic:**
- Batch insert to database (more efficient)
- Batch publish to NATS
- Invalid events are rejected, others accepted
- Recommended for mobile apps to reduce API calls

---

## Analytics APIs

### 26. GetContentInteractionState

**POST** `/ixns.v1.InteractionsService/GetContentInteractionState`

Get all interaction states for a video for the authenticated user.

**Auth:** Required
**Handler:** `handler/ixns.go:805`

**Request:**
```json
{
  "video_id": "video-uuid"
}
```

**Response:**
```json
{
  "is_liked": true,
  "is_bookmarked": false,
  "is_following_creator": false,
  "has_commented": true,
  "like_count": 1234,
  "comment_count": 156,
  "share_count": 89,
  "bookmark_count": 234,
  "view_count": 45678
}
```

**Use Case:**
- Efficiently get all interaction states in one call
- Used when displaying video UI (heart icon, bookmark icon, etc.)

---

### 27. BatchGetContentInteractionStates

**POST** `/ixns.v1.InteractionsService/BatchGetContentInteractionStates`

Get interaction states for multiple videos at once.

**Auth:** Required
**Handler:** `handler/ixns.go:837`

**Request:**
```json
{
  "video_ids": [
    "video-uuid-1",
    "video-uuid-2",
    "video-uuid-3"
  ]
}
```

**Response:**
```json
{
  "states": {
    "video-uuid-1": {
      "is_liked": true,
      "is_bookmarked": false
    },
    "video-uuid-2": {
      "is_liked": false,
      "is_bookmarked": true
    },
    "video-uuid-3": {
      "is_liked": false,
      "is_bookmarked": false
    }
  }
}
```

**Use Case:**
- Feed rendering - get states for all videos in feed
- More efficient than calling GetContentInteractionState for each video

**Notes:**
- Only returns `is_liked` and `is_bookmarked` in batch mode
- For full stats, use GetContentInteractionState

---

### 28. GetContentEngagementStats

**POST** `/ixns.v1.InteractionsService/GetContentEngagementStats`

Get comprehensive engagement statistics for a video.

**Auth:** Optional
**Handler:** `handler/ixns.go:871`

**Request:**
```json
{
  "video_id": "video-uuid"
}
```

**Response:**
```json
{
  "view_count": 45678,
  "unique_viewers": 42000,
  "avg_watch_percentage": 0.78,
  "completion_rate": 0.65,
  "total_watch_time_ms": 123456789,
  "replay_count": 5678,
  "skip_count": 1234,
  "like_count": 1234,
  "comment_count": 156,
  "share_count": 89,
  "bookmark_count": 234,
  "engagement_rate": 0.12
}
```

**Metrics Explained:**
- `view_count`: Total views (deduplicated by 30-min window)
- `unique_viewers`: Distinct users who viewed
- `avg_watch_percentage`: Average % of video watched (0.0 - 1.0)
- `completion_rate`: % of views that watched >90%
- `total_watch_time_ms`: Total milliseconds watched across all views
- `replay_count`: Number of times video was replayed
- `skip_count`: Views with <2 seconds watch time
- `engagement_rate`: (likes + comments + shares) / views

**Business Logic:**
- First tries cached stats from `video_engagement_stats` table
- Falls back to real-time calculation if not cached
- Stats table updated periodically by background job

---

### 29. GetUserEngagementProfile

**POST** `/ixns.v1.InteractionsService/GetUserEngagementProfile`

Get engagement profile for a user (ML features).

**Auth:** Optional (can query any user)
**Handler:** `handler/ixns.go:901`

**Request:**
```json
{
  "user_id": "optional-uuid"  // defaults to authenticated user
}
```

**Response:**
```json
{
  "content_preferences": [
    {
      "category": "tech",
      "affinity_score": 0.85
    },
    {
      "category": "gaming",
      "affinity_score": 0.72
    }
  ],
  "preferred_hashtags": ["#technology", "#ai", "#coding"],
  "preferred_sounds": ["sound-uuid-1", "sound-uuid-2"],
  "preferred_creators": ["creator-uuid-1", "creator-uuid-2"],
  "avg_watch_time_seconds": 45.5,
  "avg_session_duration_minutes": 28.3,
  "avg_videos_per_session": 12,
  "like_rate": 0.15,
  "comment_rate": 0.03,
  "share_rate": 0.02,
  "total_watch_time_ms": 234567890,
  "total_videos_watched": 5678,
  "total_likes": 890,
  "total_comments": 123,
  "total_shares": 45
}
```

**Use Case:**
- ML recommendation engine
- Personalize content feed
- User analytics dashboard

**Business Logic:**
- Data computed from `user_engagement_profiles` table
- Updated periodically by background aggregation job
- Returns null if user has no activity

---

## Error Codes

Standard Connect-RPC error codes:

| Code | Description | Example |
|------|-------------|---------|
| `UNAUTHENTICATED` | Missing or invalid auth token | No JWT provided |
| `PERMISSION_DENIED` | User doesn't have permission | Updating someone else's comment |
| `INVALID_ARGUMENT` | Invalid request parameters | Malformed UUID |
| `NOT_FOUND` | Resource doesn't exist | Comment not found |
| `ALREADY_EXISTS` | Resource already exists | Duplicate report |
| `FAILED_PRECONDITION` | Operation not allowed | Updating deleted comment |
| `INTERNAL` | Server error | Database connection failed |

---

## NATS Event Subjects

Events published for downstream consumers:

| Topic | Events | Consumers |
|-------|--------|-----------|
| `ixns.likes` | like_created, like_deleted | Notification service, ML pipeline |
| `ixns.comments` | comment_created, comment_updated, comment_deleted | Notification service, moderation service |
| `ixns.shares` | share_created | Analytics service, ML pipeline |
| `ixns.views` | view_started, view_completed | Analytics service, ML pipeline |
| `ixns.events` | behavioral events (high volume) | ML recommendation engine |

---

## Database Tables

| Table | Purpose | Key Indexes |
|-------|---------|-------------|
| `video_likes` | Like relationships | (user_id, video_id), video_id |
| `comments` | Comments and replies | video_id, parent_id, (video_id, like_count) |
| `comment_likes` | Comment likes | (user_id, comment_id) |
| `video_shares` | Share tracking | video_id, (video_id, platform) |
| `bookmarks` | Bookmarked videos | (user_id, video_id), user_id |
| `reports` | Content reports | (content_type, content_id), status |
| `video_views` | View sessions | video_id, (user_id, video_id, session_id) |
| `video_events` | Behavioral events (partitioned) | video_id, user_id, event_type |
| `video_engagement_stats` | Cached video stats | video_id (PK) |
| `user_engagement_profiles` | Cached user profiles | user_id (PK) |

---

## Performance Considerations

### High-Volume Operations
- `BatchTrackEvents`: Use for mobile apps to reduce API calls
- `BatchGetContentInteractionStates`: Use for feed rendering
- `UpdateViewProgress`: Call at reasonable intervals (5-10 seconds)

### Caching Strategy
- Video engagement stats cached in database table
- View deduplication uses Redis (30-min TTL)
- User profiles cached, updated by background jobs

### Rate Limiting (Recommended)
- Like/Unlike: 100 req/min per user
- Comments: 10 creates/min per user
- Events: 1000 events/min per user (use batching)
- Views: 100 sessions/min per user

---

## Example: Complete Video Watch Flow

```bash
# 1. User starts watching video
POST /ixns.v1.InteractionsService/TrackVideoView
{
  "video_id": "abc-123",
  "session_id": "session-xyz",
  "source": "fyp"
}
→ Returns: { "view_id": "view-456", "is_new_view": true }

# 2. Periodically update progress (every 5 seconds)
POST /ixns.v1.InteractionsService/UpdateViewProgress
{
  "view_id": "view-456",
  "watch_time_ms": 5000,
  "video_duration_ms": 30000,
  "watch_percentage": 0.16,
  "is_sound_on": true
}

# 3. Track behavioral events
POST /ixns.v1.InteractionsService/BatchTrackEvents
{
  "session_id": "session-xyz",
  "events": [
    { "video_id": "abc-123", "event_type": "VIDEO_EVENT_TYPE_PLAY", ... },
    { "video_id": "abc-123", "event_type": "VIDEO_EVENT_TYPE_SOUND_ON", ... }
  ]
}

# 4. User likes the video
POST /ixns.v1.InteractionsService/LikeVideo
{
  "video_id": "abc-123"
}

# 5. User leaves - complete session
POST /ixns.v1.InteractionsService/CompleteViewSession
{
  "view_id": "view-456",
  "final_watch_time_ms": 28000,
  "final_watch_percentage": 0.93,
  "exit_reason": "VIDEO_EXIT_REASON_SCROLL_NEXT"
}
```

---

## Testing Endpoints

### Health Checks
```bash
# Liveness check
GET http://localhost:8003/health

# Readiness check (includes DB)
GET http://localhost:8003/ready
```

### Example cURL Request
```bash
curl -X POST http://localhost:8003/ixns.v1.InteractionsService/LikeVideo \
  -H "Authorization: Bearer eyJhbGc..." \
  -H "Content-Type: application/json" \
  -d '{
    "video_id": "123e4567-e89b-12d3-a456-426614174000"
  }'
```

---

## Support

For questions or issues:
- Check handler implementation: `internal/handler/ixns.go`
- Check service logic: `internal/service/ixns.go`, `internal/service/tracking.go`
- Review database schema: `migrations/000001_init.up.sql`
