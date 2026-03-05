package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"vihi-interaction-service/internal/repository"
	"vihi-interaction-service/internal/service"
	natspkg "vihi-interaction-service/pkg/nats"
)

// LikeServiceTestSuite tests Like functionality with real database
type LikeServiceTestSuite struct {
	suite.Suite
	db             *sqlx.DB
	service        *service.InteractionService
	likeRepo       *repository.LikeRepository
	testUserID     uuid.UUID
	testVideoID    uuid.UUID
	anotherUserID  uuid.UUID
	anotherVideoID uuid.UUID
}

// SetupSuite runs once before all tests
func (suite *LikeServiceTestSuite) SetupSuite() {
	// Connect to test database
	dbURL := getTestDatabaseURL()
	db, err := sqlx.Connect("postgres", dbURL)
	require.NoError(suite.T(), err)
	suite.db = db

	// Create repositories
	suite.likeRepo = repository.NewLikeRepository(db)
	commentRepo := repository.NewCommentRepository(db)
	shareRepo := repository.NewShareRepository(db)
	bookmarkRepo := repository.NewBookmarkRepository(db)
	viewRepo := repository.NewViewRepository(db)
	eventRepo := repository.NewEventRepository(db)
	reportRepo := repository.NewReportRepository(db)
	statsRepo := repository.NewStatsRepository(db)
	flagsRepo := repository.NewInteractionFlagsRepository(db)

	// Create Redis client (can be nil for these tests)
	redisClient := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
		DB:   1,
	})

	// Create NATS publisher (use nil for tests to avoid NATS server dependency)
	var natsPublisher *natspkg.Publisher

	// Create service
	suite.service = service.NewInteractionService(
		service.DefaultConfig(),
		redisClient,
		natsPublisher,
		suite.likeRepo,
		commentRepo,
		shareRepo,
		bookmarkRepo,
		viewRepo,
		eventRepo,
		reportRepo,
		statsRepo,
		flagsRepo,
	)

	// Create test data
	suite.testUserID = uuid.New()
	suite.testVideoID = uuid.New()
	suite.anotherUserID = uuid.New()
	suite.anotherVideoID = uuid.New()
}

// TearDownSuite runs once after all tests
func (suite *LikeServiceTestSuite) TearDownSuite() {
	suite.db.Close()
}

// SetupTest runs before each test
func (suite *LikeServiceTestSuite) SetupTest() {
	// Clear likes table for clean state
	_, err := suite.db.Exec("DELETE FROM video_likes")
	require.NoError(suite.T(), err)
}

// TestLikeVideo_Success tests successful like operation
func (suite *LikeServiceTestSuite) TestLikeVideo_Success() {
	ctx := context.Background()

	// Act - Like video
	isLiked, count, err := suite.service.LikeVideo(ctx, suite.testUserID, suite.testVideoID)

	// Assert service response
	assert.NoError(suite.T(), err)
	assert.True(suite.T(), isLiked, "Video should be liked")
	assert.Equal(suite.T(), int64(1), count, "Like count should be 1")

	// Verify database state
	var dbCount int
	err = suite.db.Get(&dbCount,
		"SELECT COUNT(*) FROM video_likes WHERE user_id = $1 AND video_id = $2",
		suite.testUserID, suite.testVideoID)
	require.NoError(suite.T(), err)
	assert.Equal(suite.T(), 1, dbCount, "Should have exactly one like record in database")

	// Verify created_at timestamp is set
	var createdAt time.Time
	err = suite.db.Get(&createdAt,
		"SELECT created_at FROM video_likes WHERE user_id = $1 AND video_id = $2",
		suite.testUserID, suite.testVideoID)
	require.NoError(suite.T(), err)
	assert.WithinDuration(suite.T(), time.Now(), createdAt, 5*time.Second,
		"created_at should be recent")
}

