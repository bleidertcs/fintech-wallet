package grpcadapter

import (
	"context"
	"errors"
	"strings"

	userv1 "github.com/bleidertcs/fintech-wallet/backend-go/pkg/pb/user/v1"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/user-service/internal/port"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server implements the generated user.v1.UserServiceServer gRPC transport.
type Server struct {
	userv1.UnimplementedUserServiceServer
	svc port.UserService
}

// NewServer creates a gRPC UserService adapter.
func NewServer(svc port.UserService) *Server {
	return &Server{svc: svc}
}

func (s *Server) GetUserById(ctx context.Context, req *userv1.GetUserByIdRequest) (*userv1.GetUserByIdResponse, error) {
	if req.GetId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "user id must be positive")
	}

	profile, err := s.svc.GetProfileByID(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, status.Errorf(codes.NotFound, "user %d not found", req.GetId())
		}
		return nil, status.Errorf(codes.Internal, "failed to get user profile: %v", err)
	}

	return &userv1.GetUserByIdResponse{
		Profile: toProto(profile),
	}, nil
}

func (s *Server) GetUserByEmail(ctx context.Context, req *userv1.GetUserByEmailRequest) (*userv1.GetUserByEmailResponse, error) {
	email := strings.TrimSpace(req.GetEmail())
	if email == "" {
		return nil, status.Error(codes.InvalidArgument, "email is required")
	}

	profile, err := s.svc.GetProfileByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, status.Errorf(codes.NotFound, "user %q not found", email)
		}
		return nil, status.Errorf(codes.Internal, "failed to get user by email: %v", err)
	}

	return &userv1.GetUserByEmailResponse{
		Profile: toProto(profile),
	}, nil
}

func (s *Server) CreateUserProfile(ctx context.Context, req *userv1.CreateUserProfileRequest) (*userv1.CreateUserProfileResponse, error) {
	email := strings.TrimSpace(req.GetEmail())
	if email == "" {
		return nil, status.Error(codes.InvalidArgument, "email is required")
	}

	// SDD INV-04: default registration initial balance is 10000.00 VES when omitted.
	initialBalance := decimal.RequireFromString(domain.DefaultRegBalanceStr)
	if raw := strings.TrimSpace(req.GetInitialBalance()); raw != "" {
		parsed, err := decimal.NewFromString(raw)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid initial_balance %q", raw)
		}
		initialBalance = parsed
	}

	var dailyLimit *decimal.Decimal
	if raw := strings.TrimSpace(req.GetDailyLimit()); raw != "" {
		parsed, err := decimal.NewFromString(raw)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid daily_limit %q", raw)
		}
		dailyLimit = &parsed
	}

	profile, err := s.svc.CreateProfile(ctx, port.CreateProfileInput{
		Name:           req.GetName(),
		Email:          email,
		InitialBalance: initialBalance,
		DailyLimit:     dailyLimit,
		Currency:       req.GetCurrency(),
	})
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			return nil, status.Errorf(codes.InvalidArgument, "%v", err)
		}
		return nil, status.Errorf(codes.Internal, "failed to create user profile: %v", err)
	}

	return &userv1.CreateUserProfileResponse{
		Profile: toProto(profile),
	}, nil
}

func (s *Server) UpdateBalance(ctx context.Context, req *userv1.UpdateBalanceRequest) (*userv1.UpdateBalanceResponse, error) {
	if req.GetId() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "user id must be positive")
	}
	delta, err := decimal.NewFromString(strings.TrimSpace(req.GetDeltaAmount()))
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid delta_amount %q", req.GetDeltaAmount())
	}

	result, err := s.svc.UpdateBalance(ctx, req.GetId(), delta)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrUserNotFound):
			return nil, status.Errorf(codes.NotFound, "user %d not found", req.GetId())
		case errors.Is(err, domain.ErrInsufficientBalance):
			return nil, status.Error(codes.FailedPrecondition, "Saldo insuficiente")
		default:
			return nil, status.Errorf(codes.Internal, "failed to update balance: %v", err)
		}
	}

	resp := &userv1.UpdateBalanceResponse{
		Success: result.Success,
		Message: result.Message,
	}
	if result.Profile != nil {
		resp.Profile = toProto(result.Profile)
	}
	return resp, nil
}

func toProto(p *domain.UserProfile) *userv1.UserProfile {
	return &userv1.UserProfile{
		Id:         p.ID,
		Name:       p.Name,
		Email:      p.Email,
		Balance:    p.Balance.StringFixed(2),
		DailyLimit: p.DailyLimit.StringFixed(2),
		Currency:   p.Currency,
	}
}
