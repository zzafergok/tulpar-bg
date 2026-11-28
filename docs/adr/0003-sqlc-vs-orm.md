# ADR 0003: `sqlc` + `pgx/v5` + `goose` instead of Runtime ORM

## Status
Accepted

## Context
Reflection-based ORMs hide SQL execution costs, weaken PostgreSQL-specific optimizations (CTEs, partial unique indexes, keyset pagination), and move query errors to runtime.

## Decision
We write explicit PostgreSQL queries in `db/queries/*.sql` and compile them with `sqlc` against `db/migrations/*.sql` using `pgx/v5` directly. Migrations use `goose` embedded into the binary via `db/migrations/embed.go`.

## Consequences
- Zero runtime reflection overhead and compile-time checked scan targets.
- `repository.go` cleanly translates between `db.*` rows and pure domain models (`internal/modules/*/model.go`).
- Transaction propagation across service calls works uniformly via `database.WithTx` / `database.DBTXFromContext`.
