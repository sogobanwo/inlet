-- migrate:up transaction:false

-- OPS-2 finding. webhook_endpoints.user_id is a foreign key with no index. It is
-- looked up for every confirmed routed transfer (ActiveEndpointsForDepositRoute
-- joins on user_id and environment) and on user deletion (ON DELETE CASCADE).
-- Harmless at a few hundred endpoints, a per-transfer table scan at tens of
-- thousands.
--
-- One statement per file: see 000016 for why CONCURRENTLY needs that.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_webhook_endpoints_user_env
    ON webhook_endpoints (user_id, environment);

-- migrate:down transaction:false
DROP INDEX CONCURRENTLY IF EXISTS idx_webhook_endpoints_user_env;
