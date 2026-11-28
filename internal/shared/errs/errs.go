// Package errs defines structured domain errors mapped to HTTP status codes.
package errs

import "net/http"

// Error represents a domain/application error mapped to HTTP status and JSON error envelope.
type Error struct {
	Code    string
	Message string
	Status  int
	Details any
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Code + ": " + e.Err.Error()
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error {
	return e.Err
}

// NotFound constructs a 404 Not Found error.
func NotFound(code, msg string) *Error {
	return &Error{Code: code, Message: msg, Status: http.StatusNotFound}
}

// Conflict constructs a 409 Conflict error.
func Conflict(code, msg string) *Error {
	return &Error{Code: code, Message: msg, Status: http.StatusConflict}
}

// Unauthorized constructs a 401 Unauthorized error.
func Unauthorized(code, msg string) *Error {
	return &Error{Code: code, Message: msg, Status: http.StatusUnauthorized}
}

// Forbidden constructs a 403 Forbidden error.
func Forbidden(code, msg string) *Error {
	return &Error{Code: code, Message: msg, Status: http.StatusForbidden}
}

// BadRequest constructs a 400 Bad Request error.
func BadRequest(code, msg string, details any) *Error {
	return &Error{Code: code, Message: msg, Status: http.StatusBadRequest, Details: details}
}

// Validation constructs a 422 Unprocessable Entity validation error.
func Validation(msg string, details any) *Error {
	return &Error{Code: "VALIDATION_ERROR", Message: msg, Status: http.StatusUnprocessableEntity, Details: details}
}

// Wrap wraps err with an HTTP status and public error code without exposing err externally.
func Wrap(code, msg string, status int, err error) *Error {
	return &Error{Code: code, Message: msg, Status: status, Err: err}
}