// TestLikeVideo_Toggle_ToUnlike tests toggle behavior (like → unlike)
func (suite *LikeServiceTestSuite) TestLikeVideo_Toggle_ToUnlike() {
	ctx := context.Background()

	// Arrange - Create initial like
	_, _, err := suite.service.LikeVideo(ctx, suite.testUserID, suite.testVideoID)
	require.NoError(suite.T(), err)

	// Verify initial state
	isLiked, err := suite.service.IsVideoLiked(ctx, suite.testUserID, suite.testVideoID)
	require.NoError(suite.T(), err)
	assert.True(suite.T(), isLiked, "Video should be liked initially")

	// Act - Like again (should toggle to unlike)
	isLiked, count, err := suite.service.LikeVideo(ctx, suite.testUserID, suite.testVideoID)

	// Assert
	assert.NoError(suite.T(), err)
	assert.False(suite.T(), isLiked, "Video should be unliked after toggle")
	assert.Equal(suite.T(), int64(0), count, "Like count should be 0")

	// Verify database - record should be deleted
	var dbCount int
	suite.db.Get(&dbCount,
		"SELECT COUNT(*) FROM video_likes WHERE user_id = $1 AND video_id = $2",
		suite.testUserID, suite.testVideoID)
	assert.Equal(suite.T(), 0, dbCount, "Like record should be deleted from database")
}

// TestLikeVideo_Toggle_MultipleUsers tests multiple users liking same video
func (suite *LikeServiceTestSuite) TestLikeVideo_MultipleUsers() {
	ctx := context.Background()

	// User 1 likes video
	isLiked1, count1, err := suite.service.LikeVideo(ctx, suite.testUserID, suite.testVideoID)
	assert.NoError(suite.T(), err)
	assert.True(suite.T(), isLiked1)
	assert.Equal(suite.T(), int64(1), count1)

	// User 2 likes same video
	isLiked2, count2, err := suite.service.LikeVideo(ctx, suite.anotherUserID, suite.testVideoID)
	assert.NoError(suite.T(), err)
	assert.True(suite.T(), isLiked2)
	assert.Equal(suite.T(), int64(2), count2, "Count should be 2 with two users")

	// Verify database has 2 records
	var dbCount int
	suite.db.Get(&dbCount, "SELECT COUNT(*) FROM video_likes WHERE video_id = $1", suite.testVideoID)
	assert.Equal(suite.T(), 2, dbCount)
}

// TestLikeVideo_UniqueConstraint tests database constraint enforcement
func (suite *LikeServiceTestSuite) TestLikeVideo_UniqueConstraint() {
	// Insert first like directly to database
	likeID := uuid.New()
	_, err := suite.db.Exec(
		"INSERT INTO video_likes (id, user_id, video_id) VALUES ($1, $2, $3)",
		likeID, suite.testUserID, suite.testVideoID,
	)
	require.NoError(suite.T(), err)

	// Try to insert duplicate (should fail with unique constraint)
	_, err = suite.db.Exec(
		"INSERT INTO video_likes (id, user_id, video_id) VALUES ($1, $2, $3)",
		uuid.New(), suite.testUserID, suite.testVideoID,
	)

	// Assert constraint violation error
	assert.Error(suite.T(), err)
	assert.Contains(suite.T(), err.Error(), "unique_user_video_like",
		"Should get unique constraint error")
}

// TestUnlikeVideo_Success tests explicit unlike
func (suite *LikeServiceTestSuite) TestUnlikeVideo_Success() {
	ctx := context.Background()

	// Arrange - Like video first
	_, _, err := suite.service.LikeVideo(ctx, suite.testUserID, suite.testVideoID)
	require.NoError(suite.T(), err)

	// Act - Unlike video
	count, err := suite.service.UnlikeVideo(ctx, suite.testUserID, suite.testVideoID)

	// Assert
	assert.NoError(suite.T(), err)
	assert.Equal(suite.T(), int64(0), count)

	// Verify database
	var dbCount int
	suite.db.Get(&dbCount,
		"SELECT COUNT(*) FROM video_likes WHERE user_id = $1 AND video_id = $2",
		suite.testUserID, suite.testVideoID)
	assert.Equal(suite.T(), 0, dbCount)
}

// TestUnlikeVideo_Idempotent tests idempotent behavior
func (suite *LikeServiceTestSuite) TestUnlikeVideo_Idempotent() {
	ctx := context.Background()

	// Unlike a video that was never liked (should not error)
	count, err := suite.service.UnlikeVideo(ctx, suite.testUserID, suite.testVideoID)

	assert.NoError(suite.T(), err, "Unlike should be idempotent")
	assert.Equal(suite.T(), int64(0), count)
}

// TestIsVideoLiked_True tests checking liked status
func (suite *LikeServiceTestSuite) TestIsVideoLiked_True() {
	ctx := context.Background()

	// Arrange - Like video
	_, _, err := suite.service.LikeVideo(ctx, suite.testUserID, suite.testVideoID)
	require.NoError(suite.T(), err)

	// Act
	isLiked, err := suite.service.IsVideoLiked(ctx, suite.testUserID, suite.testVideoID)

	// Assert
	assert.NoError(suite.T(), err)
	assert.True(suite.T(), isLiked)
}

