package handler

import (
	"context"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"vihi-interaction-service/internal/middleware"
	"vihi-interaction-service/internal/models"
	"vihi-interaction-service/internal/service"
	"vihi-interaction-service/pkg/errutil"

	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	interactionv1 "git.xsenth.com/neosenth/vihi-gen-go/interaction/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/interaction/v1/interactionv1connect"
)

// InteractionServiceHandler implements the InteractionService RPC handlers
type InteractionServiceHandler struct {
	svc        *service.InteractionService
	userClient UserResolver
}

// UserResolver resolves user IDs to summaries (e.g. for GetVideoLikes and Comment.User). May be nil.
type UserResolver interface {
	BatchGetUserSummaries(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]*models.UserSummary, error)
}

// NewInteractionServiceHandler creates a new interaction service handler.
// userClient is optional; if nil, GetVideoLikes and comments will return user_id only (no UserSummary).
func NewInteractionServiceHandler(svc *service.InteractionService, userClient UserResolver) *InteractionServiceHandler {
	return &InteractionServiceHandler{svc: svc, userClient: userClient}
}

// Ensure we implement the interface
var _ interactionv1connect.InteractionServiceHandler = (*InteractionServiceHandler)(nil)

// getUserIDFromContext extracts and validates user ID from context
func getUserIDFromContext(ctx context.Context) (uuid.UUID, error) {
	userIDStr := middleware.GetUserIDFromContext(ctx)
	if userIDStr == "" {
		return uuid.Nil, errutil.ErrUnauthorized
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return uuid.Nil, errutil.ErrUnauthorized
	}

	return userID, nil
}

// ==================== LIKE OPERATIONS ====================

