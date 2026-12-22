-- name: CreateRun :one
-- Returns no row if client_request_id already exists (a retry); the caller then uses GetRunByClientRequestID.
INSERT INTO runs (id, status, goal, limits, model, prompt_version, invite_code_id, client_request_id)
VALUES ($1, 'running', $2, $3, $4, $5, $6, $7)
ON CONFLICT (client_request_id) DO NOTHING
RETURNING *;

-- name: GetRunByClientRequestID :one
SELECT * FROM runs
WHERE client_request_id = $1;

-- name: GetRun :one
SELECT * FROM runs
WHERE id = $1;

-- name: LockRun :one
-- Reads the run and locks its row until the transaction ends.
SELECT * FROM runs
WHERE id = $1
FOR UPDATE;

-- name: SetRunStatus :exec
UPDATE runs
SET status = $2, updated_at = now()
WHERE id = $1;