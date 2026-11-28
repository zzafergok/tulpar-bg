package user

import (
	"time"

	"github.com/google/uuid"
)

// Supported user authorization roles.
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

// User represents a persisted domain user without leaking sensitive internals.
type User struct {
	ID            uuid.UUID
	Email         string
	PasswordHash  string
	DisplayName   string
	Role          string
	EmailVerified bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ListResult represents a cursor-paginated user slice.
type ListResult struct {
	Items      []User
	NextCursor *uuid.UUID
	HasMore    bool
}

// CreateInput captures validated parameters for admin user creation.
type CreateInput struct {
	Email       string
	Password    string
	DisplayName string
	Role        string
}
