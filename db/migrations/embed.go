// Package migrations embeds SQL database migration files for goose.
package migrations

import "embed"

// FS embeds SQL database migrations into compiled binaries (API, worker, CLI).
//
//go:embed *.sql
var FS embed.FS
