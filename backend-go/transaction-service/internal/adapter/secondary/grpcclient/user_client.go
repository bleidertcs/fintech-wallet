package grpcclient

import (
	"context"
	"fmt"

	userv1 "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// UserClient implements port.UserServiceClient via gRPC user.v1.UserService.
type UserClient struct {
	client userv1.UserServiceClient
}

// NewUserClient wraps a generated gRPC UserServiceClient.
func NewUserClient(client userv1.UserServiceClient) *UserClient {
	return &UserClient{client: client}
}

// GetUserByID fetches a user profile and maps NotFound to domain.ErrUserNotFound.
func (c *UserClient) GetUserByID(ctx context.Context, userID int64) (domain.UserProfile, error) {
	resp, err := c.client.GetUserById(ctx, &userv1.GetUserByIdRequest{Id: userID})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.NotFound {
			return domain.UserProfile{}, domain.ErrUserNotFound
		}
		return domain.UserProfile{}, fmt.Errorf("grpc GetUserById(%d): %w", userID, err)
	}
	if resp == nil || resp.GetProfile() == nil {
		return domain.UserProfile{}, domain.ErrUserNotFound
	}
	return protoToDomain(resp.GetProfile()), nil
}

// UpdateBalance applies a signed decimal delta atomically on user-service.
// Both gRPC FailedPrecondition and !resp.Success are treated as failures (SDD Section 4.1).
func (c *UserClient) UpdateBalance(ctx context.Context, userID int64, delta decimal.Decimal) (bool, domain.UserProfile, error) {
	resp, err := c.client.UpdateBalance(ctx, &userv1.UpdateBalanceRequest{
		Id:          userID,
		DeltaAmount: delta.StringFixed(2),
	})
	if err != nil {
		if st, ok := status.FromError(err); ok && st.Code() == codes.FailedPrecondition {
			return false, domain.UserProfile{}, domain.ErrInsufficientFunds
		}
		return false, domain.UserProfile{}, fmt.Errorf("grpc UpdateBalance(%d, %s): %w", userID, delta.StringFixed(2), err)
	}
	if resp == nil || !resp.GetSuccess() {
		return false, domain.UserProfile{}, nil
	}
	if resp.GetProfile() != nil {
		return true, protoToDomain(resp.GetProfile()), nil
	}
	return true, domain.UserProfile{}, nil
}

func protoToDomain(p *userv1.UserProfile) domain.UserProfile {
	bal, _ := decimal.NewFromString(p.GetBalance())
	lim, _ := decimal.NewFromString(p.GetDailyLimit())
	return domain.UserProfile{
		ID:         p.GetId(),
		Name:       p.GetName(),
		Email:      p.GetEmail(),
		Balance:    bal,
		DailyLimit: lim,
		Currency:   p.GetCurrency(),
	}
}
