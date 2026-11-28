package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/tulpar/tulpar-bg/internal/http/respond"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
)

// IdempotencyRecord stores a cached HTTP response for replay on duplicate Idempotency-Key headers.
type IdempotencyRecord struct {
	Key         string
	RequestHash string
	StatusCode  int
	BodyJSON    []byte
	ExpiresAt   time.Time
}

// IdempotencyStore abstracts persistence of idempotency records so middleware stays DB-decoupled.
type IdempotencyStore interface {
	GetIdempotencyRecord(ctx context.Context, key string) (IdempotencyRecord, error)
	PutIdempotencyRecord(ctx context.Context, rec IdempotencyRecord) error
}

// ErrIdempotencyNotFound indicates no active idempotency entry exists for the given key.
var ErrIdempotencyNotFound = errors.New("idempotency key not found")

type captureResponseWriter struct {
	http.ResponseWriter
	statusCode int
	buf        bytes.Buffer
}

func (c *captureResponseWriter) WriteHeader(code int) {
	c.statusCode = code
	c.ResponseWriter.WriteHeader(code)
}

func (c *captureResponseWriter) Write(b []byte) (int, error) {
	if c.statusCode == 0 {
		c.statusCode = http.StatusOK
	}
	_, _ = c.buf.Write(b)
	n, err := c.ResponseWriter.Write(b)
	if err != nil {
		return n, fmt.Errorf("write captured response: %w", err)
	}
	return n, nil
}

// Idempotency caches mutating responses when callers provide an Idempotency-Key header.
func Idempotency(store IdempotencyStore, log *slog.Logger, ttl time.Duration) func(http.Handler) http.Handler {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if store == nil || (r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch) {
				next.ServeHTTP(w, r)
				return
			}

			key := r.Header.Get("Idempotency-Key")
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}

			bodyBytes, err := io.ReadAll(r.Body)
			if err != nil {
				respond.Error(w, r, log, errs.BadRequest("INVALID_BODY", "unable to read request body", nil))
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

			hashBytes := sha256.Sum256(append([]byte(r.Method+" "+r.URL.Path+":"), bodyBytes...))
			reqHash := hex.EncodeToString(hashBytes[:])

			existing, err := store.GetIdempotencyRecord(r.Context(), key)
			if err == nil {
				if existing.RequestHash != reqHash {
					respond.Error(w, r, log, errs.Conflict("IDEMPOTENCY_CONFLICT", "Idempotency-Key reused with different request payload"))
					return
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Idempotency-Replayed", "true")
				w.WriteHeader(existing.StatusCode)
				_, _ = w.Write(existing.BodyJSON)
				return
			}
			if !errors.Is(err, ErrIdempotencyNotFound) {
				log.WarnContext(r.Context(), "idempotency lookup failed", slog.Any("error", err))
			}

			cw := &captureResponseWriter{ResponseWriter: w}
			next.ServeHTTP(cw, r)

			if cw.statusCode >= http.StatusOK && cw.statusCode < http.StatusInternalServerError {
				if putErr := store.PutIdempotencyRecord(r.Context(), IdempotencyRecord{
					Key:         key,
					RequestHash: reqHash,
					StatusCode:  cw.statusCode,
					BodyJSON:    cw.buf.Bytes(),
					ExpiresAt:   time.Now().UTC().Add(ttl),
				}); putErr != nil {
					log.WarnContext(r.Context(), "idempotency store failed", slog.Any("error", putErr))
				}
			}
		})
	}
}
