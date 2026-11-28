// Package pagination provides safe keyset cursor parameter normalization.
package pagination

import "github.com/google/uuid"

// Cursor specifies keyset pagination parameters.
type Cursor struct {
	AfterID *uuid.UUID
	Limit   int
}

// Clamp returns a safe cursor with limit bounded between 1 and 100.
func Clamp(afterID *uuid.UUID, limit int) Cursor {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return Cursor{AfterID: afterID, Limit: limit}
}
