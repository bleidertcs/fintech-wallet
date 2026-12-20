package domain

import (
	"errors"

	"github.com/shopspring/decimal"
)

const (
	DefaultCurrency       = "VES"
	DefaultDailyLimitStr  = "50000.00"
	DefaultRegBalanceStr  = "10000.00"
)

var (
	// ErrUserNotFound indicates the requested user profile does not exist.
	ErrUserNotFound = errors.New("user profile not found")
	// ErrInsufficientBalance indicates a debit would drop balance below zero.
	ErrInsufficientBalance = errors.New("insufficient balance")
	// ErrInvalidInput indicates malformed domain input.
	ErrInvalidInput = errors.New("invalid input")
)

// UserProfile is the core financial profile aggregate owned by user-service.
type UserProfile struct {
	ID         int64
	Name       string
	Email      string
	Balance    decimal.Decimal
	DailyLimit decimal.Decimal
	Currency   string
}

// HasSufficientBalance returns true if Balance >= amount.
func (u *UserProfile) HasSufficientBalance(amount decimal.Decimal) bool {
	return u.Balance.GreaterThanOrEqual(amount)
}

// BalanceUpdateResult mirrors the NestJS updateBalance return contract.
type BalanceUpdateResult struct {
	Success bool
	Message string
	Profile *UserProfile
}
