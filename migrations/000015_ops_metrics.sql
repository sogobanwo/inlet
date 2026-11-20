-- migrate:up

-- OPS-1: the runbook alert is "cursor_age > 5x block time", and block time is
-- per chain. Store it next to confirmations_required, the other per-chain
-- tunable, so the exporter and the alert rules share one source of truth.
ALTER TABLE chains
    ADD COLUMN block_time_seconds INTEGER NOT NULL DEFAULT 12
        CHECK (block_time_seconds >= 1);
UPDATE chains SET block_time_seconds = 5 WHERE name = 'stellar';

-- Expose it through the view. Appending a trailing column keeps existing
-- columns, order and grants intact. The view runs with its owner's
-- privileges, so svc_metrics needs SELECT on the views only and never touches
-- chains (whose rpc_endpoint may embed provider API keys).
CREATE OR REPLACE VIEW admin_v_chain_health AS
SELECT c.id AS chain_id, c.name, c.active,
       s.last_processed_height, s.last_processed_block_hash,
       s.sync_status, s.last_error,
       s.cursor_advanced_at AS cursor_updated_at, now() - s.cursor_advanced_at AS cursor_age,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.status = 'pending')       AS pending_transfers,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.deposit_route_id IS NULL) AS unrouted_transfers,
       c.block_time_seconds
FROM chains c
LEFT JOIN chain_sync_status s ON s.chain_id = c.id;

-- Least-privilege role for the metrics exporter: SELECT on the three monitoring
-- views and nothing else. Deliberately NOT given the default-privileges grant
-- that svc_poller has, so future tables stay invisible to it.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_metrics') THEN
        CREATE ROLE svc_metrics WITH LOGIN PASSWORD 'metrics_secret_change_me';
    END IF;
END
$$;

GRANT USAGE ON SCHEMA public TO svc_metrics;
GRANT SELECT ON admin_v_chain_health, admin_v_webhook_health, admin_v_reconciliation_queue TO svc_metrics;

-- migrate:down
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM svc_metrics;
REVOKE ALL ON SCHEMA public FROM svc_metrics;
DROP ROLE IF EXISTS svc_metrics;

-- A trailing view column cannot be removed with CREATE OR REPLACE: rebuild the
-- view as 000014 defined it, then drop the column it depended on.
DROP VIEW IF EXISTS admin_v_chain_health;
CREATE VIEW admin_v_chain_health AS
SELECT c.id AS chain_id, c.name, c.active,
       s.last_processed_height, s.last_processed_block_hash,
       s.sync_status, s.last_error,
       s.cursor_advanced_at AS cursor_updated_at, now() - s.cursor_advanced_at AS cursor_age,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.status = 'pending')       AS pending_transfers,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.deposit_route_id IS NULL) AS unrouted_transfers
FROM chains c
LEFT JOIN chain_sync_status s ON s.chain_id = c.id;
GRANT SELECT ON admin_v_chain_health TO svc_api, svc_admin;

ALTER TABLE chains DROP COLUMN block_time_seconds;
