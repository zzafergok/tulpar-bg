// Package user manages user profiles, RBAC checks, and administrative user CRUD.
package user

import "github.com/tulpar/tulpar-bg/internal/shared/errs"

// Domain errors returned by user service and repository operations.
var (
	ErrUserNotFound = errs.NotFound("USER_NOT_FOUND", "user not found")
	ErrEmailExists  = errs.Conflict("EMAIL_EXISTS", "email address is already registered")
	ErrForbidden    = errs.Forbidden("FORBIDDEN", "insufficient permissions")
)
