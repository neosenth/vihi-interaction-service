# Vihi Interactions Service - Test Plan

## Overview

Comprehensive test plan for validating all 29 APIs of the vihi-ixns-service, including edge cases, error handling, and database integrity checks.

---

## Test Strategy

### 1. Unit Tests
- Test individual service methods in isolation
- Mock database and external dependencies
- Focus on business logic validation

### 2. Integration Tests
- Test API endpoints with real database
- Verify database state after operations
- Test interactions between components

### 3. Edge Case Tests
- Boundary conditions
- Invalid inputs
- Race conditions
- Concurrent operations

### 4. Database Verification
- Verify data persistence
- Check constraints and triggers
- Validate indexes are used
- Test transaction rollbacks

---

## Test Scenarios by API Category

### **LIKE APIs (5 endpoints)**

#### 1. LikeVideo
**Happy Path:**
- ✅ User likes a video for the first time
- ✅ Verify like count increments
- ✅ Verify like record in database
- ✅ Verify Kafka event published

**Edge Cases:**
- ⚠️ User likes already liked video (toggle to unlike)
- ⚠️ Invalid video ID format
- ⚠️ Non-existent video ID
- ⚠️ Concurrent likes from same user
- ⚠️ Missing user authentication
- ⚠️ Database constraint violation (duplicate)
- ⚠️ Kafka publish failure (should not block)

**Database Checks:**
- Verify unique constraint on (user_id, video_id)
- Check created_at timestamp
- Verify index usage for performance

#### 2. UnlikeVideo
**Happy Path:**
- ✅ User unlikes a previously liked video
- ✅ Verify like count decrements
- ✅ Verify like record removed from database

**Edge Cases:**
- ⚠️ Unlike a video that was never liked (idempotent - no error)
- ⚠️ Unlike after already unliking (idempotent)
- ⚠️ Invalid video ID

**Database Checks:**
- Verify record deletion
- Check like count consistency

#### 3. IsVideoLiked
**Happy Path:**
- ✅ Check if user has liked a video (returns true)
- ✅ Check if user has not liked a video (returns false)

**Edge Cases:**
- ⚠️ Invalid video ID
- ⚠️ Missing authentication
- ⚠️ Non-existent video

#### 4. GetVideoLikes
**Happy Path:**
- ✅ Get paginated list of users who liked a video
- ✅ Verify pagination metadata

**Edge Cases:**
- ⚠️ Video with no likes (empty list)
- ⚠️ Invalid pagination parameters (page < 0, page_size > max)
- ⚠️ Page beyond total pages
- ⚠️ Very large page size (should cap at max)

**Database Checks:**
- Verify results ordered by created_at DESC
- Check pagination query performance

#### 5. GetUserLikes
**Happy Path:**
- ✅ Get videos liked by a user
- ✅ User queries own likes
- ✅ User queries another user's likes (public data)

**Edge Cases:**
- ⚠️ User with no likes
- ⚠️ Invalid user ID format
- ⚠️ Empty user_id (defaults to authenticated user)

---

### **COMMENT APIs (7 endpoints)**

#### 6. CreateComment
**Happy Path:**
- ✅ User creates a top-level comment
- ✅ User creates a reply to a comment
- ✅ Verify comment count increments
- ✅ Verify reply_count increments on parent

**Edge Cases:**
- ⚠️ Empty content
- ⚠️ Content exceeds max length (1000 chars)
- ⚠️ Invalid video ID
- ⚠️ Invalid parent comment ID (for replies)
- ⚠️ Reply to a deleted comment
- ⚠️ Reply to a reply (nested replies)
- ⚠️ Special characters in content (HTML, emoji, newlines)
- ⚠️ SQL injection attempts in content
- ⚠️ Missing authentication

**Database Checks:**
- Verify trigger updates parent reply_count
- Check content sanitization
- Verify foreign key constraints
- Check is_deleted flag default (false)

#### 7. UpdateComment
**Happy Path:**
- ✅ User updates their own comment
- ✅ Verify updated_at timestamp changes

**Edge Cases:**
- ⚠️ Update another user's comment (permission denied)
- ⚠️ Update deleted comment (should fail)
- ⚠️ Empty content
- ⚠️ Content exceeds max length
- ⚠️ Invalid comment ID
- ⚠️ Comment doesn't exist

**Database Checks:**
- Verify only owner can update
- Check updated_at vs created_at

#### 8. DeleteComment
**Happy Path:**
- ✅ User deletes their own comment
- ✅ Verify soft delete (is_deleted = true)
- ✅ Verify deleted_at timestamp set

