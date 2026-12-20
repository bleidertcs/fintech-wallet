package smtpadapter

import (
	"context"
	"fmt"
	"net/smtp"
	"strings"

	"github.com/bleidertcs/fintech-wallet/backend-go/notification-service/internal/port"
)

var _ port.EmailSender = (*Mailer)(nil)

// Mailer sends plain/HTML notification emails via SMTP (Maildev compatible).
type Mailer struct {
	addr string
	from string
}

// NewMailer constructs an SMTP Mailer.
func NewMailer(host, port, from string) *Mailer {
	return &Mailer{
		addr: fmt.Sprintf("%s:%s", host, port),
		from: from,
	}
}

func (m *Mailer) SendEmail(_ context.Context, to, subject, body string) error {
	htmlBody := strings.ReplaceAll(body, "\n", "<br>")
	msg := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n"+
			"<div style=\"font-family: Arial, sans-serif; padding: 20px;\"><h2 style=\"color:#059669;\">FinTech Wallet</h2><p>%s</p></div>",
		m.from, to, subject, htmlBody,
	)
	return smtp.SendMail(m.addr, nil, m.from, []string{to}, []byte(msg))
}
