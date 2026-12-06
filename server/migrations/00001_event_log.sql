-- server/migrations/00001_event_log.sql

-- +goose Up

-- Who may create runs. Each code is one "user" for the daily token cap.
-- Only a hash of the code is stored, never the code itself.
CREATE TABLE invite_codes (
    id              uuid PRIMARY KEY,
    code_hash       bytea NOT NULL UNIQUE,
    label           text NOT NULL,
    daily_token_cap bigint NOT NULL CHECK (daily_token_cap > 0),
    created_at      timestamptz NOT NULL DEFAULT now(),
    disabled_at     timestamptz
);

-- Current state of each run. last_seq is the run's gap-free event counter.
CREATE TABLE runs (
    id                uuid PRIMARY KEY,
    status            text NOT NULL
                      CHECK (status IN ('running', 'paused', 'completed', 'failed', 'cancelled')),
    goal              text NOT NULL CHECK (char_length(goal) BETWEEN 1 AND 2000),
    limits            jsonb NOT NULL,
    model             text NOT NULL,
    prompt_version    text NOT NULL,
    parent_run_id     uuid REFERENCES runs (id),
    fork_seq          bigint,
    lineage_depth     int NOT NULL DEFAULT 0 CHECK (lineage_depth BETWEEN 0 AND 5),
    last_seq          bigint NOT NULL DEFAULT 0 CHECK (last_seq >= 0),
    invite_code_id    uuid NOT NULL REFERENCES invite_codes (id),
    client_request_id uuid NOT NULL UNIQUE,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    -- A fork has both a parent and a fork point; a normal run has neither.
    CHECK ((parent_run_id IS NULL) = (fork_seq IS NULL))
);

CREATE INDEX runs_parent_idx ON runs (parent_run_id) WHERE parent_run_id IS NOT NULL;
CREATE INDEX runs_active_idx ON runs (status) WHERE status IN ('running', 'paused');

-- The append-only history. (run_id, seq) is the primary key, so a seq can never repeat.
CREATE TABLE events (
    run_id         uuid NOT NULL REFERENCES runs (id),
    seq            bigint NOT NULL CHECK (seq > 0),
    type           text NOT NULL CHECK (type IN (
                       'run_created', 'instruction_received', 'run_paused', 'run_resumed',
                       'run_cancelled', 'step_attempt_started', 'step_attempt_failed',
                       'step_completed', 'run_completed', 'run_failed')),
    schema_version int NOT NULL DEFAULT 1,
    actor          jsonb NOT NULL,
    payload        jsonb NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, seq),
    CHECK (octet_length(payload::text) <= 32768)
);

-- Idempotency: the same client action_id can be stored at most once per run.
CREATE UNIQUE INDEX events_action_id_uniq
    ON events (run_id, (payload ->> 'action_id'))
    WHERE payload ? 'action_id';

-- Append-only, enforced by the database itself.
-- +goose StatementBegin
CREATE FUNCTION events_reject_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'events is append-only: % is not allowed', TG_OP;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER events_no_update_delete
    BEFORE UPDATE OR DELETE ON events
    FOR EACH ROW EXECUTE FUNCTION events_reject_change();

CREATE TRIGGER events_no_truncate
    BEFORE TRUNCATE ON events
    FOR EACH STATEMENT EXECUTE FUNCTION events_reject_change();

-- Share-link tokens. Tokens are derived with HMAC and never stored;
-- only their SHA-256 hash is kept, for lookup. Bumping token_version revokes a link.
CREATE TABLE access_tokens (
    token_hash    bytea PRIMARY KEY,
    run_id        uuid NOT NULL REFERENCES runs (id),
    role          text NOT NULL CHECK (role IN ('owner', 'editor', 'viewer')),
    token_version int NOT NULL DEFAULT 1 CHECK (token_version > 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    revoked_at    timestamptz,
    UNIQUE (run_id, role, token_version)
);

-- Daily quota counters, one row per (day, scope). Changed only with conditional
-- UPDATEs (... WHERE used + n <= cap), so concurrent runs can't exceed a cap.
-- day is the date in US Pacific time, matching when the provider's quotas reset.
-- The global row uses the all-zeros UUID as its scope_id.
CREATE TABLE daily_usage (
    day           date NOT NULL,
    scope         text NOT NULL CHECK (scope IN ('global', 'invite')),
    scope_id      uuid NOT NULL,
    tokens_used   bigint NOT NULL DEFAULT 0 CHECK (tokens_used >= 0),
    requests_used int    NOT NULL DEFAULT 0 CHECK (requests_used >= 0),
    searches_used int    NOT NULL DEFAULT 0 CHECK (searches_used >= 0),
    PRIMARY KEY (day, scope, scope_id),
    CHECK ((scope = 'global') = (scope_id = '00000000-0000-0000-0000-000000000000'))
);

-- +goose Down
DROP TABLE daily_usage;
DROP TABLE access_tokens;
DROP TABLE events;
DROP FUNCTION events_reject_change();
DROP TABLE runs;
DROP TABLE invite_codes;