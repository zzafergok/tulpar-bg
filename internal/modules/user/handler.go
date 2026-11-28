package user

import (
	"context"

	"github.com/google/uuid"

	"github.com/tulpar/tulpar-bg/internal/gen/api"
	platformauth "github.com/tulpar/tulpar-bg/internal/platform/auth"
	"github.com/tulpar/tulpar-bg/internal/shared/errs"
	"github.com/tulpar/tulpar-bg/internal/shared/pagination"
)

// Handler implements user-facing OpenAPI StrictServerInterface methods.
type Handler struct {
	svc *Service
}

// NewHandler creates a user HTTP handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// GetMe handles GET /api/v1/users/me.
func (h *Handler) GetMe(ctx context.Context, _ api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	claims, ok := platformauth.FromContext(ctx)
	if !ok {
		return nil, errs.Unauthorized("UNAUTHORIZED", "missing authentication credentials")
	}
	u, err := h.svc.GetMe(ctx, claims.UserID)
	if err != nil {
		return nil, err
	}
	return api.GetMe200JSONResponse{
		Success: true,
		Data:    ToAPIResponse(u),
	}, nil
}

// UpdateMe handles PATCH /api/v1/users/me.
func (h *Handler) UpdateMe(ctx context.Context, req api.UpdateMeRequestObject) (api.UpdateMeResponseObject, error) {
	claims, ok := platformauth.FromContext(ctx)
	if !ok {
		return nil, errs.Unauthorized("UNAUTHORIZED", "missing authentication credentials")
	}
	if req.Body == nil {
		return nil, errs.BadRequest("INVALID_BODY", "request body is required", nil)
	}
	u, err := h.svc.UpdateMe(ctx, claims.UserID, req.Body.DisplayName)
	if err != nil {
		return nil, err
	}
	return api.UpdateMe200JSONResponse{
		Success: true,
		Data:    ToAPIResponse(u),
	}, nil
}

// ListUsers handles GET /api/v1/users (admin only).
func (h *Handler) ListUsers(ctx context.Context, req api.ListUsersRequestObject) (api.ListUsersResponseObject, error) {
	claims, ok := platformauth.FromContext(ctx)
	if !ok {
		return nil, errs.Unauthorized("UNAUTHORIZED", "missing authentication credentials")
	}
	var afterID *uuid.UUID
	if req.Params.AfterId != nil {
		id := uuid.UUID(*req.Params.AfterId)
		afterID = &id
	}
	limit := 20
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	res, err := h.svc.List(ctx, claims.Role, pagination.Clamp(afterID, limit))
	if err != nil {
		return nil, err
	}

	items := make([]api.UserResponse, 0, len(res.Items))
	for _, u := range res.Items {
		items = append(items, ToAPIResponse(u))
	}

	return api.ListUsers200JSONResponse{
		Success: true,
		Data:    items,
		Meta: api.CursorMeta{
			NextCursor: res.NextCursor,
			HasMore:    res.HasMore,
		},
	}, nil
}

// AdminCreateUser handles POST /api/v1/users (admin only).
func (h *Handler) AdminCreateUser(ctx context.Context, req api.AdminCreateUserRequestObject) (api.AdminCreateUserResponseObject, error) {
	claims, ok := platformauth.FromContext(ctx)
	if !ok {
		return nil, errs.Unauthorized("UNAUTHORIZED", "missing authentication credentials")
	}
	if req.Body == nil {
		return nil, errs.BadRequest("INVALID_BODY", "request body is required", nil)
	}
	role := RoleUser
	if req.Body.Role != nil {
		role = string(*req.Body.Role)
	}
	u, err := h.svc.AdminCreate(ctx, claims.UserID, claims.Role, CreateInput{
		Email:       string(req.Body.Email),
		Password:    req.Body.Password,
		DisplayName: req.Body.DisplayName,
		Role:        role,
	})
	if err != nil {
		return nil, err
	}
	return api.AdminCreateUser201JSONResponse{
		Success: true,
		Data:    ToAPIResponse(u),
	}, nil
}

// GetUser handles GET /api/v1/users/{id}.
func (h *Handler) GetUser(ctx context.Context, req api.GetUserRequestObject) (api.GetUserResponseObject, error) {
	claims, ok := platformauth.FromContext(ctx)
	if !ok {
		return nil, errs.Unauthorized("UNAUTHORIZED", "missing authentication credentials")
	}
	u, err := h.svc.GetByID(ctx, claims.UserID, claims.Role, uuid.UUID(req.Id))
	if err != nil {
		return nil, err
	}
	return api.GetUser200JSONResponse{
		Success: true,
		Data:    ToAPIResponse(u),
	}, nil
}

// DeleteUser handles DELETE /api/v1/users/{id} (admin only).
func (h *Handler) DeleteUser(ctx context.Context, req api.DeleteUserRequestObject) (api.DeleteUserResponseObject, error) {
	claims, ok := platformauth.FromContext(ctx)
	if !ok {
		return nil, errs.Unauthorized("UNAUTHORIZED", "missing authentication credentials")
	}
	if err := h.svc.Delete(ctx, claims.UserID, claims.Role, uuid.UUID(req.Id)); err != nil {
		return nil, err
	}
	return api.DeleteUser200JSONResponse{
		Success: true,
		Data:    api.OkFlag{Ok: true},
	}, nil
}
