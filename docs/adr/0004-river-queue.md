# ADR 0004: River Queue for Transactional Background Jobs

## Status
Accepted

## Context
Publishing background tasks (emails, webhooks, cleanup) to an external broker outside the PostgreSQL transaction creates dual-write race conditions (a committed DB row without a queued job, or a queued job running before commit).

## Decision
Background jobs run through `riverqueue/river` backed by PostgreSQL (`riverpgxv5`). Handlers/services enqueue via `queue.InsertTx(ctx, ...)`, which atomically joins the active `pgx.Tx` when present. Periodic cleanup jobs register on `cmd/worker`.

## Consequences
- Jobs never fire for rolled-back transactions and are never lost after commit.
- Separate `cmd/api` (enqueue-only) and `cmd/worker` processes scale independently while sharing transactional PostgreSQL state.