**Edge Cases:**
- ⚠️ Delete another user's comment
- ⚠️ Delete already deleted comment
- ⚠️ Delete comment with replies (should cascade soft delete)
- ⚠️ Invalid comment ID

**Database Checks:**
- Verify soft delete (record still exists)
- Check deleted_at timestamp
- Verify trigger decrements parent reply_count

#### 9. GetVideoComments
**Happy Path:**
- ✅ Get comments sorted by newest
- ✅ Get comments sorted by popular (like_count)
- ✅ Get comments sorted by oldest

**Edge Cases:**
- ⚠️ Video with no comments
- ⚠️ Invalid sort_by parameter
- ⚠️ Deleted comments should be excluded
- ⚠️ Only top-level comments (parent_id IS NULL)

**Database Checks:**
- Verify index usage for sorting
- Check WHERE clause filters deleted
- Verify pagination efficiency

#### 10. GetCommentReplies
**Happy Path:**
- ✅ Get replies to a comment
- ✅ Verify sorted by created_at ASC (oldest first)

**Edge Cases:**
- ⚠️ Comment with no replies
- ⚠️ Invalid comment ID
- ⚠️ Deleted replies should be excluded

#### 11. LikeComment
**Happy Path:**
- ✅ User likes a comment
- ✅ Verify like_count increments via trigger

**Edge Cases:**
- ⚠️ Like already liked comment (toggle)
- ⚠️ Invalid comment ID
- ⚠️ Like deleted comment

**Database Checks:**
- Verify trigger updates comments.like_count
- Check unique constraint

#### 12. UnlikeComment
**Happy Path:**
- ✅ User unlikes a comment
- ✅ Verify like_count decrements

**Edge Cases:**
- ⚠️ Unlike never-liked comment (idempotent)

---

### **SHARE APIs (2 endpoints)**

#### 13. ShareVideo
**Happy Path:**
- ✅ User shares video to WhatsApp
- ✅ User shares video internally (DM)
- ✅ Verify share count increments
- ✅ Verify share URL generated

**Edge Cases:**
- ⚠️ Invalid platform enum
- ⚠️ Invalid recipient_user_id (for internal shares)
- ⚠️ Invalid video ID
- ⚠️ Missing authentication

**Database Checks:**
- Verify platform stored correctly
- Check recipient_user_id for internal shares
- Verify created_at timestamp

#### 14. GetVideoShares
**Happy Path:**
- ✅ Get share statistics with platform breakdown

**Edge Cases:**
- ⚠️ Video with no shares (zero counts)
- ⚠️ Invalid video ID

**Database Checks:**
- Verify aggregation query correctness
- Check platform breakdown accuracy

---

### **BOOKMARK APIs (4 endpoints)**

#### 15. BookmarkVideo
**Happy Path:**
- ✅ User bookmarks a video
- ✅ User bookmarks video to a collection
- ✅ Verify bookmark count increments

**Edge Cases:**
- ⚠️ Bookmark already bookmarked video (toggle)
- ⚠️ Invalid video ID
- ⚠️ Invalid collection ID
- ⚠️ Bookmark to non-existent collection

**Database Checks:**
- Verify unique constraint
- Check collection_id nullable

#### 16. RemoveBookmark
**Happy Path:**
- ✅ User removes bookmark

**Edge Cases:**
- ⚠️ Remove non-existent bookmark (idempotent)

#### 17. IsVideoBookmarked
**Happy Path:**
- ✅ Check bookmark status

**Edge Cases:**
- ⚠️ Invalid video ID

#### 18. GetUserBookmarks
**Happy Path:**
- ✅ Get all bookmarks
- ✅ Filter by collection_id

**Edge Cases:**
- ⚠️ User with no bookmarks
- ⚠️ Invalid collection_id

---

### **REPORT APIs (2 endpoints)**

#### 19. ReportVideo
**Happy Path:**
- ✅ User reports video for spam
- ✅ Verify report created with pending status

**Edge Cases:**
- ⚠️ Invalid report reason enum
- ⚠️ Details exceed 500 chars (should truncate)
- ⚠️ Duplicate report (same user + content)
- ⚠️ Invalid video ID

**Database Checks:**
- Verify duplicate check works
- Check details truncation
- Verify status defaults to 'pending'

#### 20. ReportComment
**Happy Path:**
- ✅ User reports comment

**Edge Cases:**
- ⚠️ Same as ReportVideo

---

### **VIEW TRACKING APIs (3 endpoints)**

