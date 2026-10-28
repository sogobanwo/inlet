-- OPS-2 load-test seed. Builds a production-shaped dataset on synthetic chains
-- named load-1..load-N so it never touches real chains.
--
-- Run it against the LOAD database only (docker compose profile "loadtest"),
-- as the admin role: it uses session_replication_role = replica to bypass
-- per-row FK and trigger checks during the bulk load (the generated data
-- satisfies them by construction).
--
--   make loadtest-seed ROWS=100000        # dry run first: finishes in seconds
--   make loadtest-seed ROWS=10000000      # the 10M baseline
--
-- Parameters (psql variables, all optional):
--   rows       total transactions across all chains          (default 1000000)
--   pending    of those, how many are still pending          (default 10000)
--   chains     number of synthetic chains                    (default 4)
--   customers  customers, each with a wallet and one memo route per chain (default 500)
--   per_block  transfers sharing one block height and hash         (default 20)
--
-- Shape: 1% of transfers are unrouted (reconciliation queue), the last
-- `pending` per chain are pending with a block height, the rest are confirmed.
-- Transfers are grouped per_block to a block (shared height and hash, like real
-- blocks, so index sizes and btree deduplication look like production).
-- created_at is spread at one transfer per 5 seconds. A tenth as many webhook
-- events are generated (95% delivered, ~4% failed, 1% pending).
--
-- The secondary transactions indexes are captured from pg_indexes, dropped for
-- the load, and recreated afterwards, so index definitions always come from
-- the migrations and can never drift from this script.

\set ON_ERROR_STOP on
\timing on

\if :{?rows} \else \set rows 1000000 \endif
\if :{?pending} \else \set pending 10000 \endif
\if :{?chains} \else \set chains 4 \endif
\if :{?customers} \else \set customers 500 \endif
\if :{?per_block} \else \set per_block 20 \endif

CREATE TEMP TABLE lt_cfg AS
SELECT :rows::bigint                                  AS total_rows,
       :pending::bigint                               AS total_pending,
       :chains::int                                   AS n_chains,
       :customers::int                                AS n_customers,
       :per_block::int                                AS per_block,
       (:rows::bigint / :chains::int)                 AS per_chain,
       (:pending::bigint / :chains::int)              AS pend_per,
       (:rows::bigint / 10)                           AS total_events;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM chains WHERE name = 'load-1') THEN
        RAISE EXCEPTION 'load-1 already exists: reset the load database (make loadtest-reset) before seeding again';
    END IF;
END
$$;

-- ---------------------------------------------------------------- reference data
INSERT INTO chains (name, chain_type, rpc_endpoint, confirmations_required, supports_memo, block_time_seconds)
SELECT 'load-' || g, 'stellar', 'https://load-' || g || '.invalid', 1, true, 5
FROM generate_series(1, (SELECT n_chains FROM lt_cfg)) g;

INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals)
SELECT id, 'XLM', NULL, 7 FROM chains WHERE name LIKE 'load-%';

INSERT INTO users (email, kyc_status)
SELECT 'load-user-' || g || '@example.com', 'verified'
FROM generate_series(1, (SELECT n_customers FROM lt_cfg)) g;

INSERT INTO wallets (user_id, label, environment)
SELECT id, 'load-wallet', 'sandbox' FROM users WHERE email LIKE 'load-user-%';

INSERT INTO monitored_accounts (chain_id, address)
SELECT c.id, 'GLOADACCOUNT' || substr(c.name, 6) || '-' || a
FROM chains c, generate_series(1, 20) a
WHERE c.name LIKE 'load-%';

-- One memo route per customer per chain; customers are spread over the 20
-- accounts of each chain and every memo is unique within its account.
WITH accts AS (
    SELECT id, chain_id, row_number() OVER (PARTITION BY chain_id ORDER BY address) - 1 AS n
    FROM monitored_accounts WHERE address LIKE 'GLOADACCOUNT%'
), wl AS (
    SELECT id, row_number() OVER (ORDER BY id) - 1 AS n
    FROM wallets WHERE label = 'load-wallet'
)
INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id, memo_type, memo)
SELECT a.id, a.chain_id, w.id, 'id', (w.n + 1)::text
FROM wl w JOIN accts a ON a.n = w.n % 20;

INSERT INTO webhook_endpoints (user_id, url, signing_secret)
SELECT id, 'https://load-' || (row_number() OVER (ORDER BY id)) || '.invalid/hook', 'whsec_load'
FROM users WHERE email LIKE 'load-user-%';

-- Numbered helpers so the bulk inserts can join on an equality (a hash join)
-- instead of a per-row subquery.
CREATE TEMP TABLE lt_routes AS
SELECT id, chain_id, monitored_account_id, memo,
       row_number() OVER (PARTITION BY chain_id ORDER BY id) - 1 AS n
