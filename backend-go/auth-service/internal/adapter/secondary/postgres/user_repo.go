package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	"gorm.io/gorm"
)

var _ port.UserRepository = (*UserRepository)(nil)

// UserModel maps directly to authdb.users.
type UserModel struct {
	ID                int64   `gorm:"column:id;primaryKey;autoIncrement"`
	Email             string  `gorm:"column:email;uniqueIndex;not null"`
	Password          string  `gorm:"column:password;not null"`
	Role              string  `gorm:"column:role;not null;default:USER"`
	Verified          bool    `gorm:"column:verified;not null;default:false"`
	VerificationToken *string `gorm:"column:verification_token"`
	TotpSecret        *string `gorm:"column:totp_secret"`
	TotpEnabled       bool    `gorm:"column:totp_enabled;not null;default:false"`
}

func (UserModel) TableName() string {
	return "users"
}

// UserRepository implements port.UserRepository using GORM v2.
type UserRepository struct {
	db *gorm.DB
}

// NewUserRepository constructs a GORM-backed auth UserRepository.
func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) FindByID(ctx context.Context, id int64) (*domain.User, error) {
	var m UserModel
	if err := r.db.WithContext(ctx).First(&m, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("finding user by id %d: %w", id, err)
	}
	return toDomain(&m), nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	var m UserModel
	key := strings.ToLower(strings.TrimSpace(email))
	if err := r.db.WithContext(ctx).Where("LOWER(email) = ?", key).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("finding user by email: %w", err)
	}
	return toDomain(&m), nil
}

func (r *UserRepository) FindByVerificationToken(ctx context.Context, token string) (*domain.User, error) {
	var m UserModel
	if err := r.db.WithContext(ctx).Where("verification_token = ?", token).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("finding user by verification token: %w", err)
	}
	return toDomain(&m), nil
}

func (r *UserRepository) Save(ctx context.Context, user *domain.User) (*domain.User, error) {
	m := UserModel{
		Email:             strings.ToLower(strings.TrimSpace(user.Email)),
		Password:          user.Password,
		Role:              user.Role,
		Verified:          user.Verified,
		VerificationToken: user.VerificationToken,
		TotpSecret:        user.TotpSecret,
		TotpEnabled:       user.TotpEnabled,
	}
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return nil, fmt.Errorf("creating user: %w", err)
	}
	return toDomain(&m), nil
}

func (r *UserRepository) Update(ctx context.Context, user *domain.User) (*domain.User, error) {
	updates := map[string]any{
		"email":              strings.ToLower(strings.TrimSpace(user.Email)),
		"password":           user.Password,
		"role":               user.Role,
		"verified":           user.Verified,
		"verification_token": user.VerificationToken,
		"totp_secret":        user.TotpSecret,
		"totp_enabled":       user.TotpEnabled,
	}
	res := r.db.WithContext(ctx).Model(&UserModel{}).Where("id = ?", user.ID).Updates(updates)
	if res.Error != nil {
		return nil, fmt.Errorf("updating user %d: %w", user.ID, res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, domain.ErrUserNotFound
	}
	return r.FindByID(ctx, user.ID)
}

func toDomain(m *UserModel) *domain.User {
	return &domain.User{
		ID:                m.ID,
		Email:             m.Email,
		Password:          m.Password,
		Role:              m.Role,
		Verified:          m.Verified,
		VerificationToken: m.VerificationToken,
		TotpSecret:        m.TotpSecret,
		TotpEnabled:       m.TotpEnabled,
	}
}