#### 21. TrackVideoView
**Happy Path:**
- ✅ First view of video creates new session
- ✅ View within 30-min window returns existing session
- ✅ Anonymous view (no user_id)

**Edge Cases:**
- ⚠️ Empty session_id (required)
- ⚠️ Invalid video ID
- ⚠️ Invalid referrer_video_id
- ⚠️ Redis unavailable (fallback to DB)
- ⚠️ View after 30+ minutes (new session)

**Database Checks:**
- Verify view deduplication logic
- Check Redis cache expiry
- Verify unique index on (user_id, video_id, session_id)

#### 22. UpdateViewProgress
**Happy Path:**
- ✅ Update watch time periodically
- ✅ Calculate watch percentage

**Edge Cases:**
- ⚠️ Invalid view_id
- ⚠️ Negative watch_time_ms
- ⚠️ watch_time exceeds video_duration

**Database Checks:**
- Verify updates don't create new records

#### 23. CompleteViewSession
**Happy Path:**
- ✅ Mark view as complete
- ✅ Record final metrics
- ✅ Publish completion event

**Edge Cases:**
- ⚠️ Invalid view_id
- ⚠️ Invalid exit_reason enum
- ⚠️ Complete already completed session

**Database Checks:**
- Verify completed_at timestamp set
- Check replay_count, loop_count stored

---

### **EVENT TRACKING APIs (2 endpoints)**

#### 24. TrackVideoEvent
**Happy Path:**
- ✅ Track play event
- ✅ Track pause event
- ✅ Track custom metadata

**Edge Cases:**
- ⚠️ Invalid event_type enum
- ⚠️ Missing video_id
- ⚠️ Invalid timestamp
- ⚠️ Large metadata object

**Database Checks:**
- Verify partitioned table insert
- Check metadata JSONB storage
- Verify correct partition used

#### 25. BatchTrackEvents
**Happy Path:**
- ✅ Track multiple events in one call
- ✅ Verify all events inserted

**Edge Cases:**
- ⚠️ Empty events array
- ⚠️ Mix of valid and invalid events (partial success)
- ⚠️ Very large batch (100+ events)

**Database Checks:**
- Verify batch insert performance
- Check accepted vs rejected counts

---

### **ANALYTICS APIs (3 endpoints)**

#### 26. GetVideoInteractionState
**Happy Path:**
- ✅ Get all interaction states for a user

**Edge Cases:**
- ⚠️ Video with no interactions
- ⚠️ Invalid video ID

#### 27. BatchGetVideoInteractionStates
**Happy Path:**
- ✅ Get states for multiple videos efficiently

**Edge Cases:**
- ⚠️ Empty video_ids array
- ⚠️ Mix of valid and invalid IDs
- ⚠️ Very large batch (100+ videos)

**Database Checks:**
- Verify batch query performance
- Check N+1 query prevention

#### 28. GetVideoEngagementStats
**Happy Path:**
- ✅ Get comprehensive stats
- ✅ Check cached stats first

**Edge Cases:**
- ⚠️ Video with no stats (calculate on-the-fly)
- ⚠️ Invalid video ID

**Database Checks:**
- Verify aggregation calculations
- Check cache table usage

#### 29. GetUserEngagementProfile
**Happy Path:**
- ✅ Get user profile with preferences

**Edge Cases:**
- ⚠️ User with no activity (return null)
- ⚠️ Invalid user ID

---

## Race Condition Tests

### Critical Race Conditions to Test:

1. **Concurrent Likes**
   - Two requests to like same video simultaneously
   - Expected: One succeeds, one gets unique constraint error (handled)

2. **Concurrent Comment Creation**
   - Multiple comments on same video
   - Expected: All succeed, reply_count accurate

3. **View Deduplication**
   - Same user viewing video twice within 30 min
   - Expected: Only one view record, Redis prevents duplicate

4. **Comment Delete + Reply**
   - Delete parent comment while someone replies
   - Expected: One operation fails gracefully

5. **Toggle Operations (Like/Bookmark)**
   - Rapid like/unlike requests
   - Expected: Final state is consistent

---

## Database Integrity Tests

### Constraints to Verify:

1. **Unique Constraints**
   - video_likes: (user_id, video_id)
   - bookmarks: (user_id, video_id)
   - comment_likes: (user_id, comment_id)

2. **Foreign Keys**
   - comments.parent_id → comments.id (cascade)
   - comment_likes.comment_id → comments.id (cascade)

