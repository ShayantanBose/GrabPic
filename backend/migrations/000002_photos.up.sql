CREATE TABLE IF NOT EXISTS photos (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id                UUID NOT NULL,
    uploader_id             UUID NOT NULL,
    r2_key                  TEXT NOT NULL UNIQUE,
    status                  VARCHAR(20) NOT NULL DEFAULT 'pending',
    fail_reason             TEXT,
    declared_size_bytes     BIGINT,
    declared_content_type   TEXT,
    size_bytes              BIGINT,
    content_type            TEXT,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_photos_event_id ON photos (event_id);
CREATE INDEX IF NOT EXISTS idx_photos_status ON photos (status);
