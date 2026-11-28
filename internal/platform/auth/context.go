// Package auth provides JWT signing/verification, Argon2id hashing, and request claim context.
package auth

import (
	"context"

	"github.com/google/uuid"
)

// Claims represents authenticated caller identity extracted from an access JWT.
type Claims struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	Role      string
}

type claimsCtxKey struct{}

// WithClaims stores authenticated Claims inside ctx.
func WithClaims(ctx context.Context, claims Claims) context.Context {
	return context.WithValue(ctx, claimsCtxKey{}, claims)
}

// FromContext extracts authenticated Claims from ctx if present.
func FromContext(ctx context.Context) (Claims, bool) {
	claims, ok := ctx.Value(claimsCtxKey{}).(Claims)
	return claims, ok && claims.UserID != uuid.Nil
}