func (h *InteractionServiceHandler) LikeVideo(
	ctx context.Context,
	req *connect.Request[interactionv1.LikeVideoRequest],
) (*connect.Response[interactionv1.LikeVideoResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	isLiked, likeCount, err := h.svc.LikeVideo(ctx, userID, videoID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.LikeVideoResponse{
		IsLiked:   isLiked,
		LikeCount: likeCount,
	}), nil
}

func (h *InteractionServiceHandler) UnlikeVideo(
	ctx context.Context,
	req *connect.Request[interactionv1.UnlikeVideoRequest],
) (*connect.Response[interactionv1.UnlikeVideoResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	likeCount, err := h.svc.UnlikeVideo(ctx, userID, videoID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.UnlikeVideoResponse{
		Success:   true,
		LikeCount: likeCount,
	}), nil
}

func (h *InteractionServiceHandler) IsVideoLiked(
	ctx context.Context,
	req *connect.Request[interactionv1.IsVideoLikedRequest],
) (*connect.Response[interactionv1.IsVideoLikedResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	isLiked, err := h.svc.IsVideoLiked(ctx, userID, videoID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.IsVideoLikedResponse{
		IsLiked: isLiked,
	}), nil
}

func (h *InteractionServiceHandler) GetVideoLikes(
	ctx context.Context,
	req *connect.Request[interactionv1.GetVideoLikesRequest],
) (*connect.Response[interactionv1.GetVideoLikesResponse], error) {
	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	userIDs, total, err := h.svc.GetVideoLikers(ctx, videoID, limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	users := make([]*interactionv1.UserSummary, len(userIDs))
	if h.userClient != nil && len(userIDs) > 0 {
		summaries, _ := h.userClient.BatchGetUserSummaries(ctx, userIDs)
		for i, id := range userIDs {
			if s, ok := summaries[id]; ok {
				users[i] = userSummaryToProto(s)
			} else {
				users[i] = &interactionv1.UserSummary{Id: id.String()}
			}
		}
	} else {
		for i, id := range userIDs {
			users[i] = &interactionv1.UserSummary{Id: id.String()}
		}
	}

	return connect.NewResponse(&interactionv1.GetVideoLikesResponse{
		Users:      users,
		TotalCount: total,
		Pagination: paginationResponse(limit, offset, total),
	}), nil
}

func (h *InteractionServiceHandler) GetUserLikes(
	ctx context.Context,
	req *connect.Request[interactionv1.GetUserLikesRequest],
) (*connect.Response[interactionv1.GetUserLikesResponse], error) {
	var userID uuid.UUID
	var err error

	if req.Msg.GetUserId() != "" {
		userID, err = uuid.Parse(req.Msg.GetUserId())
		if err != nil {
			return nil, errutil.NewInvalidArgumentError("invalid user_id")
		}
	} else {
		userID, err = getUserIDFromContext(ctx)
		if err != nil {
			return nil, errutil.ToConnectError(err)
		}
	}

	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	videos, total, err := h.svc.GetUserLikes(ctx, userID, limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	likedVideos := make([]*interactionv1.LikedVideo, len(videos))
	for i, v := range videos {
		likedVideos[i] = &interactionv1.LikedVideo{
			VideoId: v.VideoID.String(),
			LikedAt: v.LikedAt.Unix(),
		}
	}

	return connect.NewResponse(&interactionv1.GetUserLikesResponse{
		Videos:     likedVideos,
		Pagination: paginationResponse(limit, offset, total),
	}), nil
}

// ==================== COMMENT OPERATIONS ====================

func (h *InteractionServiceHandler) CreateComment(
	ctx context.Context,
	req *connect.Request[interactionv1.CreateCommentRequest],
) (*connect.Response[interactionv1.CreateCommentResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	var parentID *uuid.UUID
	if req.Msg.GetParentId() != "" {
		id, err := uuid.Parse(req.Msg.GetParentId())
		if err != nil {
			return nil, errutil.NewInvalidArgumentError("invalid parent_id")
		}
		parentID = &id
	}

	comment, err := h.svc.CreateComment(ctx, userID, videoID, req.Msg.GetContent(), parentID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.CreateCommentResponse{
		Comment: commentToProto(comment),
	}), nil
}

func (h *InteractionServiceHandler) UpdateComment(
	ctx context.Context,
	req *connect.Request[interactionv1.UpdateCommentRequest],
) (*connect.Response[interactionv1.UpdateCommentResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	commentID, err := uuid.Parse(req.Msg.GetCommentId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid comment_id")
	}

	comment, err := h.svc.UpdateComment(ctx, userID, commentID, req.Msg.GetContent())
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.UpdateCommentResponse{
		Comment: commentToProto(comment),
	}), nil
}

func (h *InteractionServiceHandler) DeleteComment(
	ctx context.Context,
	req *connect.Request[interactionv1.DeleteCommentRequest],
) (*connect.Response[interactionv1.DeleteCommentResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	commentID, err := uuid.Parse(req.Msg.GetCommentId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid comment_id")
	}

	commentCount, countDelta, err := h.svc.DeleteComment(ctx, userID, commentID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.DeleteCommentResponse{
		Success:      true,
		CommentCount: commentCount,
		CountDelta:   countDelta,
	}), nil
}

func (h *InteractionServiceHandler) GetVideoComments(
	ctx context.Context,
	req *connect.Request[interactionv1.GetVideoCommentsRequest],
) (*connect.Response[interactionv1.GetVideoCommentsResponse], error) {
	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	comments, total, err := h.svc.GetVideoComments(ctx, videoID, req.Msg.GetSortBy(), limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}
	totalVisibleCount, err := h.svc.GetVideoCommentCount(ctx, videoID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	h.attachCommentUsers(ctx, comments)

	protoComments := make([]*interactionv1.Comment, len(comments))
	for i, c := range comments {
		protoComments[i] = commentToProto(c)
	}

	return connect.NewResponse(&interactionv1.GetVideoCommentsResponse{
		Comments:          protoComments,
		TotalCount:        total,
		TotalVisibleCount: totalVisibleCount,
		Pagination:        paginationResponse(limit, offset, total),
	}), nil
}

func (h *InteractionServiceHandler) GetCommentReplies(
	ctx context.Context,
	req *connect.Request[interactionv1.GetCommentRepliesRequest],
) (*connect.Response[interactionv1.GetCommentRepliesResponse], error) {
	commentID, err := uuid.Parse(req.Msg.GetCommentId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid comment_id")
	}

	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	replies, total, err := h.svc.GetCommentReplies(ctx, commentID, limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	h.attachCommentUsers(ctx, replies)

	protoReplies := make([]*interactionv1.Comment, len(replies))
	for i, r := range replies {
		protoReplies[i] = commentToProto(r)
	}

	return connect.NewResponse(&interactionv1.GetCommentRepliesResponse{
		Replies:    protoReplies,
		TotalCount: total,
		Pagination: paginationResponse(limit, offset, total),
	}), nil
}

func (h *InteractionServiceHandler) LikeComment(
	ctx context.Context,
	req *connect.Request[interactionv1.LikeCommentRequest],
) (*connect.Response[interactionv1.LikeCommentResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	commentID, err := uuid.Parse(req.Msg.GetCommentId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid comment_id")
	}

	isLiked, likeCount, err := h.svc.LikeComment(ctx, userID, commentID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.LikeCommentResponse{
		IsLiked:   isLiked,
		LikeCount: likeCount,
	}), nil
}

func (h *InteractionServiceHandler) UnlikeComment(
	ctx context.Context,
	req *connect.Request[interactionv1.UnlikeCommentRequest],
) (*connect.Response[interactionv1.UnlikeCommentResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	commentID, err := uuid.Parse(req.Msg.GetCommentId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid comment_id")
	}

	likeCount, err := h.svc.UnlikeComment(ctx, userID, commentID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.UnlikeCommentResponse{
		Success:   true,
		LikeCount: likeCount,
	}), nil
}

// ==================== SHARE OPERATIONS ====================

func (h *InteractionServiceHandler) ShareVideo(
	ctx context.Context,
	req *connect.Request[interactionv1.ShareVideoRequest],
) (*connect.Response[interactionv1.ShareVideoResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	platform := platformToString(req.Msg.GetPlatform())

	var recipientID *uuid.UUID
	if req.Msg.GetRecipientUserId() != "" {
		id, err := uuid.Parse(req.Msg.GetRecipientUserId())
		if err == nil {
			recipientID = &id
		}
	}

	shareCount, err := h.svc.ShareVideo(ctx, userID, videoID, platform, recipientID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	// Generate share URL (would be configured)
	shareURL := "https://vihi.app/v/" + videoID.String()

	return connect.NewResponse(&interactionv1.ShareVideoResponse{
		Success:    true,
		ShareCount: shareCount,
		ShareUrl:   shareURL,
	}), nil
}

func (h *InteractionServiceHandler) GetVideoShares(
	ctx context.Context,
	req *connect.Request[interactionv1.GetVideoSharesRequest],
) (*connect.Response[interactionv1.GetVideoSharesResponse], error) {
	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	stats, err := h.svc.GetVideoShares(ctx, videoID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.GetVideoSharesResponse{
		TotalShares:       stats.TotalShares,
		PlatformBreakdown: stats.PlatformBreakdown,
	}), nil
}

// ==================== BOOKMARK OPERATIONS ====================

func (h *InteractionServiceHandler) BookmarkVideo(
	ctx context.Context,
	req *connect.Request[interactionv1.BookmarkVideoRequest],
) (*connect.Response[interactionv1.BookmarkVideoResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	var collectionID *uuid.UUID
	if req.Msg.GetCollectionId() != "" {
		id, err := uuid.Parse(req.Msg.GetCollectionId())
		if err == nil {
			collectionID = &id
		}
	}

	isBookmarked, bookmarkCount, err := h.svc.BookmarkVideo(ctx, userID, videoID, collectionID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.BookmarkVideoResponse{
		IsBookmarked:  isBookmarked,
		BookmarkCount: bookmarkCount,
	}), nil
}

func (h *InteractionServiceHandler) RemoveBookmark(
	ctx context.Context,
	req *connect.Request[interactionv1.RemoveBookmarkRequest],
) (*connect.Response[interactionv1.RemoveBookmarkResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	bookmarkCount, err := h.svc.RemoveBookmark(ctx, userID, videoID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.RemoveBookmarkResponse{
		Success:       true,
		BookmarkCount: bookmarkCount,
	}), nil
}

func (h *InteractionServiceHandler) IsVideoBookmarked(
	ctx context.Context,
	req *connect.Request[interactionv1.IsVideoBookmarkedRequest],
) (*connect.Response[interactionv1.IsVideoBookmarkedResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	isBookmarked, err := h.svc.IsVideoBookmarked(ctx, userID, videoID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.IsVideoBookmarkedResponse{
		IsBookmarked: isBookmarked,
	}), nil
}

func (h *InteractionServiceHandler) GetUserBookmarks(
	ctx context.Context,
	req *connect.Request[interactionv1.GetUserBookmarksRequest],
) (*connect.Response[interactionv1.GetUserBookmarksResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	var collectionID *uuid.UUID
	if req.Msg.GetCollectionId() != "" {
		id, err := uuid.Parse(req.Msg.GetCollectionId())
		if err == nil {
			collectionID = &id
		}
	}

	limit, offset := paginationFromRequest(req.Msg.GetPagination())

	bookmarks, total, err := h.svc.GetUserBookmarks(ctx, userID, collectionID, limit, offset)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	protoBookmarks := make([]*interactionv1.BookmarkedVideo, len(bookmarks))
	for i, b := range bookmarks {
		pb := &interactionv1.BookmarkedVideo{
			VideoId:      b.VideoID.String(),
			BookmarkedAt: b.BookmarkedAt.Unix(),
		}
		if b.CollectionID != nil {
			pb.CollectionId = b.CollectionID.String()
		}
		protoBookmarks[i] = pb
	}

	return connect.NewResponse(&interactionv1.GetUserBookmarksResponse{
		Videos:     protoBookmarks,
		Pagination: paginationResponse(limit, offset, total),
	}), nil
}

// ==================== REPORT OPERATIONS ====================

func (h *InteractionServiceHandler) ReportVideo(
	ctx context.Context,
	req *connect.Request[interactionv1.ReportVideoRequest],
) (*connect.Response[interactionv1.ReportVideoResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	reason := contentReportReasonToString(req.Msg.GetReason())

	reportID, err := h.svc.ReportVideo(ctx, userID, videoID, reason, req.Msg.GetDetails())
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.ReportVideoResponse{
		Success:  true,
		ReportId: reportID,
	}), nil
}

func (h *InteractionServiceHandler) ReportComment(
	ctx context.Context,
	req *connect.Request[interactionv1.ReportCommentRequest],
) (*connect.Response[interactionv1.ReportCommentResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	commentID, err := uuid.Parse(req.Msg.GetCommentId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid comment_id")
	}

	reason := contentReportReasonToString(req.Msg.GetReason())

	reportID, err := h.svc.ReportComment(ctx, userID, commentID, reason, req.Msg.GetDetails())
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.ReportCommentResponse{
		Success:  true,
		ReportId: reportID,
	}), nil
}

func (h *InteractionServiceHandler) ReportUser(
	ctx context.Context,
	req *connect.Request[interactionv1.ReportUserRequest],
) (*connect.Response[interactionv1.ReportUserResponse], error) {

	// Get reporter from auth context
	reporterID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	// Parse reported user ID
	targetID, err := uuid.Parse(req.Msg.GetUserId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid user_id")
	}

	// Convert enum reason -> string
	reason := userReportReasonToString(req.Msg.GetReason())

	// Call service (service will check duplicate + insert)
	reportID, err := h.svc.ReportUser(
		ctx,
		reporterID,
		targetID,
		reason,
		req.Msg.GetDetails(),
	)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	resp := &interactionv1.ReportUserResponse{
		Success:  true,
		ReportId: reportID,
	}

	return connect.NewResponse(resp), nil
}

// ==================== VIEW TRACKING ====================

func (h *InteractionServiceHandler) TrackVideoView(
	ctx context.Context,
	req *connect.Request[interactionv1.TrackVideoViewRequest],
) (*connect.Response[interactionv1.TrackVideoViewResponse], error) {
	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	var userID *uuid.UUID
	if id, err := getUserIDFromContext(ctx); err == nil {
		userID = &id
	}

	var referrerVideoID *uuid.UUID
	if req.Msg.GetReferrerVideoId() != "" {
		id, err := uuid.Parse(req.Msg.GetReferrerVideoId())
		if err == nil {
			referrerVideoID = &id
		}
	}

	input := service.TrackVideoViewInput{
		VideoID:         videoID,
		UserID:          userID,
		SessionID:       req.Msg.GetSessionId(),
		Source:          req.Msg.GetSource(),
		ReferrerVideoID: referrerVideoID,
	}

	output, err := h.svc.TrackVideoView(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.TrackVideoViewResponse{
		ViewId:    output.ViewID.String(),
		IsNewView: output.IsNewView,
	}), nil
}

func (h *InteractionServiceHandler) UpdateViewProgress(
	ctx context.Context,
	req *connect.Request[interactionv1.UpdateViewProgressRequest],
) (*connect.Response[interactionv1.UpdateViewProgressResponse], error) {
	viewID, err := uuid.Parse(req.Msg.GetViewId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid view_id")
	}

	input := service.UpdateViewProgressInput{
		ViewID:          viewID,
		WatchTimeMs:     req.Msg.GetWatchTimeMs(),
		VideoDurationMs: req.Msg.GetVideoDurationMs(),
		WatchPercentage: req.Msg.GetWatchPercentage(),
		IsSoundOn:       req.Msg.GetIsSoundOn(),
		IsFullscreen:    req.Msg.GetIsFullscreen(),
	}

	if err := h.svc.UpdateViewProgress(ctx, input); err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.UpdateViewProgressResponse{
		Success: true,
	}), nil
}

func (h *InteractionServiceHandler) CompleteViewSession(
	ctx context.Context,
	req *connect.Request[interactionv1.CompleteViewSessionRequest],
) (*connect.Response[interactionv1.CompleteViewSessionResponse], error) {
	viewID, err := uuid.Parse(req.Msg.GetViewId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid view_id")
	}

	input := service.CompleteViewSessionInput{
		ViewID:            viewID,
		FinalWatchTimeMs:  req.Msg.GetFinalWatchTimeMs(),
		FinalWatchPercent: req.Msg.GetFinalWatchPercentage(),
		ReplayCount:       req.Msg.GetReplayCount(),
		LoopCount:         req.Msg.GetLoopCount(),
		ExitReason:        exitReasonToString(req.Msg.GetExitReason()),
	}

	if err := h.svc.CompleteViewSession(ctx, input); err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.CompleteViewSessionResponse{
		Success: true,
	}), nil
}

// ==================== BEHAVIORAL EVENT TRACKING ====================

func (h *InteractionServiceHandler) TrackVideoEvent(
	ctx context.Context,
	req *connect.Request[interactionv1.TrackVideoEventRequest],
) (*connect.Response[interactionv1.TrackVideoEventResponse], error) {
	event := req.Msg.GetEvent()
	if event == nil {
		return nil, errutil.NewInvalidArgumentError("event is required")
	}

	videoID, err := uuid.Parse(event.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	var userID *uuid.UUID
	if id, err := getUserIDFromContext(ctx); err == nil {
		userID = &id
	}

	input := service.TrackVideoEventInput{
		VideoID:         videoID,
		UserID:          userID,
		SessionID:       req.Msg.GetSessionId(),
		EventType:       eventTypeToString(event.GetEventType()),
		VideoPositionMs: event.GetVideoPositionMs(),
		ClientTimestamp: time.UnixMilli(event.GetTimestamp()),
		Metadata:        event.GetMetadata(),
	}

	if err := h.svc.TrackVideoEvent(ctx, input); err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.TrackVideoEventResponse{
		Success: true,
	}), nil
}

func (h *InteractionServiceHandler) BatchTrackEvents(
	ctx context.Context,
	req *connect.Request[interactionv1.BatchTrackEventsRequest],
) (*connect.Response[interactionv1.BatchTrackEventsResponse], error) {
	var userID *uuid.UUID
	if id, err := getUserIDFromContext(ctx); err == nil {
		userID = &id
	}

	events := make([]service.TrackVideoEventInput, 0, len(req.Msg.GetEvents()))
	for _, e := range req.Msg.GetEvents() {
		videoID, err := uuid.Parse(e.GetVideoId())
		if err != nil {
			continue
		}

		events = append(events, service.TrackVideoEventInput{
			VideoID:         videoID,
			UserID:          userID,
			SessionID:       req.Msg.GetSessionId(),
			EventType:       eventTypeToString(e.GetEventType()),
			VideoPositionMs: e.GetVideoPositionMs(),
			ClientTimestamp: time.UnixMilli(e.GetTimestamp()),
			Metadata:        e.GetMetadata(),
		})
	}

	input := service.BatchTrackEventsInput{
		Events:    events,
		SessionID: req.Msg.GetSessionId(),
	}

	accepted, rejected, err := h.svc.BatchTrackEvents(ctx, input)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.BatchTrackEventsResponse{
		AcceptedCount: int32(accepted),
		RejectedCount: int32(rejected),
	}), nil
}

// ==================== ANALYTICS ====================

func (h *InteractionServiceHandler) GetVideoInteractionState(
	ctx context.Context,
	req *connect.Request[interactionv1.GetVideoInteractionStateRequest],
) (*connect.Response[interactionv1.GetVideoInteractionStateResponse], error) {
	userID, err := getUserIDFromContext(ctx)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	state, err := h.svc.GetVideoInteractionState(ctx, userID, videoID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.GetVideoInteractionStateResponse{
		IsLiked:            state.IsLiked,
		IsBookmarked:       state.IsBookmarked,
		IsFollowingCreator: state.IsFollowingCreator,
		HasCommented:       state.HasCommented,
		IsCommented:        state.HasCommented,
		LikeCount:          state.LikeCount,
		CommentCount:       state.CommentCount,
		ShareCount:         state.ShareCount,
		BookmarkCount:      state.BookmarkCount,
		ViewCount:          state.ViewCount,
	}), nil
}

func (h *InteractionServiceHandler) GetVideoEngagementStats(
	ctx context.Context,
	req *connect.Request[interactionv1.GetVideoEngagementStatsRequest],
) (*connect.Response[interactionv1.GetVideoEngagementStatsResponse], error) {
	videoID, err := uuid.Parse(req.Msg.GetVideoId())
	if err != nil {
		return nil, errutil.NewInvalidArgumentError("invalid video_id")
	}

	stats, err := h.svc.GetVideoEngagementStats(ctx, videoID)
	if err != nil {
		return nil, errutil.ToConnectError(err)
	}

	return connect.NewResponse(&interactionv1.GetVideoEngagementStatsResponse{
		ViewCount:          stats.ViewCount,
		UniqueViewers:      stats.UniqueViewers,
		AvgWatchPercentage: stats.AvgWatchPercentage,
		CompletionRate:     stats.CompletionRate,
		TotalWatchTimeMs:   stats.TotalWatchTimeMs,
		ReplayCount:        stats.ReplayCount,
		SkipCount:          stats.SkipCount,
		LikeCount:          stats.LikeCount,
		CommentCount:       stats.CommentCount,
		ShareCount:         stats.ShareCount,
		BookmarkCount:      stats.BookmarkCount,
		EngagementRate:     stats.EngagementRate,
	}), nil
}

// ==================== HELPER FUNCTIONS ====================

func commentToProto(c *models.Comment) *interactionv1.Comment {
	if c == nil {
		return nil
	}

	proto := &interactionv1.Comment{
		Id:             c.ID.String(),
		VideoId:        c.VideoID.String(),
		UserId:         c.UserID.String(),
		Content:        c.Content,
		LikeCount:      c.LikeCount,
		ReplyCount:     c.ReplyCount,
		IsLiked:        c.IsLiked,
		IsPinned:       c.IsPinned,
		IsCreatorLiked: c.IsCreatorLiked,
		IsDeleted:      c.IsDeleted,
		CreatedAt:      c.CreatedAt.Unix(),
		UpdatedAt:      c.UpdatedAt.Unix(),
	}

	if c.ParentID != nil {
		proto.ParentId = c.ParentID.String()
	}

	if c.User != nil {
		proto.User = userSummaryToProto(c.User)
	}

	return proto
}

func userSummaryToProto(s *models.UserSummary) *interactionv1.UserSummary {
	if s == nil {
		return nil
	}
	return &interactionv1.UserSummary{
		Id:          s.ID.String(),
		Username:    s.Username,
		DisplayName: s.DisplayName,
		AvatarUrl:   s.AvatarURL,
		IsVerified:  s.IsVerified,
	}
}

// attachCommentUsers resolves User for each comment via user service when userClient is set.
func (h *InteractionServiceHandler) attachCommentUsers(ctx context.Context, comments []*models.Comment) {
	if h.userClient == nil || len(comments) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(comments))
	seen := make(map[uuid.UUID]bool)
	for _, c := range comments {
		if !seen[c.UserID] {
			seen[c.UserID] = true
			ids = append(ids, c.UserID)
		}
	}
	summaries, err := h.userClient.BatchGetUserSummaries(ctx, ids)
	if err != nil {
		return
	}
	for _, c := range comments {
		if s, ok := summaries[c.UserID]; ok {
			c.User = s
		}
	}
}

func paginationFromRequest(p *commonv1.PaginationRequest) (int, int) {
	if p == nil {
		return 20, 0
	}
	limit := int(p.GetPageSize())
	if limit <= 0 {
		limit = 20
	}
	offset := int((p.GetPage() - 1) * int32(limit))
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func paginationResponse(limit, offset int, total int64) *commonv1.PaginationResponse {
	page := int32(1)
	if limit > 0 {
		page = int32(offset/limit) + 1
	}
	totalPages := int32(1)
	if limit > 0 && total > 0 {
		totalPages = int32((total + int64(limit) - 1) / int64(limit))
	}

	return &commonv1.PaginationResponse{
		TotalItems:  total,
		Page:        page,
		PageSize:    int32(limit),
		TotalPages:  totalPages,
		HasNext:     int64(page) < int64(totalPages),
		HasPrevious: page > 1,
	}
}

func platformToString(p interactionv1.SharePlatform) string {
	switch p {
	case interactionv1.SharePlatform_SHARE_PLATFORM_INTERNAL:
		return "internal"
	case interactionv1.SharePlatform_SHARE_PLATFORM_COPY_LINK:
		return "copy_link"
	case interactionv1.SharePlatform_SHARE_PLATFORM_WHATSAPP:
		return "whatsapp"
	case interactionv1.SharePlatform_SHARE_PLATFORM_INSTAGRAM:
		return "instagram"
	case interactionv1.SharePlatform_SHARE_PLATFORM_TWITTER:
		return "twitter"
	case interactionv1.SharePlatform_SHARE_PLATFORM_FACEBOOK:
		return "facebook"
	case interactionv1.SharePlatform_SHARE_PLATFORM_TELEGRAM:
		return "telegram"
	case interactionv1.SharePlatform_SHARE_PLATFORM_SNAPCHAT:
		return "snapchat"
	case interactionv1.SharePlatform_SHARE_PLATFORM_SMS:
		return "sms"
	case interactionv1.SharePlatform_SHARE_PLATFORM_EMAIL:
		return "email"
	default:
		return "other"
	}
}

func contentReportReasonToString(r interactionv1.ContentReportReason) string {
	switch r {
	case interactionv1.ContentReportReason_CONTENT_REPORT_REASON_FAKE_OR_MISLEADING:
		return "fake_or_misleading"
	case interactionv1.ContentReportReason_CONTENT_REPORT_REASON_SCAM_OR_FRAUD_ATTEMPT:
		return "scam_or_fraud_attempt"
	case interactionv1.ContentReportReason_CONTENT_REPORT_REASON_INAPPROPRIATE_OR_OFFENSIVE_CONTENT:
		return "inappropriate_or_offensive_content"
	case interactionv1.ContentReportReason_CONTENT_REPORT_REASON_DANGEROUS_OR_ILLEGAL_ACTIVITY:
		return "dangerous_or_illegal_activity"
	case interactionv1.ContentReportReason_CONTENT_REPORT_REASON_HARASSMENT_OR_ABUSIVE_LANGUAGE:
		return "harassment_or_abusive_language"
	case interactionv1.ContentReportReason_CONTENT_REPORT_REASON_NUDITY_OR_SEXUAL_ACTIVITY:
		return "nudity_or_sexual_activity"
	case interactionv1.ContentReportReason_CONTENT_REPORT_REASON_PRIVACY_VIOLATION:
		return "privacy_violation"
	case interactionv1.ContentReportReason_CONTENT_REPORT_REASON_OTHER:
		return "other"
	default:
		return ""
	}
}

func userReportReasonToString(r interactionv1.UserReportReason) string {
	switch r {
	case interactionv1.UserReportReason_USER_REPORT_REASON_FAKE:
		return "fake"
	case interactionv1.UserReportReason_USER_REPORT_REASON_SCAM:
		return "scam"
	case interactionv1.UserReportReason_USER_REPORT_REASON_MISLEADING:
		return "misleading"
	case interactionv1.UserReportReason_USER_REPORT_REASON_HARASSMENT:
		return "harassment"
	case interactionv1.UserReportReason_USER_REPORT_REASON_SPAM:
		return "spam"
	case interactionv1.UserReportReason_USER_REPORT_REASON_ILLEGAL:
		return "illegal"
	case interactionv1.UserReportReason_USER_REPORT_REASON_SUSPICIOUS:
		return "suspicious"
	case interactionv1.UserReportReason_USER_REPORT_REASON_OTHER:
		return "other"
	default:
		return ""
	}
}

func exitReasonToString(r interactionv1.VideoExitReason) string {
	switch r {
	case interactionv1.VideoExitReason_VIDEO_EXIT_REASON_SCROLL_NEXT:
		return "scroll_next"
	case interactionv1.VideoExitReason_VIDEO_EXIT_REASON_SCROLL_PREV:
		return "scroll_prev"
	case interactionv1.VideoExitReason_VIDEO_EXIT_REASON_BACK:
		return "back"
	case interactionv1.VideoExitReason_VIDEO_EXIT_REASON_PROFILE_TAP:
		return "profile_tap"
	case interactionv1.VideoExitReason_VIDEO_EXIT_REASON_EXTERNAL:
		return "external"
	case interactionv1.VideoExitReason_VIDEO_EXIT_REASON_APP_BACKGROUND:
		return "app_background"
	default:
		return "other"
	}
}

func eventTypeToString(e interactionv1.VideoEventType) string {
	switch e {
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_PLAY:
		return "play"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_PAUSE:
		return "pause"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_RESUME:
		return "resume"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_SEEK:
		return "seek"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_REPLAY:
		return "replay"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_SKIP:
		return "skip"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_COMPLETE:
		return "complete"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_SOUND_ON:
		return "sound_on"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_SOUND_OFF:
		return "sound_off"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_FULLSCREEN_ENTER:
		return "fullscreen_enter"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_FULLSCREEN_EXIT:
		return "fullscreen_exit"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_SHARE_INTENT:
		return "share_intent"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_COMMENT_OPEN:
		return "comment_open"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_PROFILE_TAP:
		return "profile_tap"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_HASHTAG_TAP:
		return "hashtag_tap"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_SOUND_TAP:
		return "sound_tap"
	case interactionv1.VideoEventType_VIDEO_EVENT_TYPE_LOOP:
		return "loop"
	default:
		return "unknown"
	}
}
