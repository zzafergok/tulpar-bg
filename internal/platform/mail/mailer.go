package mail

import "context"

// Message defines an outbound transactional email.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

// Mailer delivers outbound transactional messages.
type Mailer interface {
	Send(ctx context.Context, msg Message) error
}
