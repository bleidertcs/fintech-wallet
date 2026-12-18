package grpcadapter

import (
	"context"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/grpcx"
	userv1 "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/service"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type testMemRepo struct {
	mu     sync.Mutex
	nextID int64
	byID   map[int64]*domain.UserProfile
}

func (m *testMemRepo) FindByID(_ context.Context, id int64) (*domain.UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.byID[id]
	if !ok {
		return nil, domain.ErrUserNotFound
	}
	c := *p
	return &c, nil
}

func (m *testMemRepo) FindByEmail(_ context.Context, email string) (*domain.UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.byID {
		if strings.EqualFold(p.Email, email) {
			c := *p
			return &c, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (m *testMemRepo) FindAll(_ context.Context) ([]*domain.UserProfile, error) {
	return nil, nil
}

func (m *testMemRepo) Save(_ context.Context, profile *domain.UserProfile) (*domain.UserProfile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := *profile
	c.ID = m.nextID
	m.nextID++
	m.byID[c.ID] = &c
	out := c
	return &out, nil
}

func (m *testMemRepo) UpdateBalance(_ context.Context, id int64, delta decimal.Decimal) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.byID[id]
	if !ok {
		return false, nil
	}
	next := p.Balance.Add(delta).Round(2)
	if next.IsNegative() {
		return false, nil
	}
	p.Balance = next
	return true, nil
}

func (m *testMemRepo) UpdateSettings(_ context.Context, _ int64, _ *decimal.Decimal, _ *string) (*domain.UserProfile, error) {
	return nil, domain.ErrUserNotFound
}

func TestGRPCServer_BufconnEndToEnd(t *testing.T) {
	lis := bufconn.Listen(1024 * 1024)
	repo := &testMemRepo{nextID: 1, byID: make(map[int64]*domain.UserProfile)}
	svc := service.NewUserService(repo)

	srv := grpc.NewServer(grpcx.NewServerOptions(slog.Default())...)
	userv1.RegisterUserServiceServer(srv, NewServer(svc))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	client := userv1.NewUserServiceClient(conn)
	ctx := context.Background()

	// 1. CreateUserProfile applies SDD INV-04 default 10000.00 VES
	created, err := client.CreateUserProfile(ctx, &userv1.CreateUserProfileRequest{
		Name:  "Maria",
		Email: "maria@fintech.com",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), created.GetProfile().GetId())
	assert.Equal(t, "10000.00", created.GetProfile().GetBalance())
	assert.Equal(t, "50000.00", created.GetProfile().GetDailyLimit())
	assert.Equal(t, "VES", created.GetProfile().GetCurrency())

	// 2. GetUserById
	fetched, err := client.GetUserById(ctx, &userv1.GetUserByIdRequest{Id: 1})
	require.NoError(t, err)
	assert.Equal(t, "maria@fintech.com", fetched.GetProfile().GetEmail())

	// 3. UpdateBalance debit succeeds
	debited, err := client.UpdateBalance(ctx, &userv1.UpdateBalanceRequest{
		Id:          1,
		DeltaAmount: "-150.75",
	})
	require.NoError(t, err)
	assert.True(t, debited.GetSuccess())
	assert.Equal(t, "9849.25", debited.GetProfile().GetBalance())

	// 4. UpdateBalance overdraft returns codes.FailedPrecondition
	_, err = client.UpdateBalance(ctx, &userv1.UpdateBalanceRequest{
		Id:          1,
		DeltaAmount: "-99999.00",
	})
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	// 5. GetUserById missing returns codes.NotFound
	_, err = client.GetUserById(ctx, &userv1.GetUserByIdRequest{Id: 404})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
}
