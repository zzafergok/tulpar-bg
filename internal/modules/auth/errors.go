// Package auth implements registration, login, JWT/refresh token rotation, and account recovery.
package auth

import "github.com/tulpar/tulpar-bg/internal/shared/errs"

// Domain errors returned by authentication operations.
var (
	ErrInvalidCredentials  = errs.Unauthorized("INVALID_CREDENTIALS", "invalid email or password")
	ErrEmailAlreadyExists  = errs.Conflict("EMAIL_EXISTS", "email address is already registered")
	ErrInvalidRefreshToken = errs.Unauthorized("INVALID_REFRESH_TOKEN", "refresh token is invalid or expired")
	ErrRefreshTokenReused  = errs.Unauthorized("REFRESH_TOKEN_REUSED", "refresh token reuse detected; session family revoked")
	ErrInvalidActionToken  = errs.BadRequest("INVALID_ACTION_TOKEN", "token is invalid or expired", nil)
	ErrUnauthorized        = errs.Unauthorized("UNAUTHORIZED", "missing authentication credentials")
	ErrUserNotFound        = errs.NotFound("USER_NOT_FOUND", "user not found")
)