// TestIsVideoLiked_False tests checking unliked status
func (suite *LikeServiceTestSuite) TestIsVideoLiked_False() {
	ctx := context.Background()

	// Act - Check video that was never liked
	isLiked, err := suite.service.IsVideoLiked(ctx, suite.testUserID, suite.testVideoID)

	// Assert
	assert.NoError(suite.T(), err)
	assert.False(suite.T(), isLiked)
}

// TestGetVideoLikers_Success tests getting users who liked a video
func (suite *LikeServiceTestSuite) TestGetVideoLikers_Success() {
	ctx := context.Background()

	// Arrange - Create 3 likes from different users
	users := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	for _, userID := range users {
		_, _, err := suite.service.LikeVideo(ctx, userID, suite.testVideoID)
		require.NoError(suite.T(), err)
	}

	// Act
	likers, total, err := suite.service.GetVideoLikers(ctx, suite.testVideoID, 20, 0)

	// Assert
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), likers, 3, "Should return 3 likers")
	assert.Equal(suite.T(), int64(3), total, "Total should be 3")
}

// TestGetVideoLikers_Pagination tests pagination
func (suite *LikeServiceTestSuite) TestGetVideoLikers_Pagination() {
	ctx := context.Background()

	// Arrange - Create 25 likes
	for i := 0; i < 25; i++ {
		userID := uuid.New()
		_, _, err := suite.service.LikeVideo(ctx, userID, suite.testVideoID)
		require.NoError(suite.T(), err)
		time.Sleep(1 * time.Millisecond) // Ensure different timestamps
	}

	// Act - Get first page (10 items)
	page1, total, err := suite.service.GetVideoLikers(ctx, suite.testVideoID, 10, 0)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), page1, 10)
	assert.Equal(suite.T(), int64(25), total)

	// Act - Get second page
	page2, _, err := suite.service.GetVideoLikers(ctx, suite.testVideoID, 10, 10)
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), page2, 10)

	// Verify no overlap
	for _, id1 := range page1 {
		for _, id2 := range page2 {
			assert.NotEqual(suite.T(), id1, id2, "Pages should not overlap")
		}
	}
}

// TestGetVideoLikers_EmptyResult tests video with no likes
func (suite *LikeServiceTestSuite) TestGetVideoLikers_EmptyResult() {
	ctx := context.Background()

	// Act - Get likers for video with no likes
	likers, total, err := suite.service.GetVideoLikers(ctx, suite.testVideoID, 20, 0)

	// Assert
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), likers, "Should return empty list")
	assert.Equal(suite.T(), int64(0), total)
}

// TestGetUserLikes_Success tests getting videos liked by user
func (suite *LikeServiceTestSuite) TestGetUserLikes_Success() {
	ctx := context.Background()

	// Arrange - User likes 3 videos
	videos := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	for _, videoID := range videos {
		_, _, err := suite.service.LikeVideo(ctx, suite.testUserID, videoID)
		require.NoError(suite.T(), err)
		time.Sleep(1 * time.Millisecond)
	}

	// Act
	likedVideos, total, err := suite.service.GetUserLikes(ctx, suite.testUserID, 20, 0)

	// Assert
	assert.NoError(suite.T(), err)
	assert.Len(suite.T(), likedVideos, 3)
	assert.Equal(suite.T(), int64(3), total)

	// Verify order (most recent first)
	assert.True(suite.T(), likedVideos[0].LikedAt.After(likedVideos[1].LikedAt))
	assert.True(suite.T(), likedVideos[1].LikedAt.After(likedVideos[2].LikedAt))
}

// TestGetUserLikes_NoLikes tests user with no likes
func (suite *LikeServiceTestSuite) TestGetUserLikes_NoLikes() {
	ctx := context.Background()

	// Act
	likedVideos, total, err := suite.service.GetUserLikes(ctx, suite.testUserID, 20, 0)

	// Assert
	assert.NoError(suite.T(), err)
	assert.Empty(suite.T(), likedVideos)
	assert.Equal(suite.T(), int64(0), total)
}

// Run the test suite
func TestLikeServiceTestSuite(t *testing.T) {
	suite.Run(t, new(LikeServiceTestSuite))
}
