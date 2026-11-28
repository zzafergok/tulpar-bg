package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/go-chi/chi/v5"
	oapinethttpmw "github.com/oapi-codegen/nethttp-middleware"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/tulpar/tulpar-bg/internal/config"
	"github.com/tulpar/tulpar-bg/internal/gen/api"
	"github.com/tulpar/tulpar-bg/internal/http/middleware"
	"github.com/tulpar/tulpar-bg/internal/http/respond"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
)

// RouterDeps holds all dependencies required to assemble the HTTP router.
type RouterDeps struct {
	Config           config.Config
	Logger           *slog.Logger
	Tokens           *platformauth.TokenManager
	Redis            *redis.Client
	Health           *HealthHandler
	StrictServer     api.StrictServerInterface
	IdempotencyStore middleware.IdempotencyStore
	RateLimitPerMin  int
}

// NewRouter builds the Chi router with security middleware, OpenAPI request validation,
// and strict module handlers.
func NewRouter(deps RouterDeps) (http.Handler, error) {
	spec, err := api.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load embedded openapi spec: %w", err)
	}
	spec.Servers = nil

	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Recover(deps.Logger))
	r.Use(middleware.Logging(deps.Logger))
	r.Use(func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "http.server")
	})
	r.Use(middleware.CORS(deps.Config.HTTP.CORSOrigins))
	r.Use(middleware.MaxBody(deps.Config.HTTP.MaxBodyBytes))

	rateLimit := deps.RateLimitPerMin
	if rateLimit <= 0 {
		rateLimit = 120
	}
	r.Use(middleware.RateLimit(deps.Redis, deps.Logger, rateLimit, time.Minute))

	if deps.Health != nil {
		r.Get("/health/live", deps.Health.Live)
		r.Get("/health/ready", deps.Health.Ready)
	}

	// Serve raw OpenAPI spec for inspection/docs tooling without auth.
	r.Get("/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		raw, specErr := api.GetSpecJSON()
		if specErr != nil {
			respond.Error(w, r, deps.Logger, specErr)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	})

	protectedOps := middleware.ProtectedOperations(spec)
	strictHandler := api.NewStrictHandlerWithOptions(
		deps.StrictServer,
		[]api.StrictMiddlewareFunc{
			middleware.StrictAuthMiddleware(deps.Tokens, protectedOps, deps.Logger),
		},
		api.StrictHTTPServerOptions{
			RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
				respond.Error(w, r, deps.Logger, errs.BadRequest("BAD_REQUEST", err.Error(), nil))
			},
			ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
				respond.Error(w, r, deps.Logger, err)
			},
		},
	)

	r.Group(func(apiRouter chi.Router) {
		apiRouter.Use(middleware.Idempotency(deps.IdempotencyStore, deps.Logger, 24*time.Hour))
		apiRouter.Use(oapinethttpmw.OapiRequestValidatorWithOptions(spec, &oapinethttpmw.Options{
			DoNotValidateServers: true,
			Skipper: func(r *http.Request) bool {
				return !strings.HasPrefix(r.URL.Path, "/api/")
			},
			Options: openapi3filter.Options{
				AuthenticationFunc: middleware.OpenAPIAuthenticator(deps.Tokens),
			},
			ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts oapinethttpmw.ErrorHandlerOpts) {
				if appErr, ok := middleware.UnwrapValidationAuthErr(err); ok {
					respond.Error(w, r, deps.Logger, appErr)
					return
				}
				status := opts.StatusCode
				code := "BAD_REQUEST"
				var secErr *openapi3filter.SecurityRequirementsError
				if errors.As(err, &secErr) {
					status = http.StatusUnauthorized
					code = "UNAUTHORIZED"
				} else {
					switch status {
					case http.StatusUnauthorized, http.StatusForbidden:
						code = "UNAUTHORIZED"
					case http.StatusNotFound:
						code = "NOT_FOUND"
					case http.StatusMethodNotAllowed:
						code = "METHOD_NOT_ALLOWED"
					default:
						if status == 0 || status == http.StatusBadRequest {
							status = http.StatusUnprocessableEntity
							code = "VALIDATION_ERROR"
						}
					}
				}
				respond.Error(w, r, deps.Logger, &errs.Error{
					Code:    code,
					Message: strings.TrimSpace(err.Error()),
					Status:  status,
				})
			},
		}))

		api.HandlerWithOptions(strictHandler, api.ChiServerOptions{
			BaseRouter: apiRouter,
			ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
				var appErr *errs.Error
				if errors.As(err, &appErr) {
					respond.Error(w, r, deps.Logger, appErr)
					return
				}
				respond.Error(w, r, deps.Logger, errs.BadRequest("BAD_REQUEST", err.Error(), nil))
			},
		})
	})

	return r, nil
}
