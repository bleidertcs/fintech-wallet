package grpcclient

import (
	"context"
	"fmt"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	userv1 "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1"
)

var _ port.UserProfileClient = (*UserProfileClient)(nil)

// UserProfileClient provisions user profiles synchronously via gRPC in user-service.
type UserProfileClient struct {
	client userv1.UserServiceClient
}

// NewUserProfileClient constructs a gRPC UserProfileClient.
func NewUserProfileClient(client userv1.UserServiceClient) *UserProfileClient {
	return &UserProfileClient{client: client}
}

func (c *UserProfileClient) CreateUserProfile(ctx context.Context, _ int64, name, email string) error {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// SDD INV-04: default registration balance is 10000.00 VES.
	_, err := c.client.CreateUserProfile(callCtx, &userv1.CreateUserProfileRequest{
		Name:           name,
		Email:          email,
		InitialBalance: "10000.00",
		DailyLimit:     "50000.00",
		Currency:       "VES",
	})
	if err != nil {
		return fmt.Errorf("calling user-service CreateUserProfile: %w", err)
	}
	return nil
}
