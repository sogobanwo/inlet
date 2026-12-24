-- migrate:up
-- Which proof contract holds this batch's root. Stored per batch because the
-- contract can be redeployed, and older proofs must keep pointing at theirs.
ALTER TABLE merkle_batches ADD COLUMN anchor_contract VARCHAR(56);

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_anchorer') THEN
        CREATE ROLE svc_anchorer WITH LOGIN PASSWORD 'anchorer_secret_change_me';
    END IF;
END
$$;

-- The anchorer is the only service holding a signing key, so its database role
-- can do nothing but build batches: it cannot alter a deposit's facts.
GRANT USAGE ON SCHEMA public TO svc_anchorer;
GRANT SELECT ON TABLE transactions, chains, deposit_routes, wallets, webhook_endpoints TO svc_anchorer;
GRANT UPDATE (merkle_batch_id) ON TABLE transactions TO svc_anchorer;
GRANT SELECT, INSERT, UPDATE ON TABLE merkle_batches TO svc_anchorer;
GRANT SELECT, INSERT ON TABLE merkle_proofs, webhook_events TO svc_anchorer;

-- migrate:down
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM svc_anchorer;
REVOKE ALL (merkle_batch_id) ON TABLE transactions FROM svc_anchorer;
REVOKE ALL ON SCHEMA public FROM svc_anchorer;
DROP ROLE IF EXISTS svc_anchorer;
ALTER TABLE merkle_batches DROP COLUMN IF EXISTS anchor_contract;
