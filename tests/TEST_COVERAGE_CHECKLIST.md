# Test Coverage Checklist

**Project:** vihi-ixns-service
**Last Updated:** 2026-01-15
**Test Coverage Goal:** 80%+

---

## Overall Progress

| Metric | Target | Current | Status |
|--------|--------|---------|--------|
| **APIs Tested** | 29/29 | 0/29 | ⏳ Not Started |
| **Unit Test Coverage** | 80% | 0% | ⏳ Not Started |
| **Integration Tests** | 100% | 0% | ⏳ Not Started |
| **Edge Cases Covered** | ~200 | 0 | ⏳ Not Started |
| **Database Tests** | All tables | 0 | ⏳ Not Started |
| **Performance Tests** | 5 scenarios | 0 | ⏳ Not Started |
| **Security Tests** | 10 scenarios | 0 | ⏳ Not Started |

---

## API Testing Status

### **Like APIs (5/29)**

| # | API | Unit Tests | Integration | Edge Cases | DB Verification | Status |
|---|-----|------------|-------------|------------|-----------------|--------|
| 1 | LikeVideo | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 2 | UnlikeVideo | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 3 | IsVideoLiked | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 4 | GetVideoLikes | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 5 | GetUserLikes | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |

**Like APIs Progress:** 0/5 (0%)

---

### **Comment APIs (7/29)**

| # | API | Unit Tests | Integration | Edge Cases | DB Verification | Status |
|---|-----|------------|-------------|------------|-----------------|--------|
| 6 | CreateComment | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 7 | UpdateComment | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 8 | DeleteComment | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 9 | GetVideoComments | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 10 | GetCommentReplies | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 11 | LikeComment | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 12 | UnlikeComment | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |

**Comment APIs Progress:** 0/7 (0%)

---

### **Share APIs (2/29)**

| # | API | Unit Tests | Integration | Edge Cases | DB Verification | Status |
|---|-----|------------|-------------|------------|-----------------|--------|
| 13 | ShareVideo | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 14 | GetVideoShares | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |

**Share APIs Progress:** 0/2 (0%)

---

### **Bookmark APIs (4/29)**

| # | API | Unit Tests | Integration | Edge Cases | DB Verification | Status |
|---|-----|------------|-------------|------------|-----------------|--------|
| 15 | BookmarkVideo | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 16 | RemoveBookmark | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 17 | IsVideoBookmarked | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 18 | GetUserBookmarks | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |

**Bookmark APIs Progress:** 0/4 (0%)

---

### **Report APIs (2/29)**

| # | API | Unit Tests | Integration | Edge Cases | DB Verification | Status |
|---|-----|------------|-------------|------------|-----------------|--------|
| 19 | ReportVideo | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 20 | ReportComment | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |

**Report APIs Progress:** 0/2 (0%)

---

### **View Tracking APIs (3/29)**

| # | API | Unit Tests | Integration | Edge Cases | DB Verification | Status |
|---|-----|------------|-------------|------------|-----------------|--------|
| 21 | TrackVideoView | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 22 | UpdateViewProgress | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 23 | CompleteViewSession | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |

**View Tracking APIs Progress:** 0/3 (0%)

---

### **Event Tracking APIs (2/29)**

| # | API | Unit Tests | Integration | Edge Cases | DB Verification | Status |
|---|-----|------------|-------------|------------|-----------------|--------|
| 24 | TrackVideoEvent | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 25 | BatchTrackEvents | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |

**Event Tracking APIs Progress:** 0/2 (0%)

---

### **Analytics APIs (4/29)**

| # | API | Unit Tests | Integration | Edge Cases | DB Verification | Status |
|---|-----|------------|-------------|------------|-----------------|--------|
| 26 | GetVideoInteractionState | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 27 | BatchGetVideoInteractionStates | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 28 | GetVideoEngagementStats | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |
| 29 | GetUserEngagementProfile | ❌ | ❌ | ❌ | ❌ | ⏳ Pending |

