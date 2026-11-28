package middleware

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/tulpar/tulpar-bg/internal/http/respond"
	"github.com/tulpar/tulpar-bg/internal/platform/logger"
)

// RequestID ensures every request carries a UUIDv7 X-Request-Id header and context attribute.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get(respond.RequestIDHeader)
		if reqID == "" {
			if id, err := uuid.NewV7(); err == nil {
				reqID = id.String()
			} else {
				reqID = uuid.NewString()
			}
		}

		w.Header().Set(respond.RequestIDHeader, reqID)
		ctx := logger.WithRequestID(r.Context(), reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
