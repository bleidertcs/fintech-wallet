package grpcclient

import (
	"context"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/port"
	userv1 "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1"
)

var _ port.UserProfileClient = (*UserProfileClient)(nil)

// UserProfileClient fetches user display names and emails from user-service via gRPC.
type UserProfileClient struct {
	client userv1.UserServiceClient
}

// NewUserProfileClient constructs a gRPC UserProfileClient.
func NewUserProfileClient(client userv1.UserServiceClient) *UserProfileClient {
	return &UserProfileClient{client: client}
}

func (c *UserProfileClient) GetUserProfile(ctx context.Context, userID int64) (*domain.UserProfile, error) {
	callCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	resp, err := c.client.GetUserById(callCtx, &userv1.GetUserByIdRequest{Id: userID})
	if err != nil {
		return nil, err
	}
	p := resp.GetProfile()
	return &domain.UserProfile{
		ID:    p.GetId(),
		Name:  p.GetName(),
		Email: p.GetEmail(),
	}, nil
}
