package httpadapter

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/domain"
	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	"github.com/bleidertcs/fintech-wallet/backend-go/pkg/httpx"
	"github.com/go-chi/chi/v5"
)

type claimsContextKey string

const authClaimsKey = claimsContextKey("auth_claims")

// AuthResponseDTO matches NestJS AuthResponseDto JSON contract 1:1.
type AuthResponseDTO struct {
	Token        *string `json:"token"`
	RefreshToken *string `json:"refreshToken"`
	SessionID    *string `json:"sessionId"`
	Email        string  `json:"email"`
	Role         string  `json:"role"`
	Verified     bool    `json:"verified"`
	TotpEnabled  bool    `json:"totpEnabled"`
	TotpRequired bool    `json:"totpRequired"`
}

// RegisterRequest matches NestJS RegisterRequestDto.
type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

// LoginRequest matches NestJS LoginRequestDto.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// TotpVerifyRequest matches NestJS TotpVerifyRequestDto.
type TotpVerifyRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

// RefreshRequest matches NestJS RefreshTokenRequestDto.
type RefreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

// EmailRequest handles email-only bodies.
type EmailRequest struct {
	Email string `json:"email"`
}

// LogoutRequest handles optional sessionId on logout.
type LogoutRequest struct {
	SessionID string `json:"sessionId,omitempty"`
}

// ChangePasswordRequest matches NestJS ChangePasswordRequestDto.
type ChangePasswordRequest struct {
	Email       string `json:"email"`
	OldPassword string `json:"oldPassword"`
	NewPassword string `json:"newPassword"`
}

// Handler exposes REST endpoints for auth-service with 1:1 NestJS parity.
type Handler struct {
	svc         port.AuthService
	tokens      port.TokenService
	cache       port.CacheService
	frontendURL string
}

// NewHandler creates an HTTP REST adapter for auth-service.
func NewHandler(svc port.AuthService, tokens port.TokenService, cache port.CacheService, frontendURL string) *Handler {
	return &Handler{
		svc:         svc,
		tokens:      tokens,
		cache:       cache,
		frontendURL: strings.TrimRight(frontendURL, "/"),
	}
}

// RegisterRoutes mounts all /auth/* endpoints on the chi router.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "Auth Service Go"})
	})

	r.Route("/auth", func(r chi.Router) {
		r.Get("/health", h.Health)
		r.Post("/register", h.Register)
		r.Post("/login", h.Login)
		r.Post("/verify-totp", h.VerifyTotp)
		r.Post("/refresh", h.Refresh)
		r.Get("/verify-email", h.VerifyEmail)
		r.Post("/setup-totp", h.SetupTotp)
		r.Post("/enable-totp", h.EnableTotp)
		r.Post("/disable-totp", h.DisableTotp)
		r.Get("/me", h.GetMe)
		r.Post("/resend-verification", h.ResendVerification)
		r.Put("/change-password", h.ChangePassword)

		r.Group(func(pr chi.Router) {
			pr.Use(h.jwtAuthMiddleware)
			pr.Post("/logout", h.Logout)
			pr.Get("/sessions", h.GetSessions)
			pr.Delete("/sessions/{sessionId}", h.RevokeSession)
			pr.With(h.requireAdmin).Put("/promote-admin", h.PromoteAdmin)
		})
	})
}

func (h *Handler) Health(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":    "OK",
		"service":   "auth-service",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Email) == "" || strings.TrimSpace(req.Password) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "email y password son requeridos")
		return
	}

	user, err := h.svc.Register(r.Context(), req.Email, req.Password, req.Name)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, AuthResponseDTO{
		Email:        user.Email,
		Role:         user.Role,
		Verified:     user.Verified,
		TotpEnabled:  user.TotpEnabled,
		TotpRequired: false,
	})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.svc.Login(r.Context(), req.Email, req.Password, extractMeta(r))
	if err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAuthResponse(result))
}

func (h *Handler) VerifyTotp(w http.ResponseWriter, r *http.Request) {
	var req TotpVerifyRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.svc.CompleteTotpLogin(r.Context(), req.Email, req.Code, extractMeta(r))
	if err != nil {
		writeAuthError(w, err)
		return
	}
	resp := toAuthResponse(result)
	resp.TotpEnabled = true
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req RefreshRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.svc.RefreshSession(r.Context(), req.RefreshToken, extractMeta(r))
	if err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAuthResponse(result))
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var req LogoutRequest
	if r.ContentLength > 0 {
		_ = httpx.DecodeStrictJSON(r, &req)
	}
	token := extractBearer(r)
	var userID int64
	if claims, ok := r.Context().Value(authClaimsKey).(*port.AccessTokenClaims); ok && claims != nil {
		userID = claims.UserID
	}
	_ = h.svc.Logout(r.Context(), token, userID, req.SessionID)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "Logged out successfully"})
}

func (h *Handler) GetSessions(w http.ResponseWriter, r *http.Request) {
	claims, _ := r.Context().Value(authClaimsKey).(*port.AccessTokenClaims)
	var userID int64
	if claims != nil {
		userID = claims.UserID
	}
	sessions, err := h.svc.ListSessions(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Error al listar sesiones")
		return
	}
	if sessions == nil {
		sessions = make([]domain.ActiveSessionRecord, 0)
	}
	httpx.WriteJSON(w, http.StatusOK, sessions)
}

func (h *Handler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	claims, _ := r.Context().Value(authClaimsKey).(*port.AccessTokenClaims)
	var userID int64
	if claims != nil {
		userID = claims.UserID
	}
	revoked, _ := h.svc.RevokeSession(r.Context(), userID, sessionID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"revoked":   revoked,
		"sessionId": sessionID,
	})
}

