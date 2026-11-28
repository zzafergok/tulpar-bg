# Deploy Runbook

## Architecture Components
- **API (`cmd/api`)**: Stateless HTTP server on `:8080` + internal metrics/pprof server on `:9090`.
- **Worker (`cmd/worker`)**: River background job processor (`auth.send_verification_email`, `auth.send_password_reset_email`, `audit.cleanup_expired_records`).
- **CLI (`cmd/cli`)**: Database migration, seeding, admin bootstrap, and container readiness tool.

## Rollout Order (Zero-Downtime)
1. **Run backwards-compatible migrations first** (always additive columns/tables before code references them):
   ```bash
   ./cli migrate up
   ```
   This applies both application `goose` migrations and `river` queue schema migrations.
2. **Verify healthcheck against target Postgres and Redis**:
   ```bash
   ./cli healthcheck
   ```
3. **Roll out worker and API containers** behind load balancer using `/health/ready` readiness checks and `/health/live` liveness checks.
4. **Monitor internal metrics (`:9090/metrics`)** for HTTP error spikes, latency regressions, and DB pool exhaustion.

## Graceful Shutdown
Both `api` and `worker` handle `SIGINT`/`SIGTERM`:
- HTTP listeners stop accepting new requests and drain in-flight connections up to `HTTP_SHUTDOWN_TIMEOUT` (default `20s`).
- River workers complete active jobs cleanly up to `20s` before closing pools.
