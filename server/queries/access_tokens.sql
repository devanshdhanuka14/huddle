-- name: CreateAccessToken :exec
INSERT INTO access_tokens (token_hash, run_id, role, token_version)
VALUES ($1, $2, $3, $4);