func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	acceptsJSON := strings.Contains(r.Header.Get("Accept"), "application/json")
	if err := h.svc.VerifyEmail(r.Context(), token); err != nil {
		if acceptsJSON {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{
				"message":  err.Error(),
				"verified": false,
			})
			return
		}
		http.Redirect(w, r, h.frontendURL+"/verify?token="+token+"&status=error", http.StatusFound)
		return
	}
	if acceptsJSON {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"message":  "Email verified successfully",
			"verified": true,
		})
		return
	}
	http.Redirect(w, r, h.frontendURL+"/verify?token="+token+"&status=success", http.StatusFound)
}

func (h *Handler) SetupTotp(w http.ResponseWriter, r *http.Request) {
	var req EmailRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := h.svc.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	setup, err := h.svc.SetupTotp(r.Context(), user.ID)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"secret":     setup.Secret,
		"otpAuthUri": setup.OtpAuthURI,
		"qrCodeUrl":  setup.QRCodeURL,
	})
}

func (h *Handler) EnableTotp(w http.ResponseWriter, r *http.Request) {
	var req TotpVerifyRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := h.svc.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	if err := h.svc.EnableTotp(r.Context(), user.ID, req.Code); err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "2FA enabled"})
}

func (h *Handler) DisableTotp(w http.ResponseWriter, r *http.Request) {
	var req EmailRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := h.svc.GetUserByEmail(r.Context(), req.Email)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	if err := h.svc.DisableTotp(r.Context(), user.ID); err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "2FA disabled"})
}

func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	email := r.URL.Query().Get("email")
	user, err := h.svc.GetUserByEmail(r.Context(), email)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, AuthResponseDTO{
		Email:        user.Email,
		Role:         user.Role,
		Verified:     user.Verified,
		TotpEnabled:  user.TotpEnabled,
		TotpRequired: false,
	})
}

func (h *Handler) ResendVerification(w http.ResponseWriter, r *http.Request) {
	var req EmailRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.ResendVerification(r.Context(), req.Email); err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "Verification email sent"})
}

func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req ChangePasswordRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.ChangePassword(r.Context(), req.Email, req.OldPassword, req.NewPassword); err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "Password changed successfully"})
}

func (h *Handler) PromoteAdmin(w http.ResponseWriter, r *http.Request) {
	var req EmailRequest
	if err := httpx.DecodeStrictJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.svc.PromoteToAdmin(r.Context(), req.Email); err != nil {
		writeAuthError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "User promoted to admin"})
}

func (h *Handler) jwtAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := extractBearer(r)
		if raw == "" {
			httpx.WriteError(w, http.StatusUnauthorized, "Missing bearer token")
			return
		}
		if h.cache != nil {
			if revoked, err := h.cache.IsBlacklisted(r.Context(), raw); err == nil && revoked {
				httpx.WriteError(w, http.StatusUnauthorized, "Token has been revoked")
				return
			}
		}
		claims, err := h.tokens.VerifyAccessToken(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "Invalid or expired token")
			return
		}
		ctx := context.WithValue(r.Context(), authClaimsKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handler) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := r.Context().Value(authClaimsKey).(*port.AccessTokenClaims)
		if !ok || claims == nil {
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}
		if !strings.EqualFold(claims.Role, "ADMIN") {
			httpx.WriteError(w, http.StatusForbidden, "Insufficient permissions")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func extractBearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	return ""
}

func extractMeta(r *http.Request) domain.SessionMetadata {
	ip := r.RemoteAddr
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip = strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	if ip == "" {
		ip = "Unknown"
	}
	ua := r.Header.Get("User-Agent")
	if ua == "" {
		ua = "Unknown"
	}
	return domain.SessionMetadata{IP: ip, UserAgent: ua}
}

func toAuthResponse(result *domain.AuthResult) AuthResponseDTO {
	var tokenPtr, refreshPtr, sessionPtr *string
	if result.Token != "" {
		t := result.Token
		tokenPtr = &t
	}
	if result.RefreshToken != "" {
		rt := result.RefreshToken
		refreshPtr = &rt
	}
	if result.SessionID != "" {
		sid := result.SessionID
		sessionPtr = &sid
	}
	return AuthResponseDTO{
		Token:        tokenPtr,
		RefreshToken: refreshPtr,
		SessionID:    sessionPtr,
		Email:        result.User.Email,
		Role:         result.User.Role,
		Verified:     result.User.Verified,
		TotpEnabled:  result.User.TotpEnabled,
		TotpRequired: result.RequiresTotp,
	}
}

func writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrAccountLocked):
		httpx.WriteError(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, domain.ErrInvalidToken),
		errors.Is(err, domain.ErrRefreshFamilyRevoked),
		errors.Is(err, domain.ErrRefreshTokenReuse):
		httpx.WriteError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, domain.ErrUserNotFound):
		httpx.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrEmailAlreadyRegistered),
		errors.Is(err, domain.ErrInvalidCredentials),
		errors.Is(err, domain.ErrInvalidVerificationToken),
		errors.Is(err, domain.ErrEmailAlreadyVerified),
		errors.Is(err, domain.ErrTotpNotEnabled),
		errors.Is(err, domain.ErrTotpSetupRequired),
		errors.Is(err, domain.ErrInvalidTotpCode),
		errors.Is(err, domain.ErrWrongPassword):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "Error interno del servidor")
	}
}
