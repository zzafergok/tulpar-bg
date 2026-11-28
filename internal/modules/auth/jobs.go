package auth

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/tulpar/tulpar-bg/internal/platform/mail"
)

// SendVerificationEmailArgs carries verification email payload into River.
type SendVerificationEmailArgs struct {
	UserID uuid.UUID `json:"user_id"`
	Email  string    `json:"email"`
	Token  string    `json:"token"`
}

// Kind identifies the verification email job in River.
func (SendVerificationEmailArgs) Kind() string {
	return "auth.send_verification_email"
}

// SendVerificationEmailWorker delivers account verification emails asynchronously.
type SendVerificationEmailWorker struct {
	river.WorkerDefaults[SendVerificationEmailArgs]
	mailer mail.Mailer
	log    *slog.Logger
}

// NewSendVerificationEmailWorker constructs a verification email River worker.
func NewSendVerificationEmailWorker(mailer mail.Mailer, log *slog.Logger) *SendVerificationEmailWorker {
	return &SendVerificationEmailWorker{mailer: mailer, log: log}
}

// Work sends the verification email using mailer.
func (w *SendVerificationEmailWorker) Work(ctx context.Context, job *river.Job[SendVerificationEmailArgs]) error {
	err := w.mailer.Send(ctx, mail.Message{
		To:      job.Args.Email,
		Subject: "Verify your Tulpar email address",
		Text:    fmt.Sprintf("Use this verification token: %s", job.Args.Token),
	})
	if err != nil {
		return fmt.Errorf("send verification email: %w", err)
	}
	w.log.InfoContext(ctx, "verification email dispatched", slog.String("user_id", job.Args.UserID.String()))
	return nil
}

// SendPasswordResetEmailArgs carries password reset token delivery payload into River.
type SendPasswordResetEmailArgs struct {
	UserID uuid.UUID `json:"user_id"`
	Email  string    `json:"email"`
	Token  string    `json:"token"`
}

// Kind identifies the password reset email job in River.
func (SendPasswordResetEmailArgs) Kind() string {
	return "auth.send_password_reset_email"
}

// SendPasswordResetEmailWorker delivers password reset instructions asynchronously.
type SendPasswordResetEmailWorker struct {
	river.WorkerDefaults[SendPasswordResetEmailArgs]
	mailer mail.Mailer
	log    *slog.Logger
}

// NewSendPasswordResetEmailWorker constructs a password reset email River worker.
func NewSendPasswordResetEmailWorker(mailer mail.Mailer, log *slog.Logger) *SendPasswordResetEmailWorker {
	return &SendPasswordResetEmailWorker{mailer: mailer, log: log}
}

// Work sends the password reset email using mailer.
func (w *SendPasswordResetEmailWorker) Work(ctx context.Context, job *river.Job[SendPasswordResetEmailArgs]) error {
	err := w.mailer.Send(ctx, mail.Message{
		To:      job.Args.Email,
		Subject: "Reset your Tulpar password",
		Text:    fmt.Sprintf("Use this password reset token: %s", job.Args.Token),
	})
	if err != nil {
		return fmt.Errorf("send password reset email: %w", err)
	}
	w.log.InfoContext(ctx, "password reset email dispatched", slog.String("user_id", job.Args.UserID.String()))
	return nil
}
