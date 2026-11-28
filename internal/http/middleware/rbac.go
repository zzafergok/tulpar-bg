package middleware

import (
	"log/slog"
	"net/http"

	"github.com/tulpar/tulpar-bg/internal/http/respond"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
)

// RequireRole rejects callers lacking any of the allowed roles in context claims.
func RequireRole(log *slog.Logger, allowed ...string) func(http.Handler) http.Handler {
	roleSet := make(map[string]struct{}, len(allowed))
	for _, role := range allowed {
		roleSet[role] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := platformauth.FromContext(r.Context())
			if !ok {
				respond.Error(w, r, log, errs.Unauthorized("UNAUTHORIZED", "missing authentication credentials"))
				return
			}
			if _, ok := roleSet[claims.Role]; !ok {
				respond.Error(w, r, log, errs.Forbidden("FORBIDDEN", "insufficient permissions"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
