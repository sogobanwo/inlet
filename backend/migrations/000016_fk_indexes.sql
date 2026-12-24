-- migrate:up transaction:false

-- OPS-2 finding. webhook_events.transaction_id is ON DELETE SET NULL, and nothing
-- indexed it. For every transaction row deleted (directly, or by a cascade from
-- a monitored account or chain) Postgres runs
--   UPDATE webhook_events SET transaction_id = NULL WHERE transaction_id = $1
-- and without an index each of those scans every event. At 10M transactions and
-- 1M events a bulk delete effectively never finishes.
--
-- CONCURRENTLY so a large production table is never write-locked while the index
-- builds. That needs two things: transaction:false above, and exactly ONE
-- statement in this file. dbmate sends a migration section as a single
-- multi-statement query, which Postgres runs inside an implicit transaction
-- block, where CONCURRENTLY is rejected. Keep it to one statement per file.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_webhook_events_transaction_id
    ON webhook_events (transaction_id);

-- migrate:down transaction:false
DROP INDEX CONCURRENTLY IF EXISTS idx_webhook_events_transaction_id;