**Analytics APIs Progress:** 0/4 (0%)

---

## Edge Case Testing Checklist

### **Input Validation (20 scenarios)**

| Scenario | Tested | Status |
|----------|--------|--------|
| Empty string inputs | ❌ | ⏳ |
| Null/missing required fields | ❌ | ⏳ |
| Invalid UUID formats | ❌ | ⏳ |
| Negative numbers | ❌ | ⏳ |
| Numbers exceeding max values | ❌ | ⏳ |
| Special characters (HTML, SQL) | ❌ | ⏳ |
| Unicode and emoji | ❌ | ⏳ |
| Very long strings (>1000 chars) | ❌ | ⏳ |
| Invalid enum values | ❌ | ⏳ |
| Invalid pagination (page < 0) | ❌ | ⏳ |
| Page size exceeding max | ❌ | ⏳ |
| Empty arrays | ❌ | ⏳ |
| Very large arrays (100+ items) | ❌ | ⏳ |
| Malformed JSON | ❌ | ⏳ |
| Missing Content-Type header | ❌ | ⏳ |
| Invalid timestamps | ❌ | ⏳ |
| Future timestamps | ❌ | ⏳ |
| Timestamps before epoch | ❌ | ⏳ |
| Null in non-nullable fields | ❌ | ⏳ |
| Type mismatches (string vs int) | ❌ | ⏳ |

**Edge Cases Progress:** 0/20 (0%)

---

### **Business Logic Edge Cases (30 scenarios)**

| Scenario | Tested | Status |
|----------|--------|--------|
| Like already liked video | ❌ | ⏳ |
| Unlike never liked video | ❌ | ⏳ |
| Bookmark already bookmarked video | ❌ | ⏳ |
| Update non-owned comment | ❌ | ⏳ |
| Delete non-owned comment | ❌ | ⏳ |
| Reply to deleted comment | ❌ | ⏳ |
| Reply to non-existent comment | ❌ | ⏳ |
| Comment on non-existent video | ❌ | ⏳ |
| Duplicate report (same user+content) | ❌ | ⏳ |
| View within 30-min window | ❌ | ⏳ |
| View after 30-min window | ❌ | ⏳ |
| Anonymous view (no user_id) | ❌ | ⏳ |
| Update non-existent view | ❌ | ⏳ |
| Complete already completed view | ❌ | ⏳ |
| Share to invalid platform | ❌ | ⏳ |
| Internal share without recipient | ❌ | ⏳ |
| Comment exceeding max length | ❌ | ⏳ |
| Empty comment content | ❌ | ⏳ |
| SQL injection in comment | ❌ | ⏳ |
| XSS attempt in comment | ❌ | ⏳ |
| Get page beyond total pages | ❌ | ⏳ |
| Video with no interactions | ❌ | ⏳ |
| User with no activity | ❌ | ⏳ |
| Batch with all invalid IDs | ❌ | ⏳ |
| Batch with mix valid/invalid | ❌ | ⏳ |
| Very large batch (100+ items) | ❌ | ⏳ |
| Toggle operation rapid fire | ❌ | ⏳ |
| Soft deleted content access | ❌ | ⏳ |
| Report details > 500 chars | ❌ | ⏳ |
| Collection ID for bookmark | ❌ | ⏳ |

**Business Logic Edge Cases Progress:** 0/30 (0%)

---

## Database Verification Checklist

### **Constraints (10 scenarios)**

| Constraint | Table | Verified | Status |
|------------|-------|----------|--------|
| UNIQUE (user_id, video_id) | video_likes | ❌ | ⏳ |
| UNIQUE (user_id, video_id) | bookmarks | ❌ | ⏳ |
| UNIQUE (user_id, comment_id) | comment_likes | ❌ | ⏳ |
| FOREIGN KEY (parent_id) CASCADE | comments | ❌ | ⏳ |
| FOREIGN KEY (comment_id) CASCADE | comment_likes | ❌ | ⏳ |
| NOT NULL user_id | video_likes | ❌ | ⏳ |
| NOT NULL content | comments | ❌ | ⏳ |
| NOT NULL session_id | video_views | ❌ | ⏳ |
| DEFAULT false (is_deleted) | comments | ❌ | ⏳ |
| DEFAULT pending (status) | reports | ❌ | ⏳ |

