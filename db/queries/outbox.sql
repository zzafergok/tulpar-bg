-- name: EnqueueOutbox :exec
INSERT INTO outbox_events (id, event_type, payload_json)
VALUES ($1, $2, $3);

-- name: FetchPendingOutbox :many
SELECT id, event_type, payload_json, processed_at, created_at
FROM outbox_events
WHERE processed_at IS NULL
ORDER BY created_at ASC
LIMIT $1;

-- name: MarkOutboxProcessed :exec
UPDATE outbox_events
SET processed_at = NOW()
WHERE id = $1;
