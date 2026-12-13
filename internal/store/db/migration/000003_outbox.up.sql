-- Events waiting to be delivered to the webhook receiver. An event is written
-- in the transaction of the change it describes, so neither exists without the
-- other, and is sent afterwards by the dispatcher.
CREATE TABLE outbox (
    -- Also the id the receiver sees, the same on every attempt.
    id              uuid PRIMARY KEY,
    event_type      text        NOT NULL,
    -- The exact request body. Not jsonb: that would reorder the keys, and every
    -- attempt must send the same bytes.
    payload         bytea       NOT NULL,
    status          text        NOT NULL DEFAULT 'pending',
    -- Counted when an attempt starts, so a crash in the middle counts too.
    attempts        integer     NOT NULL DEFAULT 0,
    -- When the event may be claimed. Claiming moves it forward by the lease.
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text        NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    delivered_at    timestamptz,
    CONSTRAINT outbox_status_check CHECK (status IN ('pending', 'delivered', 'failed')),
    CONSTRAINT outbox_delivered_at_check CHECK ((status = 'delivered') = (delivered_at IS NOT NULL))
);

CREATE INDEX outbox_pending_idx ON outbox (next_attempt_at) WHERE status = 'pending';
