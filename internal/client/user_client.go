package client

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"vihi-interaction-service/internal/models"

	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/user/v1/userv1connect"
)

const serviceNameHeader = "X-Service-Name"
const serviceName = "interaction-service"

// UserClient calls the internal user service for batch user resolution.
type UserClient struct {
	client  userv1connect.InternalUserServiceClient
	timeout time.Duration
}

// NewUserClient creates a client for the user service at baseURL.
func NewUserClient(baseURL string, timeout time.Duration) *UserClient {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	httpClient := &http.Client{Timeout: timeout}
	client := userv1connect.NewInternalUserServiceClient(httpClient, baseURL, connect.WithGRPC())
	return &UserClient{client: client, timeout: timeout}
}

// BatchGetUserSummaries returns user summaries for the given IDs (e.g. for GetVideoLikes, Comment.User).
// Missing or invalid IDs are omitted from the map.
func (c *UserClient) BatchGetUserSummaries(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]*models.UserSummary, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(userIDs))
	seen := make(map[string]bool)
	for _, id := range userIDs {
		s := id.String()
		if !seen[s] {
			seen[s] = true
			ids = append(ids, s)
		}
	}
	req := connect.NewRequest(&userv1.GetUsersBatchRequest{Ids: ids})
	req.Header().Set(serviceNameHeader, serviceName)
	resp, err := c.client.GetUsersBatch(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("user service GetUsersBatch: %w", err)
	}
	result := make(map[uuid.UUID]*models.UserSummary, len(resp.Msg.Users))
	for _, u := range resp.Msg.Users {
		if u == nil || u.Id == "" {
			continue
		}
		id, err := uuid.Parse(u.Id)
		if err != nil {
			continue
		}
		displayName := strings.TrimSpace(u.FirstName + " " + u.LastName)
		if displayName == "" {
			displayName = u.Username
		}
		result[id] = &models.UserSummary{
			ID:          id,
			Username:    u.Username,
			DisplayName: displayName,
			AvatarURL:   u.AvatarUrl,
			IsVerified:  false, // PublicUser does not expose is_verified
		}
	}
	return result, nil
}
