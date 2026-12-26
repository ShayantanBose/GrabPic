CREATE TABLE IF NOT EXISTS event_memberships (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id    UUID NOT NULL,
    user_id     UUID NOT NULL,
    role        VARCHAR(20) NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_event_memberships_event_id ON event_memberships (event_id);
CREATE INDEX IF NOT EXISTS idx_event_memberships_user_id ON event_memberships (user_id);
