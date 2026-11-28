# ADR 0002: Spec-First OpenAPI with `oapi-codegen`

## Status
Accepted

## Context
Hand-maintained DTO structs, Swagger comments, and validation tags frequently drift from documentation and break frontend/mobile codegen.

## Decision
`api/openapi.yaml` is the single source of truth for HTTP routes, schemas, error envelopes, and security scopes. `oapi-codegen` generates `StrictServerInterface` and model structs into `internal/gen/api/api.gen.go`, paired with `nethttp-middleware` request/security validation at runtime.

## Consequences
- Request schema mismatches fail deterministically before handlers execute.
- Handlers receive typed `*RequestObject` structs and return typed `*ResponseObject` envelopes or `*errs.Error`.
- CI runs `task generate` and fails on any uncommitted diff under `internal/gen/`.
