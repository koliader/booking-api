-- name: InsertOutboxEvent :exec
INSERT INTO outbox (id, event_type, payload)
VALUES ($1, $2, $3);

-- name: ClaimOutboxEvent :one
-- Takes the event that has been due the longest and hides it from other
-- dispatchers for the lease. SKIP LOCKED keeps two of them from waiting for, or
-- taking, the same row; the lease keeps the event theirs after this statement
-- commits, while the request is on its way.
UPDATE outbox
SET attempts = attempts + 1,
    next_attempt_at = now() + make_interval(secs => sqlc.arg(lease_seconds)::float8)
WHERE id = (
    SELECT o.id FROM outbox o
    WHERE o.status = 'pending' AND o.next_attempt_at <= now()
    ORDER BY o.next_attempt_at
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
RETURNING id, event_type, payload, attempts;

-- name: MarkOutboxEventDelivered :exec
-- Holds whoever owns the lease now: the receiver has the event.
UPDATE outbox
SET status = 'delivered', delivered_at = now(), last_error = ''
WHERE id = $1 AND status <> 'delivered';

-- name: RetryOutboxEvent :exec
-- Only for the attempt that holds the lease (same attempts), so a dispatcher
-- that lost it cannot undo a later one's result.
UPDATE outbox
SET next_attempt_at = now() + make_interval(secs => sqlc.arg(delay_seconds)::float8),
    last_error = sqlc.arg(last_error)
WHERE id = sqlc.arg(id) AND attempts = sqlc.arg(attempts) AND status = 'pending';

-- name: MarkOutboxEventFailed :exec
UPDATE outbox
SET status = 'failed', last_error = sqlc.arg(last_error)
WHERE id = sqlc.arg(id) AND attempts = sqlc.arg(attempts) AND status = 'pending';

-- name: DeleteDeliveredOutboxEvents :execrows
DELETE FROM outbox
WHERE status = 'delivered'
  AND delivered_at < now() - make_interval(secs => sqlc.arg(older_than_seconds)::float8);

-- name: CountUndeliveredOutboxEvents :many
-- One row for each status that has events.
SELECT status, count(*) AS events, min(created_at)::timestamptz AS oldest_created_at
FROM outbox
WHERE status <> 'delivered'
GROUP BY status;

-- name: RequeueFailedOutboxEvents :execrows
UPDATE outbox
SET status = 'pending', attempts = 0, next_attempt_at = now()
WHERE status = 'failed';
