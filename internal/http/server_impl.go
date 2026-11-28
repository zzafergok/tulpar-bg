package httpserver

import (
	"context"

	"github.com/tulpar/tulpar-bg/internal/gen/api"
	"github.com/tulpar/tulpar-bg/internal/modules/auth"
	"github.com/tulpar/tulpar-bg/internal/modules/user"
)

// StrictServer composes module handlers to satisfy the OpenAPI StrictServerInterface.
type StrictServer struct {
	auth *auth.Handler
	user *user.Handler
}

var _ api.StrictServerInterface = (*StrictServer)(nil)

// NewStrictServer combines the auth and user HTTP handlers.
func NewStrictServer(authHandler *auth.Handler, userHandler *user.Handler) *StrictServer {
	return &StrictServer{
		auth: authHandler,
		user: userHandler,
	}
}

// Register delegates POST /api/v1/auth/register to auth handler.
func (s *StrictServer) Register(ctx context.Context, req api.RegisterRequestObject) (api.RegisterResponseObject, error) {
	return s.auth.Register(ctx, req)
}

// Login delegates POST /api/v1/auth/login to auth handler.
func (s *StrictServer) Login(ctx context.Context, req api.LoginRequestObject) (api.LoginResponseObject, error) {
	return s.auth.Login(ctx, req)
}

// RefreshToken delegates POST /api/v1/auth/refresh to auth handler.
func (s *StrictServer) RefreshToken(ctx context.Context, req api.RefreshTokenRequestObject) (api.RefreshTokenResponseObject, error) {
	return s.auth.RefreshToken(ctx, req)
}

// Logout delegates POST /api/v1/auth/logout to auth handler.
func (s *StrictServer) Logout(ctx context.Context, req api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	return s.auth.Logout(ctx, req)
}

// LogoutAll delegates POST /api/v1/auth/logout-all to auth handler.
func (s *StrictServer) LogoutAll(ctx context.Context, req api.LogoutAllRequestObject) (api.LogoutAllResponseObject, error) {
	return s.auth.LogoutAll(ctx, req)
}

// VerifyEmail delegates POST /api/v1/auth/verify-email to auth handler.
func (s *StrictServer) VerifyEmail(ctx context.Context, req api.VerifyEmailRequestObject) (api.VerifyEmailResponseObject, error) {
	return s.auth.VerifyEmail(ctx, req)
}

// ForgotPassword delegates POST /api/v1/auth/forgot-password to auth handler.
func (s *StrictServer) ForgotPassword(ctx context.Context, req api.ForgotPasswordRequestObject) (api.ForgotPasswordResponseObject, error) {
	return s.auth.ForgotPassword(ctx, req)
}

// ResetPassword delegates POST /api/v1/auth/reset-password to auth handler.
func (s *StrictServer) ResetPassword(ctx context.Context, req api.ResetPasswordRequestObject) (api.ResetPasswordResponseObject, error) {
	return s.auth.ResetPassword(ctx, req)
}

// GetMe delegates GET /api/v1/users/me to user handler.
func (s *StrictServer) GetMe(ctx context.Context, req api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	return s.user.GetMe(ctx, req)
}

// UpdateMe delegates PATCH /api/v1/users/me to user handler.
func (s *StrictServer) UpdateMe(ctx context.Context, req api.UpdateMeRequestObject) (api.UpdateMeResponseObject, error) {
	return s.user.UpdateMe(ctx, req)
}

// ListUsers delegates GET /api/v1/users to user handler.
func (s *StrictServer) ListUsers(ctx context.Context, req api.ListUsersRequestObject) (api.ListUsersResponseObject, error) {
	return s.user.ListUsers(ctx, req)
}

// AdminCreateUser delegates POST /api/v1/users to user handler.
func (s *StrictServer) AdminCreateUser(ctx context.Context, req api.AdminCreateUserRequestObject) (api.AdminCreateUserResponseObject, error) {
	return s.user.AdminCreateUser(ctx, req)
}

// GetUser delegates GET /api/v1/users/{id} to user handler.
func (s *StrictServer) GetUser(ctx context.Context, req api.GetUserRequestObject) (api.GetUserResponseObject, error) {
	return s.user.GetUser(ctx, req)
}

// DeleteUser delegates DELETE /api/v1/users/{id} to user handler.
func (s *StrictServer) DeleteUser(ctx context.Context, req api.DeleteUserRequestObject) (api.DeleteUserResponseObject, error) {
	return s.user.DeleteUser(ctx, req)
}
