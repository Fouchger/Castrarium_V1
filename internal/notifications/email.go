// Package notifications holds Castrarium's outbound notification providers. email.go is the
// first one: a minimal sender built specifically to unblock password reset (#28), not a general
// notification system yet -- Discord/Telegram/webhook providers land when something needs them.
package notifications

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
)

// EmailSender sends a single plain-text email. The one implementation every caller should
// actually use is whatever Config.EmailSender (see internal/app) builds from config -- SMTP if
// configured, otherwise LogEmailSender -- callers should not construct one of these directly.
type EmailSender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// SMTPConfig is the connection info for sending email via SMTP.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

// SMTPEmailSender sends email via net/smtp. Minimal on purpose: no HTML, no templates, no
// attachments -- password reset only needs a link in plain text.
type SMTPEmailSender struct {
	cfg SMTPConfig
}

// NewSMTPEmailSender builds an SMTPEmailSender from cfg.
func NewSMTPEmailSender(cfg SMTPConfig) *SMTPEmailSender {
	return &SMTPEmailSender{cfg: cfg}
}

// Send connects to the configured SMTP server and sends a plain-text email. ctx is only checked
// before dialing -- net/smtp.SendMail predates context.Context and has no way to honor
// cancellation mid-call.
func (s *SMTPEmailSender) Send(ctx context.Context, to, subject, body string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)

	var auth smtp.Auth
	if s.cfg.Username != "" {
		auth = smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
	}

	msg := buildMIMEMessage(s.cfg.From, to, subject, body)
	if err := smtp.SendMail(addr, auth, s.cfg.From, []string{to}, msg); err != nil {
		return fmt.Errorf("sending email via smtp: %w", err)
	}
	return nil
}

func buildMIMEMessage(from, to, subject, body string) []byte {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + subject + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString(`Content-Type: text/plain; charset="utf-8"` + "\r\n")
	b.WriteString("\r\n")
	b.WriteString(body)
	return []byte(b.String())
}

// LogEmailSender logs the email instead of sending it -- the default when SMTP isn't configured.
// Genuinely useful for local development: the password reset link shows up in the server log
// instead of silently going nowhere.
type LogEmailSender struct {
	logger *slog.Logger
}

// NewLogEmailSender builds a LogEmailSender that logs through logger.
func NewLogEmailSender(logger *slog.Logger) *LogEmailSender {
	return &LogEmailSender{logger: logger}
}

func (s *LogEmailSender) Send(_ context.Context, to, subject, body string) error {
	s.logger.Info("email not sent (no SMTP configured) -- logging instead",
		"to", to, "subject", subject, "body", body)
	return nil
}
