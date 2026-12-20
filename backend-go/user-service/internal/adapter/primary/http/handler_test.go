package httpadapter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/port"
	"github.com/go-chi/chi/v5"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubUserService struct {
	profiles []*domain.UserProfile
}

func (s *stubUserService) GetProfileByID(_ context.Context, id int64) (*domain.UserProfile, error) {
	for _, p := range s.profiles {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (s *stubUserService) GetProfileByEmail(_ context.Context, email string) (*domain.UserProfile, error) {
	for _, p := range s.profiles {
		if strings.EqualFold(p.Email, email) {
			return p, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func (s *stubUserService) GetAllProfiles(_ context.Context) ([]*domain.UserProfile, error) {
	return s.profiles, nil
}

func (s *stubUserService) CreateProfile(_ context.Context, in port.CreateProfileInput) (*domain.UserProfile, error) {
	p := &domain.UserProfile{
		ID:         int64(len(s.profiles) + 1),
		Name:       in.Name,
		Email:      strings.ToLower(in.Email),
		Balance:    in.InitialBalance,
		DailyLimit: decimal.RequireFromString("50000.00"),
		Currency:   "VES",
	}
	s.profiles = append(s.profiles, p)
	return p, nil
}

func (s *stubUserService) UpdateBalance(_ context.Context, id int64, delta decimal.Decimal) (*domain.BalanceUpdateResult, error) {
	for _, p := range s.profiles {
		if p.ID == id {
			p.Balance = p.Balance.Add(delta)
			return &domain.BalanceUpdateResult{Success: true, Message: "Saldo actualizado exitosamente", Profile: p}, nil
		}
	}
	return &domain.BalanceUpdateResult{Success: false, Message: "Perfil no encontrado"}, domain.ErrUserNotFound
}

func (s *stubUserService) UpdateSettings(_ context.Context, id int64, in port.UpdateSettingsInput) (*domain.UserProfile, error) {
	for _, p := range s.profiles {
		if p.ID == id {
			if in.DailyLimit != nil {
				p.DailyLimit = *in.DailyLimit
			}
			if in.Currency != nil {
				p.Currency = *in.Currency
			}
			return p, nil
		}
	}
	return nil, domain.ErrUserNotFound
}

func TestHTTPHandler_ParityContracts(t *testing.T) {
	stub := &stubUserService{}
	r := chi.NewRouter()
	NewHandler(stub).RegisterRoutes(r)

	// 1. Empty GET /users returns [] (never null, SDD INV-02)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "[]", strings.TrimSpace(rec.Body.String()))

	// 2. POST /users returns 201 with JSON numbers (SDD INV-01)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{"name":"Juan","email":"juan@fintech.com","balance":10000}`)))
	require.Equal(t, http.StatusCreated, rec.Code)

	var raw map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	assert.Equal(t, float64(1), raw["id"])
	assert.Equal(t, float64(10000), raw["balance"])
	assert.Equal(t, float64(50000), raw["dailyLimit"])
	assert.Equal(t, "VES", raw["currency"])

	// 3. PUT /users/profile/1/balance via query param
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/users/profile/1/balance?amount=250.50", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"success":true`)

	// 4. GET /users/999 returns 404 with NestJS error envelope (SDD INV-03)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/users/999", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), `"statusCode":404`)
}
