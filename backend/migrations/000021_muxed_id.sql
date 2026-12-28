-- migrate:up
-- The customer ID inside a Stellar M-address. A payment can carry one and also a
-- memo naming someone else; those wait for staff, who need to see both.
ALTER TABLE transactions ADD COLUMN muxed_id VARCHAR(20); -- a uint64

CREATE OR REPLACE VIEW admin_v_reconciliation_queue AS
SELECT t.id AS transaction_id, c.name AS chain, ma.address, t.tx_hash, t.event_index,
       t.memo_type, t.memo, a.symbol, t.amount_raw, t.created_at,
       EXTRACT(EPOCH FROM (now() - t.created_at))::INT AS age,
       rc.id AS case_id, rc.status AS case_status, rc.assigned_admin_id,
       t.muxed_id
FROM transactions t
JOIN chains c              ON c.id  = t.chain_id
JOIN monitored_accounts ma ON ma.id = t.monitored_account_id
JOIN assets a              ON a.id  = t.asset_id
LEFT JOIN reconciliation_cases rc ON rc.transaction_id = t.id
WHERE t.deposit_route_id IS NULL
ORDER BY t.created_at;

-- migrate:down
DROP VIEW IF EXISTS admin_v_reconciliation_queue;

CREATE VIEW admin_v_reconciliation_queue AS
SELECT t.id AS transaction_id, c.name AS chain, ma.address, t.tx_hash, t.event_index,
       t.memo_type, t.memo, a.symbol, t.amount_raw, t.created_at,
       EXTRACT(EPOCH FROM (now() - t.created_at))::INT AS age,
       rc.id AS case_id, rc.status AS case_status, rc.assigned_admin_id
FROM transactions t
JOIN chains c              ON c.id  = t.chain_id
JOIN monitored_accounts ma ON ma.id = t.monitored_account_id
JOIN assets a              ON a.id  = t.asset_id
LEFT JOIN reconciliation_cases rc ON rc.transaction_id = t.id
WHERE t.deposit_route_id IS NULL
ORDER BY t.created_at;

GRANT SELECT ON admin_v_reconciliation_queue TO svc_api, svc_admin, svc_metrics;
ALTER TABLE transactions DROP COLUMN IF EXISTS muxed_id;
