package port

import (
	"context"

	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/domain"
	"github.com/shopspring/decimal"
)

// CreateProfileInput defines parameters for creating a user profile.
type CreateProfileInput struct {
	Name           string
	Email          string
	InitialBalance decimal.Decimal
	DailyLimit     *decimal.Decimal
	Currency       string
}

// UpdateSettingsInput defines optional updates for dailyLimit and currency.
type UpdateSettingsInput struct {
	DailyLimit *decimal.Decimal
	Currency   *string
}

// UserService is the primary (inbound) port driving user-service use cases.
type UserService interface {
	GetProfileByID(ctx context.Context, id int64) (*domain.UserProfile, error)
	GetProfileByEmail(ctx context.Context, email string) (*domain.UserProfile, error)
	GetAllProfiles(ctx context.Context) ([]*domain.UserProfile, error)
	CreateProfile(ctx context.Context, in CreateProfileInput) (*domain.UserProfile, error)
	UpdateBalance(ctx context.Context, id int64, delta decimal.Decimal) (*domain.BalanceUpdateResult, error)
	UpdateSettings(ctx context.Context, id int64, in UpdateSettingsInput) (*domain.UserProfile, error)
}

// UserRepository is the secondary (outbound) persistence port for user_profiles.
type UserRepository interface {
	FindByID(ctx context.Context, id int64) (*domain.UserProfile, error)
	FindByEmail(ctx context.Context, email string) (*domain.UserProfile, error)
	FindAll(ctx context.Context) ([]*domain.UserProfile, error)
	Save(ctx context.Context, profile *domain.UserProfile) (*domain.UserProfile, error)
	UpdateBalance(ctx context.Context, id int64, delta decimal.Decimal) (bool, error)
	UpdateSettings(ctx context.Context, id int64, dailyLimit *decimal.Decimal, currency *string) (*domain.UserProfile, error)
}
