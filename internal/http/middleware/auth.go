// Package middleware provides HTTP request ID, logging, recovery, auth, RBAC, rate-limit, and idempotency middlewares.
package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"

	"github.com/tulpar/tulpar-bg/internal/gen/api"
	"github.com/tulpar/tulpar-bg/internal/http/respond"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
	"github.com/tulpar/tulpar-bg/internal/platform/logger"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
)

// ExtractBearer parses a "Bearer <token>" Authorization header value.
func ExtractBearer(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return "", false
	}
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		return "", false
	}
	return strings.TrimSpace(token), true
}

// OpenAPIAuthenticator builds an openapi3filter.AuthenticationFunc backed by TokenManager.
func OpenAPIAuthenticator(tokens *platformauth.TokenManager) openapi3filter.AuthenticationFunc {
	return func(_ context.Context, input *openapi3filter.AuthenticationInput) error {
		if input == nil || input.RequestValidationInput == nil || input.RequestValidationInput.Request == nil {
			return errs.Unauthorized("UNAUTHORIZED", "missing authentication credentials")
		}
		raw, ok := ExtractBearer(input.RequestValidationInput.Request)
		if !ok {
			return errs.Unauthorized("UNAUTHORIZED", "missing or malformed bearer token")
		}
		if _, err := tokens.VerifyAccessToken(raw); err != nil {
			return errs.Unauthorized("INVALID_TOKEN", "invalid or expired access token")
		}
		return nil
	}
}

// ProtectedOperations extracts operation IDs requiring OpenAPI security from spec.
func ProtectedOperations(spec *openapi3.T) map[string]bool {
	protected := make(map[string]bool)
	if spec == nil || spec.Paths == nil {
		return protected
	}
	for _, pathItem := range spec.Paths.Map() {
		for _, op := range pathItem.Operations() {
			if op != nil && op.OperationID != "" && op.Security != nil && len(*op.Security) > 0 {
				protected[op.OperationID] = true
			}
		}
	}
	return protected
}

// StrictAuthMiddleware attaches verified JWT Claims and user_id logging attr into handler ctx.
func StrictAuthMiddleware(tokens *platformauth.TokenManager, protectedOps map[string]bool, _ *slog.Logger) api.StrictMiddlewareFunc {
	return func(next api.StrictHandlerFunc, operationID string) api.StrictHandlerFunc {
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			raw, hasBearer := ExtractBearer(r)
			if protectedOps[operationID] {
				if !hasBearer {
					return nil, errs.Unauthorized("UNAUTHORIZED", "missing or malformed bearer token")
				}
				claims, err := tokens.VerifyAccessToken(raw)
				if err != nil {
					return nil, errs.Unauthorized("INVALID_TOKEN", "invalid or expired access token")
				}
				ctx = platformauth.WithClaims(ctx, claims)
				ctx = logger.WithUserID(ctx, claims.UserID.String())
			} else if hasBearer {
				if claims, err := tokens.VerifyAccessToken(raw); err == nil {
					ctx = platformauth.WithClaims(ctx, claims)
					ctx = logger.WithUserID(ctx, claims.UserID.String())
				}
			}
			return next(ctx, w, r, request)
		}
	}
}

// Authenticate enforces a valid Bearer JWT on standard chi http.Handler routes.
func Authenticate(tokens *platformauth.TokenManager, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := ExtractBearer(r)
			if !ok {
				respond.Error(w, r, log, errs.Unauthorized("UNAUTHORIZED", "missing or malformed bearer token"))
				return
			}
			claims, err := tokens.VerifyAccessToken(raw)
			if err != nil {
				respond.Error(w, r, log, errs.Unauthorized("INVALID_TOKEN", "invalid or expired access token"))
				return
			}
			ctx := platformauth.WithClaims(r.Context(), claims)
			ctx = logger.WithUserID(ctx, claims.UserID.String())
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UnwrapValidationAuthErr extracts *errs.Error from an openapi3filter SecurityError if wrapped.
func UnwrapValidationAuthErr(err error) (*errs.Error, bool) {
	var appErr *errs.Error
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}
