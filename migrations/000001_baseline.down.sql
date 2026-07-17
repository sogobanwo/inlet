-- migrate:up
-- migrate:down
-- Reverse of 000001_baseline.up.sql. Destructive by definition.
DROP VIEW IF EXISTS admin_v_daily_volume;
DROP VIEW IF EXISTS admin_v_webhook_health;
DROP VIEW IF EXISTS admin_v_chain_health;
DROP VIEW IF EXISTS admin_v_reconciliation_queue;

DROP TABLE IF EXISTS chain_sync_status;
DROP TABLE IF EXISTS reconciliation_cases;
DROP TABLE IF EXISTS admin_audit_log;
DROP TABLE IF EXISTS admin_users;
DROP TABLE IF EXISTS webhook_events;
DROP TABLE IF EXISTS webhook_endpoints;
DROP TABLE IF EXISTS merkle_proofs;
DROP TABLE IF EXISTS transactions;
DROP TABLE IF EXISTS merkle_batches;
DROP TABLE IF EXISTS deposit_routes;
DROP TABLE IF EXISTS monitored_accounts;
DROP TABLE IF EXISTS wallets;
DROP TABLE IF EXISTS assets;
DROP TABLE IF EXISTS chains;
DROP TABLE IF EXISTS api_keys;
DROP TABLE IF EXISTS users;

DROP FUNCTION IF EXISTS forbid_audit_mutation();
DROP FUNCTION IF EXISTS enforce_chain_rules();
DROP FUNCTION IF EXISTS set_updated_at();
