package audit

import (
	"time"

	"github.com/google/uuid"
)

// Entry captures an immutable security or domain audit event.
type Entry struct {
	ID        uuid.UUID
	UserID    *uuid.UUID
	Action    string
	Entity    string
	EntityID  string
	Metadata  map[string]any
	CreatedAt time.Time
}
