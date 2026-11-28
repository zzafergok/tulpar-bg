# Incident Response Runbook

## 1. Elevated 5xx / Unhandled Errors
1. Filter structured JSON logs by `level=ERROR` and correlate `request_id` (`X-Request-Id` response header returned to clients).
2. Trace downstream latency spans via configured OTLP collector (`OTEL_ENDPOINT`).
3. Verify `/health/ready` (`postgres` and `redis` check map).

## 2. Database Pool Saturation / Slow Queries
1. Check `DB_MAX_CONNS` and `DB_STATEMENT_TIMEOUT` (default `10s`).
2. Inspect active PostgreSQL queries exceeding timeout in `pg_stat_activity`.
3. Never enable `PPROF_ENABLED=true` on internet-facing ingress; enable temporarily only on the private `:9090` admin listener and capture CPU/goroutine profiles:
   ```bash
   go tool pprof http://127.0.0.1:9090/debug/pprof/goroutine
   ```

## 3. Refresh Token Reuse Alert (`auth.refresh_token_reused`)
- Automatic containment: presenting an already-rotated refresh token immediately revokes every session sharing that `family_id`.
- Query `audit_logs WHERE action = 'auth.refresh_token_reused'` for compromised `user_id` and instruct user to log in again.

## 4. River Job Backlog
- Inspect `river_job` table counts by `state` (`pending`, `retryable`, `discarded`).
- Scale `cmd/worker` replicas horizontally; PostgreSQL `SKIP LOCKED` coordinates workers safely without duplicate execution.
