package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/tulpar/tulpar-bg/internal/http/respond"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
)

// Recover catches handler panics, logs stack traces, and writes a structured 500 response.
func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func(req *http.Request) {
				if rec := recover(); rec != nil {
					log.ErrorContext(req.Context(), "panic recovered",
						slog.Any("panic", rec),
						slog.String("stack", string(debug.Stack())),
					)
					respond.Error(w, req, log, errs.Wrap("INTERNAL_ERROR", "an unexpected error occurred", http.StatusInternalServerError, nil))
				}
			}(r)
			next.ServeHTTP(w, r)
		})
	}
}