FROM deposit_routes
WHERE monitored_account_id IN (SELECT id FROM monitored_accounts WHERE address LIKE 'GLOADACCOUNT%');

CREATE TEMP TABLE lt_endpoints AS
SELECT id, row_number() OVER (ORDER BY id) - 1 AS n
FROM webhook_endpoints WHERE url LIKE 'https://load-%';

-- ---------------------------------------------------------------- bulk load
CREATE TEMP TABLE lt_index_defs AS
SELECT indexname, indexdef FROM pg_indexes
WHERE schemaname = 'public' AND tablename = 'transactions' AND indexname LIKE 'idx\_transactions\_%';

DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT indexname FROM lt_index_defs LOOP
        EXECUTE format('DROP INDEX %I', r.indexname);
    END LOOP;
END
$$;

SET session_replication_role = replica;

INSERT INTO transactions (chain_id, monitored_account_id, deposit_route_id, asset_id, tx_hash, event_index,
                          from_address, to_address, memo_type, memo, amount_raw, status, block_height,
                          block_hash, confirmations, created_at)
SELECT c.id,
       r.monitored_account_id,
       CASE WHEN g % 100 = 0 THEN NULL ELSE r.id END,
       a.id,
       c.name || '-tx-' || g,
       0,
       'GFROM0000000000000000000000000000000000000000000000000000',
       'GTO00000000000000000000000000000000000000000000000000000',
       'id',
       CASE WHEN g % 100 = 0 THEN (900000000 + g)::text ELSE r.memo END,
       ((g * 7919) % 1000000000) + 1,
       CASE WHEN g > cfg.per_chain - cfg.pend_per THEN 'pending' ELSE 'confirmed' END,
       1000000 + g / cfg.per_block,
       md5(c.name || (g / cfg.per_block)::text),
       CASE WHEN g > cfg.per_chain - cfg.pend_per THEN 0 ELSE 1 END,
       now() - ((cfg.per_chain - g) * interval '5 seconds')
FROM chains c
CROSS JOIN lt_cfg cfg
CROSS JOIN LATERAL generate_series(1::bigint, cfg.per_chain) AS g
JOIN lt_routes r ON r.chain_id = c.id AND r.n = g % cfg.n_customers
JOIN assets a ON a.chain_id = c.id AND a.symbol = 'XLM'
WHERE c.name LIKE 'load-%';

INSERT INTO webhook_events (webhook_endpoint_id, event_type, payload, delivery_status, created_at)
SELECT e.id, 'tx.confirmed', '{"seed": true}'::jsonb,
       CASE WHEN g % 100 = 0 THEN 'pending' WHEN g % 25 = 0 THEN 'failed' ELSE 'delivered' END,
       now() - ((cfg.total_events - g) * interval '10 seconds')
FROM lt_cfg cfg
CROSS JOIN LATERAL generate_series(1::bigint, cfg.total_events) AS g
JOIN lt_endpoints e ON e.n = g % cfg.n_customers;

RESET session_replication_role;

-- Recreate the secondary indexes exactly as the migrations define them.
DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT indexdef FROM lt_index_defs LOOP
        EXECUTE r.indexdef;
    END LOOP;
END
$$;

-- Continue the cursor after the seeded history so the ingest driver appends.
UPDATE chain_sync_status s
SET last_processed_height = 1000000 + cfg.per_chain / cfg.per_block, last_processed_block_hash = 'seed'
FROM lt_cfg cfg, chains c
WHERE s.chain_id = c.id AND c.name LIKE 'load-%';

-- Visibility map and statistics, so index-only scans and plans are realistic.
VACUUM (ANALYZE) transactions;
VACUUM (ANALYZE) webhook_events;
VACUUM (ANALYZE) deposit_routes;
VACUUM (ANALYZE) webhook_endpoints;
VACUUM (ANALYZE) wallets;
VACUUM (ANALYZE) monitored_accounts;

-- ---------------------------------------------------------------- summary
\echo
\echo '== row counts'
SELECT (SELECT count(*) FROM transactions)                                          AS transactions,
       (SELECT count(*) FROM transactions WHERE status = 'pending')                 AS pending,
       (SELECT count(*) FROM transactions WHERE deposit_route_id IS NULL)           AS unrouted,
       (SELECT count(*) FROM webhook_events)                                        AS webhook_events,
       (SELECT count(*) FROM deposit_routes)                                        AS routes;

\echo '== sizes'
SELECT c.relname AS relation,
       pg_size_pretty(pg_relation_size(c.oid))       AS heap,
       pg_size_pretty(pg_total_relation_size(c.oid)) AS total_with_indexes
FROM pg_class c WHERE c.relname IN ('transactions', 'webhook_events');

SELECT indexrelid::regclass AS index, pg_size_pretty(pg_relation_size(indexrelid)) AS size
FROM pg_index WHERE indrelid = 'transactions'::regclass
ORDER BY pg_relation_size(indexrelid) DESC;
