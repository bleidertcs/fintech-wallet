package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/port"
	"github.com/shopspring/decimal"
)

var _ port.UserService = (*UserService)(nil)

// UserService implements user profile business rules independent of transport or DB.
type UserService struct {
	repo port.UserRepository
}

// NewUserService constructs a UserService with its repository dependency.
func NewUserService(repo port.UserRepository) *UserService {
	return &UserService{repo: repo}
}

func (s *UserService) GetProfileByID(ctx context.Context, id int64) (*domain.UserProfile, error) {
	profile, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, fmt.Errorf("Perfil con ID %d no encontrado: %w", id, domain.ErrUserNotFound)
		}
		return nil, fmt.Errorf("finding profile by id %d: %w", id, err)
	}
	return profile, nil
}

func (s *UserService) GetProfileByEmail(ctx context.Context, email string) (*domain.UserProfile, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	profile, err := s.repo.FindByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, fmt.Errorf("Perfil con email %s no encontrado: %w", email, domain.ErrUserNotFound)
		}
		return nil, fmt.Errorf("finding profile by email: %w", err)
	}
	return profile, nil
}

func (s *UserService) GetAllProfiles(ctx context.Context) ([]*domain.UserProfile, error) {
	profiles, err := s.repo.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing user profiles: %w", err)
	}
	if profiles == nil {
		return make([]*domain.UserProfile, 0), nil
	}
	return profiles, nil
}

func (s *UserService) CreateProfile(ctx context.Context, in port.CreateProfileInput) (*domain.UserProfile, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || !strings.Contains(email, "@") {
		return nil, fmt.Errorf("valid email is required: %w", domain.ErrInvalidInput)
	}

	// Idempotent creation by email (matches NestJS UserUseCases.createProfile)
	existing, err := s.repo.FindByEmail(ctx, email)
	if err == nil && existing != nil {
		return existing, nil
	}
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return nil, fmt.Errorf("checking existing profile: %w", err)
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	dailyLimit := decimal.RequireFromString(domain.DefaultDailyLimitStr)
	if in.DailyLimit != nil && in.DailyLimit.GreaterThan(decimal.Zero) {
		dailyLimit = in.DailyLimit.Round(2)
	}

	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = domain.DefaultCurrency
	}

	profile := &domain.UserProfile{
		Name:       name,
		Email:      email,
		Balance:    in.InitialBalance.Round(2),
		DailyLimit: dailyLimit,
		Currency:   currency,
	}

	saved, err := s.repo.Save(ctx, profile)
	if err != nil {
		return nil, fmt.Errorf("saving user profile: %w", err)
	}
	return saved, nil
}

func (s *UserService) UpdateBalance(ctx context.Context, id int64, delta decimal.Decimal) (*domain.BalanceUpdateResult, error) {
	profile, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return &domain.BalanceUpdateResult{
				Success: false,
				Message: fmt.Sprintf("Perfil %d no encontrado", id),
			}, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("finding profile for balance update: %w", err)
	}

	roundedDelta := delta.Round(2)
	if roundedDelta.IsNegative() && !profile.HasSufficientBalance(roundedDelta.Abs()) {
		return &domain.BalanceUpdateResult{
			Success: false,
			Message: "Saldo insuficiente",
		}, domain.ErrInsufficientBalance
	}

	updated, err := s.repo.UpdateBalance(ctx, id, roundedDelta)
	if err != nil {
		return nil, fmt.Errorf("updating balance in repository: %w", err)
	}
	if !updated {
		if roundedDelta.IsNegative() {
			return &domain.BalanceUpdateResult{
				Success: false,
				Message: "Saldo insuficiente",
			}, domain.ErrInsufficientBalance
		}
		return &domain.BalanceUpdateResult{
			Success: false,
			Message: "Error al actualizar saldo en la base de datos",
		}, nil
	}

	refreshed, _ := s.repo.FindByID(ctx, id)
	return &domain.BalanceUpdateResult{
		Success: true,
		Message: "Saldo actualizado exitosamente",
		Profile: refreshed,
	}, nil
}

func (s *UserService) UpdateSettings(ctx context.Context, id int64, in port.UpdateSettingsInput) (*domain.UserProfile, error) {
	var normalizedCurrency *string
	if in.Currency != nil {
		c := strings.ToUpper(strings.TrimSpace(*in.Currency))
		if c != "" {
			normalizedCurrency = &c
		}
	}

	updated, err := s.repo.UpdateSettings(ctx, id, in.DailyLimit, normalizedCurrency)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, fmt.Errorf("Perfil con ID %d no encontrado para actualizar configuracion: %w", id, domain.ErrUserNotFound)
		}
		return nil, fmt.Errorf("updating settings for user %d: %w", id, err)
	}
	return updated, nil
}