**Constraints Progress:** 0/10 (0%)

---

### **Triggers (4 scenarios)**

| Trigger | Action | Verified | Status |
|---------|--------|----------|--------|
| comment_likes INSERT | Increment comments.like_count | ❌ | ⏳ |
| comment_likes DELETE | Decrement comments.like_count | ❌ | ⏳ |
| comments INSERT (with parent) | Increment parent.reply_count | ❌ | ⏳ |
| comments UPDATE (soft delete) | Decrement parent.reply_count | ❌ | ⏳ |

**Triggers Progress:** 0/4 (0%)

---

### **Indexes (12 scenarios)**

| Index | Table | Query Verified | Status |
|-------|-------|----------------|--------|
| idx_video_likes_video_id | video_likes | GetVideoLikes | ❌ | ⏳ |
| idx_video_likes_user_id | video_likes | GetUserLikes | ❌ | ⏳ |
| idx_comments_video_id | comments | GetVideoComments | ❌ | ⏳ |
| idx_comments_video_popular | comments | GetVideoComments (popular sort) | ❌ | ⏳ |
| idx_comments_parent_id | comments | GetCommentReplies | ❌ | ⏳ |
| idx_bookmarks_user_id | bookmarks | GetUserBookmarks | ❌ | ⏳ |
| idx_video_views_user_video | video_views | View deduplication query | ❌ | ⏳ |
| idx_video_events_video_id | video_events | Event queries by video | ❌ | ⏳ |
| idx_reports_content | reports | Report duplicate check | ❌ | ⏳ |
| idx_video_shares_platform | video_shares | Platform breakdown query | ❌ | ⏳ |
| Partition key | video_events | Check correct partition used | ❌ | ⏳ |
| EXPLAIN ANALYZE | All tables | Query performance check | ❌ | ⏳ |

**Indexes Progress:** 0/12 (0%)

---

## Race Condition Tests

| Scenario | Tested | Status |
|----------|--------|--------|
| Concurrent likes same video | ❌ | ⏳ |
| Concurrent unlikes same video | ❌ | ⏳ |
| Concurrent bookmark toggle | ❌ | ⏳ |
| Concurrent comment creation | ❌ | ⏳ |
| Delete parent + create reply | ❌ | ⏳ |
| View deduplication race | ❌ | ⏳ |
| Like count consistency | ❌ | ⏳ |
| Reply count consistency | ❌ | ⏳ |
| Rapid toggle (like/unlike/like) | ❌ | ⏳ |
| Concurrent batch events | ❌ | ⏳ |

**Race Condition Tests Progress:** 0/10 (0%)

---

## Performance Tests

| Test | Target | Actual | Status |
|------|--------|--------|--------|
| LikeVideo response time | < 100ms | - | ⏳ |
| CreateComment response time | < 150ms | - | ⏳ |
| GetVideoComments (1000 comments) | < 200ms | - | ⏳ |
| BatchTrackEvents (100 events) | < 500ms | - | ⏳ |
| GetVideoEngagementStats | < 100ms | - | ⏳ |
| Concurrent 100 views | Avg < 150ms | - | ⏳ |
| Pagination page 100 | < 300ms | - | ⏳ |
| BatchGetVideoInteractionStates (50 videos) | < 300ms | - | ⏳ |
| Database connection pool usage | > 80% | - | ⏳ |
| Redis cache hit rate | > 90% | - | ⏳ |

**Performance Tests Progress:** 0/10 (0%)

---

## Security Tests

