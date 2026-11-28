package auth

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/tulpar/tulpar-bg/internal/gen/api"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
)

// Handler implements authentication OpenAPI StrictServerInterface operations.
type Handler struct {
	svc *Service
}

// NewHandler creates an auth HTTP handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func toAuthEnvelope(res Result) api.AuthEnvelope {
	return api.AuthEnvelope{
		Success: true,
		Data: api.AuthData{
			User: api.UserResponse{
				Id:            res.User.ID,
				Email:         openapi_types.Email(res.User.Email),
				DisplayName:   res.User.DisplayName,
				Role:          api.UserResponseRole(res.User.Role),
				EmailVerified: res.User.EmailVerified,
				CreatedAt:     res.User.CreatedAt,
				UpdatedAt:     res.User.UpdatedAt,
			},
			AccessToken:   res.Tokens.AccessToken,
			RefreshToken:  res.Tokens.RefreshToken,
			ExpiresInSecs: res.Tokens.ExpiresInSecs,
		},
	}
}

// Register handles POST /api/v1/auth/register.
func (h *Handler) Register(ctx context.Context, req api.RegisterRequestObject) (api.RegisterResponseObject, error) {
	if req.Body == nil {
		return nil, errs.BadRequest("INVALID_BODY", "request body is required", nil)
	}
	res, err := h.svc.Register(ctx, RegisterInput{
		Email:       string(req.Body.Email),
		Password:    req.Body.Password,
		DisplayName: req.Body.DisplayName,
	})
	if err != nil {
		return nil, err
	}
	return api.Register201JSONResponse(toAuthEnvelope(res)), nil
}

// Login handles POST /api/v1/auth/login.
func (h *Handler) Login(ctx context.Context, req api.LoginRequestObject) (api.LoginResponseObject, error) {
	if req.Body == nil {
		return nil, errs.BadRequest("INVALID_BODY", "request body is required", nil)
	}
	res, err := h.svc.Login(ctx, LoginInput{
		Email:    string(req.Body.Email),
		Password: req.Body.Password,
	})
	if err != nil {
		return nil, err
	}
	return api.Login200JSONResponse(toAuthEnvelope(res)), nil
}

// RefreshToken handles POST /api/v1/auth/refresh.
func (h *Handler) RefreshToken(ctx context.Context, req api.RefreshTokenRequestObject) (api.RefreshTokenResponseObject, error) {
	if req.Body == nil {
		return nil, errs.BadRequest("INVALID_BODY", "request body is required", nil)
	}
	res, err := h.svc.Refresh(ctx, req.Body.RefreshToken, "")
	if err != nil {
		return nil, err
	}
	return api.RefreshToken200JSONResponse(toAuthEnvelope(res)), nil
}

// Logout handles POST /api/v1/auth/logout.
func (h *Handler) Logout(ctx context.Context, req api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	if req.Body == nil {
		return nil, errs.BadRequest("INVALID_BODY", "request body is required", nil)
	}
	if err := h.svc.Logout(ctx, req.Body.RefreshToken); err != nil {
		return nil, err
	}
	return api.Logout200JSONResponse{
		Success: true,
		Data:    api.OkFlag{Ok: true},
	}, nil
}

// LogoutAll handles POST /api/v1/auth/logout-all.
func (h *Handler) LogoutAll(ctx context.Context, _ api.LogoutAllRequestObject) (api.LogoutAllResponseObject, error) {
	claims, ok := platformauth.FromContext(ctx)
	if !ok {
		return nil, ErrUnauthorized
	}
	if err := h.svc.LogoutAll(ctx, claims.UserID); err != nil {
		return nil, err
	}
	return api.LogoutAll200JSONResponse{
		Success: true,
		Data:    api.OkFlag{Ok: true},
	}, nil
}

// VerifyEmail handles POST /api/v1/auth/verify-email.
func (h *Handler) VerifyEmail(ctx context.Context, req api.VerifyEmailRequestObject) (api.VerifyEmailResponseObject, error) {
	if req.Body == nil {
		return nil, errs.BadRequest("INVALID_BODY", "request body is required", nil)
	}
	if err := h.svc.VerifyEmail(ctx, req.Body.Token); err != nil {
		return nil, err
	}
	return api.VerifyEmail200JSONResponse{
		Success: true,
		Data:    api.OkFlag{Ok: true},
	}, nil
}

// ForgotPassword handles POST /api/v1/auth/forgot-password.
func (h *Handler) ForgotPassword(ctx context.Context, req api.ForgotPasswordRequestObject) (api.ForgotPasswordResponseObject, error) {
	if req.Body == nil {
		return nil, errs.BadRequest("INVALID_BODY", "request body is required", nil)
	}
	if err := h.svc.ForgotPassword(ctx, string(req.Body.Email)); err != nil {
		return nil, err
	}
	return api.ForgotPassword200JSONResponse{
		Success: true,
		Data:    api.OkFlag{Ok: true},
	}, nil
}

// ResetPassword handles POST /api/v1/auth/reset-password.
func (h *Handler) ResetPassword(ctx context.Context, req api.ResetPasswordRequestObject) (api.ResetPasswordResponseObject, error) {
	if req.Body == nil {
		return nil, errs.BadRequest("INVALID_BODY", "request body is required", nil)
	}
	if err := h.svc.ResetPassword(ctx, req.Body.Token, req.Body.NewPassword); err != nil {
		return nil, err
	}
	return api.ResetPassword200JSONResponse{
		Success: true,
		Data:    api.OkFlag{Ok: true},
	}, nil
}
