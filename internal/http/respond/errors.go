// Package respond encodes canonical JSON success and error HTTP envelopes.
package respond

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/tulpar/tulpar-bg/internal/gen/api"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
)

// Error translates any error into the canonical OpenAPI ErrorEnvelope without leaking internals.
func Error(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	reqID := w.Header().Get(RequestIDHeader)
	if reqID == "" {
		reqID = r.Header.Get(RequestIDHeader)
	}

	var appErr *errs.Error
	if errors.As(err, &appErr) {
		if appErr.Status >= http.StatusInternalServerError {
			log.ErrorContext(r.Context(), "internal error handled",
				slog.String("code", appErr.Code),
				slog.Any("error", appErr),
			)
		}
		var reqIDPtr *string
		if reqID != "" {
			reqIDPtr = &reqID
		}
		JSON(w, appErr.Status, api.ErrorEnvelope{
			Success: false,
			Error: api.ErrorDetail{
				Code:    appErr.Code,
				Message: appErr.Message,
				Details: appErr.Details,
			},
			RequestId: reqIDPtr,
		})
		return
	}

	log.ErrorContext(r.Context(), "unhandled error", slog.Any("error", err))
	var reqIDPtr *string
	if reqID != "" {
		reqIDPtr = &reqID
	}
	JSON(w, http.StatusInternalServerError, api.ErrorEnvelope{
		Success: false,
		Error: api.ErrorDetail{
			Code:    "INTERNAL_ERROR",
			Message: "an unexpected error occurred",
		},
		RequestId: reqIDPtr,
	})
}
