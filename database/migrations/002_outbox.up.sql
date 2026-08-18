-- 002: Outbox table for reliable Kafka delivery (Transactional Outbox pattern)
CREATE TABLE outbox (
    id          BIGSERIAL PRIMARY KEY,
    payload     JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at     TIMESTAMPTZ
);

CREATE INDEX idx_outbox_pending ON outbox (id) WHERE sent_at IS NULL;
