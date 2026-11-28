package user

import (
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/tulpar/tulpar-bg/internal/gen/api"
)

// ToAPIResponse converts domain User into the generated OpenAPI UserResponse.
func ToAPIResponse(u User) api.UserResponse {
	return api.UserResponse{
		Id:            u.ID,
		Email:         openapi_types.Email(u.Email),
		DisplayName:   u.DisplayName,
		Role:          api.UserResponseRole(u.Role),
		EmailVerified: u.EmailVerified,
		CreatedAt:     u.CreatedAt,
		UpdatedAt:     u.UpdatedAt,
	}
}
