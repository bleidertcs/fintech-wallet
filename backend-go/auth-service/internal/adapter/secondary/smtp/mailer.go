package smtpadapter

import (
	"context"
	"fmt"
	"net/smtp"

	"github.com/bleidertcs/fintech-wallet/backend-go/auth-service/internal/port"
)

var _ port.EmailService = (*Mailer)(nil)

// Mailer sends account verification emails via SMTP (Maildev compatible).
type Mailer struct {
	addr        string
	from        string
	frontendURL string
}

// NewMailer constructs an SMTP Mailer.
func NewMailer(host, port, from, frontendURL string) *Mailer {
	return &Mailer{
		addr:        fmt.Sprintf("%s:%s", host, port),
		from:        from,
		frontendURL: frontendURL,
	}
}

func (m *Mailer) SendVerificationEmail(_ context.Context, to, token string) error {
	verifyURL := fmt.Sprintf("%s/verify?token=%s", m.frontendURL, token)
	msg := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: FinTech Wallet - Verifica tu email\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n"+
			"<div style=\"font-family: Arial, sans-serif; padding: 24px;\">"+
			"<h2 style=\"color: #059669;\">FinTech Wallet</h2>"+
			"<p>Gracias por registrarte. Haz clic para verificar tu cuenta:</p>"+
			"<p><a href=\"%s\">Verificar Mi Cuenta</a></p>"+
			"<p>Codigo manual: <code>%s</code></p>"+
			"</div>",
		m.from, to, verifyURL, token,
	)
	return smtp.SendMail(m.addr, nil, m.from, []string{to}, []byte(msg))
}
