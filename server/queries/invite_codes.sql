-- name: CreateInviteCode :exec
INSERT INTO invite_codes (id, code_hash, label, daily_token_cap)
VALUES ($1, $2, $3, $4);