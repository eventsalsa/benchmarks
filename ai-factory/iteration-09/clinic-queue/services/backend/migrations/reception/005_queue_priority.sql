ALTER TABLE reception.queue_board
    ADD COLUMN IF NOT EXISTS priority TEXT NOT NULL DEFAULT 'routine'
    CHECK (priority IN ('routine', 'urgent', 'emergency'));
