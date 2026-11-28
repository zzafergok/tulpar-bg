package middleware

import (
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/httprate"
	httprateredis "github.com/go-chi/httprate-redis"
	"github.com/redis/go-redis/v9"

	"github.com/tulpar/tulpar-bg/internal/http/respond"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
)

// RateLimit constructs an HTTP rate limiter backed by Redis when available, falling back to memory.
func RateLimit(redisClient *redis.Client, log *slog.Logger, requests int, window time.Duration) func(http.Handler) http.Handler {
	opts := []httprate.Option{
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			respond.Error(w, r, log, errs.Wrap("RATE_LIMITED", "too many requests, please try again later", http.StatusTooManyRequests, nil))
		}),
	}
	if redisClient != nil {
		host, portStr, err := net.SplitHostPort(redisClient.Options().Addr)
		port := uint16(6379)
		if err == nil {
			if p, parseErr := strconv.ParseUint(portStr, 10, 16); parseErr == nil {
				port = uint16(p)
			}
		} else {
			host = redisClient.Options().Addr
		}
		opts = append(opts, httprateredis.WithRedisLimitCounter(&httprateredis.Config{
			Host: host,
			Port: port,
		}))
	}
	keyFn := func(r *http.Request) (string, error) {
		return httprate.CanonicalizeIP(r.RemoteAddr), nil
	}
	return httprate.LimitBy(requests, window, keyFn, opts...)
}
