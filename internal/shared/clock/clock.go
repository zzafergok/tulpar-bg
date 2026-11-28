// Package clock provides deterministic wall-clock abstractions for testable domain logic.
package clock

import "time"

// Clock abstracts wall-clock time for deterministic unit testing.
type Clock interface {
	Now() time.Time
}

// SystemClock returns current UTC time.
type SystemClock struct{}

// Now returns the current UTC timestamp.
func (SystemClock) Now() time.Time {
	return time.Now().UTC()
}