3. **Triggers**
   - comment_likes INSERT → increments comments.like_count
   - comment_likes DELETE → decrements comments.like_count
   - comments INSERT (with parent) → increments parent.reply_count
   - comments DELETE → decrements parent.reply_count

4. **Indexes**
   - Verify all queries use appropriate indexes
   - Check EXPLAIN ANALYZE for slow queries

---

## Performance Tests

### Load Tests:

1. **High Volume Likes**
   - 1000 users liking different videos
   - Expected: < 100ms response time

2. **Comment Pagination**
   - Video with 10,000 comments
   - Expected: Page 1 fast, page 500 acceptable

3. **Batch Operations**
   - BatchTrackEvents with 100 events
   - Expected: < 500ms

4. **Concurrent Views**
   - 100 users viewing same video
   - Expected: Redis deduplication handles load

---

## Security Tests

### Authorization:

1. **Missing X-User-ID Header**
   - Expected: 401 Unauthorized

2. **Invalid UUID Formats**
   - Expected: 400 Invalid Argument

3. **Ownership Checks**
   - User A tries to update User B's comment
   - Expected: 403 Permission Denied

4. **SQL Injection**
   - Malicious content in comments
   - Expected: Sanitized and safely stored

---

## Kafka Integration Tests

### Event Publishing:

1. **Like Event Published**
   - Verify event structure matches schema
   - Check event_type is correct

2. **Kafka Unavailable**
   - Service continues, logs error
   - Does not block user request

3. **Event Ordering**
   - Multiple events for same video
   - Verify chronological order

---

## Redis Integration Tests

### View Deduplication:

1. **Redis Available**
   - View cached for 30 min
   - Verify TTL set correctly

2. **Redis Unavailable**
   - Fallback to database query
   - Service continues to work

3. **Cache Expiry**
   - After 30 min, cache expired
   - New view created

---

## Error Handling Tests

### Common Errors:

1. **Database Connection Lost**
   - Expected: 503 Service Unavailable

2. **Invalid JSON in Request**
   - Expected: 400 Bad Request

3. **Network Timeout**
   - Expected: Graceful degradation

4. **Partition Full (video_events)**
   - Expected: Automatic partition creation or error

---

## Test Data Fixtures

### Required Test Data:

```sql
-- Test users
INSERT INTO users (id, username, email) VALUES
  ('user-1', 'alice', 'alice@test.com'),
  ('user-2', 'bob', 'bob@test.com'),
  ('user-3', 'charlie', 'charlie@test.com');

-- Test videos
INSERT INTO videos (id, title, creator_id) VALUES
  ('video-1', 'Test Video 1', 'user-1'),
  ('video-2', 'Test Video 2', 'user-2');
```

---

## Test Execution Plan

### Phase 1: Unit Tests (Week 1)
- Like APIs: 5 tests × 7 scenarios = 35 test cases
- Comment APIs: 7 tests × 6 scenarios = 42 test cases
- Share/Bookmark/Report: 8 tests × 4 scenarios = 32 test cases

### Phase 2: Integration Tests (Week 2)
- View Tracking: 3 tests × 8 scenarios = 24 test cases
- Event Tracking: 2 tests × 6 scenarios = 12 test cases
- Analytics: 3 tests × 4 scenarios = 12 test cases

### Phase 3: Edge Cases & Load Tests (Week 3)
- Race conditions: 10 scenarios
- Performance tests: 5 scenarios
- Security tests: 10 scenarios

### Phase 4: End-to-End Tests (Week 4)
- Complete user workflows
- Multi-service integration
- Kafka & Redis verification

---

## Success Criteria

### Coverage Goals:
- ✅ **Unit Test Coverage**: > 80%
- ✅ **Integration Test Coverage**: > 70%
- ✅ **Edge Cases Tested**: 100% of identified scenarios
- ✅ **Database Integrity**: All constraints verified
- ✅ **Performance**: All endpoints < 200ms p95

### Test Metrics:
- Total APIs: 29
- Total Test Scenarios: ~200
- Expected Test Execution Time: < 5 minutes
- CI/CD Integration: Required

---

## Tools & Frameworks

- **Go Testing**: `testing` package
- **Assertions**: `testify/assert`
- **Mocking**: `testify/mock` or `gomock`
- **Database**: TestContainers for PostgreSQL
- **HTTP Testing**: `httptest`
- **Coverage**: `go test -cover`

---

## Next Steps

1. ✅ Create test directory structure
2. ⏳ Write unit tests for each API
3. ⏳ Write integration tests
4. ⏳ Set up CI/CD pipeline
5. ⏳ Generate coverage reports
6. ⏳ Document test results
