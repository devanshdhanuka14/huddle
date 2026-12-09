-- server/queries/events.sql

-- name: BumpRunSeq :one
-- Locks the run's row and returns the next seq. Must run in the same transaction as InsertEvent.
UPDATE runs
SET last_seq = last_seq + 1, updated_at = now()
WHERE id = $1
RETURNING last_seq;

-- name: InsertEvent :one
INSERT INTO events (run_id, seq, type, actor, payload)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: ListEventsAfter :many
SELECT * FROM events
WHERE run_id = $1 AND seq > $2
ORDER BY seq
LIMIT $3;