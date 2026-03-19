package client

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"

	videov1 "git.xsenth.com/neosenth/vihi-gen-go/video/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/video/v1/videov1connect"
)

// VideoClient calls InternalVideoService for playback URLs (thumbnails on notification events).
type VideoClient struct {
	client  videov1connect.InternalVideoServiceClient
	timeout time.Duration
}

// NewVideoClient creates a client for InternalVideoService at baseURL.
func NewVideoClient(baseURL string, timeout time.Duration) *VideoClient {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	httpClient := &http.Client{Timeout: timeout}
	client := videov1connect.NewInternalVideoServiceClient(httpClient, baseURL, connect.WithGRPC())
	return &VideoClient{client: client, timeout: timeout}
}

// BatchGetPlaybackURLs returns thumbnail_url (and HLS) per video_id for ready, public videos.
func (c *VideoClient) BatchGetPlaybackURLs(ctx context.Context, videoIDs []string) (map[string]*videov1.VideoPlaybackInfo, error) {
	if len(videoIDs) == 0 {
		return nil, nil
	}
	req := connect.NewRequest(&videov1.BatchGetPlaybackURLsRequest{VideoIds: videoIDs})
	req.Header().Set(serviceNameHeader, serviceName)
	resp, err := c.client.BatchGetPlaybackURLs(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("InternalVideoService BatchGetPlaybackURLs: %w", err)
	}
	out := make(map[string]*videov1.VideoPlaybackInfo, len(resp.Msg.Entries))
	for _, e := range resp.Msg.Entries {
		if e != nil && e.VideoId != "" {
			out[e.VideoId] = e
		}
	}
	return out, nil
}

// ThumbnailURL returns the thumbnail URL for a single video ID, or "" if unavailable.
func (c *VideoClient) ThumbnailURL(ctx context.Context, videoID string) (string, error) {
	videoID = strings.TrimSpace(videoID)
	if videoID == "" {
		return "", nil
	}
	m, err := c.BatchGetPlaybackURLs(ctx, []string{videoID})
	if err != nil {
		return "", err
	}
	if info := m[videoID]; info != nil {
		return strings.TrimSpace(info.ThumbnailUrl), nil
	}
	return "", nil
}
