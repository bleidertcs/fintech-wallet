package security

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"fmt"
	"net/url"
	"time"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/skip2/go-qrcode"
)

const (
	totpIssuer = "FinTechWallet"
	totpDigits = otp.DigitsSix
	totpPeriod = 30
)

var _ port.TotpService = (*TOTPService)(nil)

// TOTPService implements RFC 6238 2FA secret generation, verification, and QR code encoding.
type TOTPService struct{}

// NewTOTPService constructs a TOTPService.
func NewTOTPService() *TOTPService {
	return &TOTPService{}
}

func (t *TOTPService) GenerateSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

func (t *TOTPService) BuildOtpAuthURI(secret, email string) string {
	return fmt.Sprintf(
		"otpauth://totp/%s:%s?secret=%s&issuer=%s&digits=6&period=%d",
		url.PathEscape(totpIssuer),
		url.PathEscape(email),
		secret,
		url.QueryEscape(totpIssuer),
		totpPeriod,
	)
}

func (t *TOTPService) GenerateQRCodeDataURL(otpAuthURI string) (string, error) {
	png, err := qrcode.Encode(otpAuthURI, qrcode.Medium, 256)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

func (t *TOTPService) VerifyCode(secret, code string) bool {
	valid, err := totp.ValidateCustom(code, secret, time.Now().UTC(), totp.ValidateOpts{
		Period:    totpPeriod,
		Skew:      1,
		Digits:    totpDigits,
		Algorithm: otp.AlgorithmSHA1,
	})
	return err == nil && valid
}
