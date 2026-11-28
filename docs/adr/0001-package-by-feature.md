# ADR 0001: Package-by-Feature under `internal/`

## Status
Accepted

## Context
Layered Go templates (`controllers/`, `services/`, `repositories/`) scatter a single domain concept across multiple packages and encourage circular imports or leaked internal models. Conversely, clean/hexagonal abstractions with excessive interfaces create boilerplate in Go.

## Decision
We organize business domains under `internal/modules/<feature>/` (`auth`, `user`, `audit`), where each feature owns its `model.go`, `errors.go`, `repository.go`, `service.go`, `handler.go`, `jobs.go`, and colocated `*_test.go` files. Cross-module imports are forbidden; `.golangci.yml` enforces boundaries via `depguard`:
- `internal/platform/**` may never import `internal/modules/**` or `internal/http/**`.
- `internal/gen/db` may only be imported in `repository.go`, `platform/database`, `platform/queue`, and `internal/app`.
- Modules collaborate via consumer-defined interfaces wired exclusively in `internal/app`.

## Consequences
- Features can be added, refactored, or removed cohesively without touching unrelated modules.
- Domain structs never expose `sqlc` or `pgtype` details outside `repository.go`.
