-- name: CreateAccessToken :exec
INSERT INTO access_tokens (token_hash, run_id, role, token_version)
VALUES ($1, $2, $3, $4);

-- name: GetActiveAccessToken :one
SELECT run_id, role FROM access_tokens
WHERE token_hash = $1 AND revoked_at IS NULL;