| Test | Verified | Status |
|------|----------|--------|
| Missing X-User-ID header | ❌ | ⏳ |
| Invalid JWT token | ❌ | ⏳ |
| Expired JWT token | ❌ | ⏳ |
| Ownership verification (comments) | ❌ | ⏳ |
| Ownership verification (reports) | ❌ | ⏳ |
| SQL injection in content | ❌ | ⏳ |
| XSS in content | ❌ | ⏳ |
| CSRF protection | ❌ | ⏳ |
| Rate limiting (if implemented) | ❌ | ⏳ |
| Input sanitization | ❌ | ⏳ |

**Security Tests Progress:** 0/10 (0%)

---

## Integration Tests

| Integration | Tested | Status |
|-------------|--------|--------|
| Kafka event publishing | ❌ | ⏳ |
| Kafka unavailable fallback | ❌ | ⏳ |
| Redis view deduplication | ❌ | ⏳ |
| Redis unavailable fallback | ❌ | ⏳ |
| PostgreSQL transaction rollback | ❌ | ⏳ |
| Database connection pool | ❌ | ⏳ |
| Multi-table transactions | ❌ | ⏳ |
| Cascade deletes | ❌ | ⏳ |
| Trigger execution | ❌ | ⏳ |
| Partition creation (video_events) | ❌ | ⏳ |

**Integration Tests Progress:** 0/10 (0%)

---

## Test Files Created

| Category | File | Status |
|----------|------|--------|
| Unit Tests | tests/unit/like_test.go | ⏳ Pending |
| Unit Tests | tests/unit/comment_test.go | ⏳ Pending |
| Unit Tests | tests/unit/share_test.go | ⏳ Pending |
| Unit Tests | tests/unit/bookmark_test.go | ⏳ Pending |
| Unit Tests | tests/unit/report_test.go | ⏳ Pending |
| Unit Tests | tests/unit/view_test.go | ⏳ Pending |
| Unit Tests | tests/unit/event_test.go | ⏳ Pending |
| Unit Tests | tests/unit/analytics_test.go | ⏳ Pending |
| Integration | tests/integration/api_test.go | ⏳ Pending |
| Integration | tests/integration/database_test.go | ⏳ Pending |
| Integration | tests/integration/kafka_test.go | ⏳ Pending |
| Integration | tests/integration/redis_test.go | ⏳ Pending |
| E2E | tests/e2e/workflows_test.go | ⏳ Pending |
| Fixtures | tests/fixtures/test_data.sql | ⏳ Pending |
| Helpers | tests/helpers/test_helpers.go | ⏳ Pending |

**Test Files Progress:** 0/15 (0%)

---

## CI/CD Integration

| Task | Status |
|------|--------|
| GitHub Actions workflow | ⏳ Pending |
| Pre-commit hooks | ⏳ Pending |
| Coverage reports | ⏳ Pending |
| Test parallelization | ⏳ Pending |
| Docker test environment | ⏳ Pending |

---

## Documentation

| Document | Status |
|----------|--------|
| TEST_PLAN.md | ✅ Complete |
| TEST_COVERAGE_CHECKLIST.md | ✅ Complete |
| Test execution guide | ⏳ Pending |
| Troubleshooting guide | ⏳ Pending |

---

## Summary Statistics

```
Total Test Scenarios: ~200
- Unit Tests: 80 scenarios
- Integration Tests: 40 scenarios
- Edge Cases: 50 scenarios
- Performance Tests: 10 scenarios
- Security Tests: 10 scenarios
- Race Conditions: 10 scenarios

Current Progress: 0/200 (0%)
Target Completion: TBD
```

---

## Legend

- ✅ **Complete** - Test implemented and passing
- 🟡 **In Progress** - Test being written
- ⏳ **Pending** - Not started
- ❌ **Failed** - Test exists but failing
- ⚠️ **Skipped** - Intentionally skipped with reason

---

## Update Log

| Date | Updates | By |
|------|---------|-----|
| 2026-01-15 | Initial checklist created | Claude |

---

**Next Review Date:** TBD
