package auth

import (
	"time"

	"github.com/google/uuid"
)

// DefaultRole is assigned to newly registered accounts.
const (
	DefaultRole = "user"
)

// User represents user identity fields required for authentication.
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

// Session models a refresh token family record.
type Session struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	FamilyID         uuid.UUID
	RefreshTokenHash string
	UserAgent        string
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
}

// Tokens contains issued access JWT and opaque refresh token pair.
type Tokens struct {
	AccessToken   string
	RefreshToken  string
	ExpiresInSecs int64
}

// Result combines user profile with issued token pair.
type Result struct {
	User   User
	Tokens Tokens
}

// RegisterInput captures registration request inputs.
type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
	UserAgent   string
}

// LoginInput captures login credentials and client metadata.
type LoginInput struct {
	Email     string
	Password  string
	UserAgent string
}
