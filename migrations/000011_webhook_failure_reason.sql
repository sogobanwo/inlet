-- migrate:up
ALTER TABLE webhook_events ADD COLUMN failure_reason TEXT;

-- migrate:down
ALTER TABLE webhook_events DROP COLUMN IF EXISTS failure_reason;
