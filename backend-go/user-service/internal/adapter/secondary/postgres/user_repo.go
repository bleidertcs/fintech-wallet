package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/port"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var _ port.UserRepository = (*UserRepository)(nil)

// UserProfileModel maps directly to the existing PostgreSQL table user_profiles.
type UserProfileModel struct {
	ID         int64           `gorm:"column:id;primaryKey;autoIncrement"`
	Name       string          `gorm:"column:name;not null"`
	Email      string          `gorm:"column:email;uniqueIndex;not null"`
	Balance    decimal.Decimal `gorm:"column:balance;type:decimal(15,2);not null;default:0.00"`
	DailyLimit decimal.Decimal `gorm:"column:daily_limit;type:decimal(15,2);not null;default:50000.00"`
	Currency   string          `gorm:"column:currency;type:varchar(3);not null;default:VES"`
}

func (UserProfileModel) TableName() string {
	return "user_profiles"
}

type cachedProfile struct {
	entity    *domain.UserProfile
	expiresAt time.Time
}

// UserRepository implements port.UserRepository using GORM v2 and a bounded 15s read cache.
type UserRepository struct {
	db       *gorm.DB
	cacheTTL time.Duration

	mu        sync.RWMutex
	byID      map[int64]cachedProfile
	emailToID map[string]int64
}

// NewUserRepository constructs a GORM-backed UserRepository with cacheTTL=0
// so mutable financial balances are always read fresh across multiple replicas.
func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{
		db:        db,
		cacheTTL:  0,
		byID:      make(map[int64]cachedProfile),
		emailToID: make(map[string]int64),
	}
}

func (r *UserRepository) setCache(entity *domain.UserProfile) {
	if entity == nil {
		return
	}
	clone := *entity
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.byID) >= 5000 {
		for k := range r.byID {
			if old, ok := r.byID[k]; ok {
				delete(r.emailToID, strings.ToLower(old.entity.Email))
				delete(r.byID, k)
			}
			break
		}
	}
	r.byID[entity.ID] = cachedProfile{
		entity:    &clone,
		expiresAt: time.Now().Add(r.cacheTTL),
	}
	r.emailToID[strings.ToLower(entity.Email)] = entity.ID
}

func (r *UserRepository) invalidateCache(id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cached, ok := r.byID[id]; ok {
		delete(r.emailToID, strings.ToLower(cached.entity.Email))
		delete(r.byID, id)
	}
}

func (r *UserRepository) FindByID(ctx context.Context, id int64) (*domain.UserProfile, error) {
	r.mu.RLock()
	if cached, ok := r.byID[id]; ok && time.Now().Before(cached.expiresAt) {
		clone := *cached.entity
		r.mu.RUnlock()
		return &clone, nil
	}
	r.mu.RUnlock()

	var m UserProfileModel
	err := r.db.WithContext(ctx).First(&m, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("querying user_profiles by id %d: %w", id, err)
	}

	entity := toDomain(&m)
	r.setCache(entity)
	return entity, nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*domain.UserProfile, error) {
	key := strings.ToLower(strings.TrimSpace(email))

	r.mu.RLock()
	if id, ok := r.emailToID[key]; ok {
		if cached, ok := r.byID[id]; ok && time.Now().Before(cached.expiresAt) {
			clone := *cached.entity
			r.mu.RUnlock()
			return &clone, nil
		}
	}
	r.mu.RUnlock()

	var m UserProfileModel
	err := r.db.WithContext(ctx).Where("LOWER(email) = ?", key).First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("querying user_profiles by email: %w", err)
	}

	entity := toDomain(&m)
	r.setCache(entity)
	return entity, nil
}

func (r *UserRepository) FindAll(ctx context.Context) ([]*domain.UserProfile, error) {
	var models []UserProfileModel
	if err := r.db.WithContext(ctx).Order("id ASC").Find(&models).Error; err != nil {
		return nil, fmt.Errorf("querying all user_profiles: %w", err)
	}

	result := make([]*domain.UserProfile, 0, len(models))
	for i := range models {
		result = append(result, toDomain(&models[i]))
	}
	return result, nil
}

func (r *UserRepository) Save(ctx context.Context, profile *domain.UserProfile) (*domain.UserProfile, error) {
	m := UserProfileModel{
		Name:       profile.Name,
		Email:      strings.ToLower(strings.TrimSpace(profile.Email)),
		Balance:    profile.Balance.Round(2),
		DailyLimit: profile.DailyLimit.Round(2),
		Currency:   profile.Currency,
	}

	err := r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "email"}},
		DoUpdates: clause.AssignmentColumns([]string{"name", "balance", "daily_limit", "currency"}),
	}).Create(&m).Error
	if err != nil {
		return nil, fmt.Errorf("upserting user_profiles: %w", err)
	}

	// Ensure we return the canonical persisted row (including ID on conflict update).
	var persisted UserProfileModel
	if err := r.db.WithContext(ctx).Where("LOWER(email) = ?", m.Email).First(&persisted).Error; err != nil {
		return nil, fmt.Errorf("reloading persisted user profile: %w", err)
	}

	entity := toDomain(&persisted)
	r.setCache(entity)
	return entity, nil
}

func (r *UserRepository) UpdateBalance(ctx context.Context, id int64, delta decimal.Decimal) (bool, error) {
	r.invalidateCache(id)

	var res *gorm.DB
	if delta.IsNegative() {
		absAmount := delta.Abs().Round(2)
		res = r.db.WithContext(ctx).
			Model(&UserProfileModel{}).
			Where("id = ? AND balance >= ?", id, absAmount).
			UpdateColumn("balance", gorm.Expr("balance - ?", absAmount))
	} else {
		incAmount := delta.Round(2)
		res = r.db.WithContext(ctx).
			Model(&UserProfileModel{}).
			Where("id = ?", id).
			UpdateColumn("balance", gorm.Expr("balance + ?", incAmount))
	}

	if res.Error != nil {
		return false, fmt.Errorf("updating balance for user %d: %w", id, res.Error)
	}
	return res.RowsAffected > 0, nil
}

func (r *UserRepository) UpdateSettings(ctx context.Context, id int64, dailyLimit *decimal.Decimal, currency *string) (*domain.UserProfile, error) {
	r.invalidateCache(id)

	updates := make(map[string]any, 2)
	if dailyLimit != nil {
		updates["daily_limit"] = dailyLimit.Round(2)
	}
	if currency != nil {
		updates["currency"] = *currency
	}

	if len(updates) > 0 {
		res := r.db.WithContext(ctx).Model(&UserProfileModel{}).Where("id = ?", id).Updates(updates)
		if res.Error != nil {
			return nil, fmt.Errorf("updating settings for user %d: %w", id, res.Error)
		}
		if res.RowsAffected == 0 {
			return nil, domain.ErrUserNotFound
		}
	}

	return r.FindByID(ctx, id)
}

func toDomain(m *UserProfileModel) *domain.UserProfile {
	return &domain.UserProfile{
		ID:         m.ID,
		Name:       m.Name,
		Email:      m.Email,
		Balance:    m.Balance.Round(2),
		DailyLimit: m.DailyLimit.Round(2),
		Currency:   m.Currency,
	}
}
