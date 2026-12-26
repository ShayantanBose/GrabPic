CREATE TABLE IF NOT EXISTS users (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username              TEXT NOT NULL UNIQUE,
    email                 TEXT NOT NULL UNIQUE,
    password              TEXT NOT NULL,
    verified              BOOLEAN NOT NULL DEFAULT FALSE,
    confirm_selector      TEXT,
    confirm_verifier      TEXT,
    confirm_token_expiry  TIMESTAMPTZ,
    oauth_provider        TEXT,
    oauth_uid             TEXT,
    oauth_access_token    TEXT,
    oauth_expiry          TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_users_confirm_selector ON users (confirm_selector);

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_oauth_provider_uid ON users (oauth_provider, oauth_uid);

CREATE TABLE IF NOT EXISTS outbox_jobs (
    id               BIGSERIAL PRIMARY KEY,
    idempotency_key  TEXT NOT NULL UNIQUE,
    job_type         TEXT NOT NULL,
    payload          JSONB NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    dispatched_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_outbox_status ON outbox_jobs (status);
CREATE INDEX IF NOT EXISTS idx_outbox_job_type ON outbox_jobs (job_type);

CREATE TABLE IF NOT EXISTS known_devices (
    id             BIGSERIAL PRIMARY KEY,
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    fingerprint    TEXT NOT NULL,
    first_seen_ip  TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_known_devices_user_fp ON known_devices (user_id, fingerprint);

CREATE TABLE IF NOT EXISTS login_events (
    id           BIGSERIAL PRIMARY KEY,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    fingerprint  TEXT,
    ip           TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_login_events_user_id ON login_events (user_id);

UPDATE outbox_jobs
SET payload = jsonb_set(payload, '{user_id}', to_jsonb((payload->>'user_id')::text))
WHERE status = 'pending' AND payload ? 'user_id';
