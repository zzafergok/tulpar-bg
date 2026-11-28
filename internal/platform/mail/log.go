// Package mail defines outbound email interfaces and SMTP/log transports.
package mail

import (
	"context"
	"log/slog"
)

// LogMailer records outbound messages via structured logging when SMTP is disabled.
type LogMailer struct {
	log *slog.Logger
}

// NewLogMailer returns a Mailer that logs messages without touching network SMTP.
func NewLogMailer(log *slog.Logger) *LogMailer {
	return &LogMailer{log: log}
}

// Send logs the email delivery details cleanly without exposing sensitive credentials.
func (m *LogMailer) Send(ctx context.Context, msg Message) error {
	m.log.InfoContext(ctx, "email logged (smtp disabled)",
		slog.String("to", msg.To),
		slog.String("subject", msg.Subject),
	)
	return nil
}
