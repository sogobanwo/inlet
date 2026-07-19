-- migrate:up
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_poller') THEN
        CREATE ROLE svc_poller WITH LOGIN PASSWORD 'poller_secret_change_me';
    END IF;
END
$$;

GRANT USAGE ON SCHEMA public TO svc_poller;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO svc_poller;

-- All tables svc_poller needs already exist as of this migration, so
-- ALTER DEFAULT PRIVILEGES (future-objects-only) would NOT actually grant
-- anything usable today — explicit GRANTs are required here, unlike the
-- role-creation pattern in 000001 which ran before its tables existed.
--
-- svc_poller needs (IMPLEMENTATION.md §4.2, §8):
--   - SELECT + UPDATE on transactions: recompute confirmations, flip
--     pending -> confirmed
--   - SELECT on chain_sync_status: tip proxy (last_processed_height)
--   - SELECT + INSERT on webhook_events: enqueue tx.confirmed in the same
--     transaction as the confirmation flip
--   - SELECT on deposit_routes / wallets / webhook_endpoints / assets /
--     chains: resolve the owning user's active endpoints and build the
--     webhook payload (asset symbol/decimals, chain name)
GRANT SELECT, UPDATE ON TABLE transactions TO svc_poller;
GRANT SELECT ON TABLE chain_sync_status TO svc_poller;
GRANT SELECT, INSERT ON TABLE webhook_events TO svc_poller;
GRANT SELECT ON TABLE deposit_routes TO svc_poller;
GRANT SELECT ON TABLE wallets TO svc_poller;
GRANT SELECT ON TABLE webhook_endpoints TO svc_poller;
GRANT SELECT ON TABLE assets TO svc_poller;
GRANT SELECT ON TABLE chains TO svc_poller;

-- Keep future-table default privileges consistent with the read-mostly
-- shape of this role.
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO svc_poller;

-- migrate:down
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM svc_poller;
REVOKE ALL ON SCHEMA public FROM svc_poller;
DROP ROLE IF EXISTS svc_poller;
