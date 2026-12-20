package grpcclient

import (
	"context"
	"net"
	"testing"

	userv1 "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1"
	"github.com/bleidertcs/fintech-wallet/backend-go/transaction-service/internal/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type stubUserServer struct {
	userv1.UnimplementedUserServiceServer
}

func (s *stubUserServer) GetUserById(_ context.Context, req *userv1.GetUserByIdRequest) (*userv1.GetUserByIdResponse, error) {
	if req.GetId() == 999 {
		return nil, status.Error(codes.NotFound, "not found")
	}
	return &userv1.GetUserByIdResponse{
		Profile: &userv1.UserProfile{
			Id:         req.GetId(),
			Name:       "Alice",
			Email:      "alice@example.com",
			Balance:    "1000.00",
			DailyLimit: "50000.00",
			Currency:   "VES",
		},
	}, nil
}

func (s *stubUserServer) UpdateBalance(_ context.Context, req *userv1.UpdateBalanceRequest) (*userv1.UpdateBalanceResponse, error) {
	if req.GetId() == 2 {
		return nil, status.Error(codes.FailedPrecondition, "insufficient funds")
	}
	if req.GetId() == 3 {
		return &userv1.UpdateBalanceResponse{Success: false, Message: "rejected"}, nil
	}
	return &userv1.UpdateBalanceResponse{
		Success: true,
		Profile: &userv1.UserProfile{Id: req.GetId(), Balance: "900.00", Currency: "VES"},
	}, nil
}

func newBufconnUserClient(t *testing.T) *UserClient {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	userv1.RegisterUserServiceServer(srv, &stubUserServer{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return NewUserClient(userv1.NewUserServiceClient(conn))
}

func TestUserClient_GetUserByID(t *testing.T) {
	client := newBufconnUserClient(t)

	p, err := client.GetUserByID(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, int64(1), p.ID)
	assert.True(t, p.Balance.Equal(decimal.RequireFromString("1000.00")))

	_, err = client.GetUserByID(context.Background(), 999)
	assert.ErrorIs(t, err, domain.ErrUserNotFound)
}

func TestUserClient_UpdateBalance(t *testing.T) {
	client := newBufconnUserClient(t)

	ok, p, err := client.UpdateBalance(context.Background(), 1, decimal.RequireFromString("-100.00"))
	require.NoError(t, err)
	assert.True(t, ok)
	assert.True(t, p.Balance.Equal(decimal.RequireFromString("900.00")))

	ok, _, err = client.UpdateBalance(context.Background(), 2, decimal.RequireFromString("-50.00"))
	assert.False(t, ok)
	assert.ErrorIs(t, err, domain.ErrInsufficientFunds)

	ok, _, err = client.UpdateBalance(context.Background(), 3, decimal.RequireFromString("-50.00"))
	require.NoError(t, err)
	assert.False(t, ok)
}
