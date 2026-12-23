CREATE TABLE IF NOT EXISTS consultation.poison_messages (
    id UUID PRIMARY KEY,
    topic TEXT NOT NULL,
    message_uuid TEXT NOT NULL,
    metadata JSONB NOT NULL,
    payload BYTEA NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'replayed')),
    replay_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    replayed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS poison_messages_pending_idx
    ON consultation.poison_messages (created_at, id)
    WHERE status = 'pending';
