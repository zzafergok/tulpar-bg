package mail

import (
	"context"
	"fmt"

	gomail "github.com/wneessen/go-mail"

	"github.com/tulpar/tulpar-bg/internal/config"
)

// SMTPMailer sends emails through a configured SMTP relay (Mailpit locally or production relay).
type SMTPMailer struct {
	from   string
	client *gomail.Client
}

// NewSMTPMailer constructs a go-mail SMTP client configured from cfg.
func NewSMTPMailer(cfg config.SMTP) (*SMTPMailer, error) {
	client, err := gomail.NewClient(
		cfg.Host,
		gomail.WithPort(cfg.Port),
		gomail.WithTLSPortPolicy(gomail.TLSOpportunistic),
	)
	if err != nil {
		return nil, fmt.Errorf("create smtp client: %w", err)
	}
	return &SMTPMailer{
		from:   cfg.From,
		client: client,
	}, nil
}

// Send delivers msg over SMTP using ctx for cancellation/timeouts.
func (m *SMTPMailer) Send(ctx context.Context, msg Message) error {
	gm := gomail.NewMsg()
	if err := gm.From(m.from); err != nil {
		return fmt.Errorf("set mail from: %w", err)
	}
	if err := gm.To(msg.To); err != nil {
		return fmt.Errorf("set mail to: %w", err)
	}
	gm.Subject(msg.Subject)
	if msg.Text != "" {
		gm.SetBodyString(gomail.TypeTextPlain, msg.Text)
	}
	if msg.HTML != "" {
		gm.AddAlternativeString(gomail.TypeTextHTML, msg.HTML)
	}
	if err := m.client.DialAndSendWithContext(ctx, gm); err != nil {
		return fmt.Errorf("send smtp email: %w", err)
	}
	return nil
}
