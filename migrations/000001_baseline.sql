-- migrate:up
-- Chain-Agnostic Wallet Service Provider — DB Schema v3 (Postgres 15+)
--
-- Change history:
--   v2:   event_index (one row per transfer), batch lifecycle + anchoring,
--         native-asset dedup (NULLS NOT DISTINCT), composite-FK chain
--         integrity, EVM address lowercasing, base-unit amounts,
--         webhook delivery bookkeeping, updated_at triggers, enum CHECKs
--   v2.1: block_hash + 'orphaned' status for reorgs, outer_tx_hash for
--         Stellar fee-bump / envelope lookups
--   v2.2: memo support — supports_memo on chains, memo-multiplexed watchers
--   v3.0: STRUCTURAL — physical monitoring split from logical routing.
--         monitored_accounts = one row per on-chain address we scan.
--         deposit_routes     = a wallet's claim on an account (whole account,
--                              or one memo on a shared account).
--         transactions record against the ACCOUNT unconditionally and carry a
--         nullable deposit_route_id: NULL = unrouted, i.e. the reconciliation
--         queue. This replaces the v2.2 "ops-owned wildcard catch-all row"
--         convention — recording money and crediting customers are now
--         separate concerns. Routes are asset-agnostic (see deposit_routes).
--   v3.1: ADMIN/OPS layer — platform staff (admin_users), append-only
--         admin_audit_log, reconciliation_cases workflow, chain_sync_status
--         (per-chain ingester cursor + health), and four admin_v_* monitoring
--         views. Also closes a real gap: the ingester previously had no
--         persisted cursor to resume from.
--
-- Requires PostgreSQL 15+ (UNIQUE NULLS NOT DISTINCT). Pre-15 workaround
-- noted at the assets table.

CREATE EXTENSION IF NOT EXISTS "pgcrypto";
-- ============================================================== 1. SERVICE ROLES
-- Note: If these roles might already exist across environment resets, 
-- we use an anonymous block to avoid 'role already exists' errors.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_ingester') THEN
        CREATE ROLE svc_ingester WITH LOGIN PASSWORD 'use_a_secure_vault_secret_ingester';
    END IF;
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_api') THEN
        CREATE ROLE svc_api WITH LOGIN PASSWORD 'use_a_secure_vault_secret_api';
    END IF;
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_admin') THEN
        CREATE ROLE svc_admin WITH LOGIN PASSWORD 'use_a_secure_vault_secret_admin';
    END IF;
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_webhook') THEN
        CREATE ROLE svc_webhook WITH LOGIN PASSWORD 'use_a_secure_vault_secret_webhook';
    END IF;
END
$$;

-- ============================================================== 2. DEFENSIVE BASELINE
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO svc_ingester, svc_api, svc_admin, svc_webhook;

-- ============================================================== 3. DEFAULT PRIVILEGES
-- These guarantee that any future table or sequence created by dbmate 
-- automatically gets these access controls attached to them.
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE ON TABLES TO svc_ingester;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO svc_api, svc_webhook;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO svc_admin;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO svc_ingester, svc_admin;
-- ============================================================== users

CREATE TABLE users (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email          VARCHAR(255) UNIQUE NOT NULL,
    org_name       VARCHAR(255),
    kyc_status     VARCHAR(50) NOT NULL DEFAULT 'pending'
                   CHECK (kyc_status IN ('pending', 'verified', 'rejected')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()  -- maintained by trigger (bottom of file)
);

CREATE TABLE api_keys (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key_hash       VARCHAR(255) UNIQUE NOT NULL, -- unique: auth looks keys up by hash, this doubles as its index
    environment    VARCHAR(20) NOT NULL DEFAULT 'sandbox'
                   CHECK (environment IN ('sandbox', 'production')),
    active         BOOLEAN NOT NULL DEFAULT true,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_api_keys_user_id ON api_keys(user_id);

-- ============================================================== chains

-- Registry of supported chains. Add a row here (+ a Go adapter) to onboard a new chain.
CREATE TABLE chains (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                    VARCHAR(50) UNIQUE NOT NULL,  -- 'stellar' | 'ethereum' | 'polygon' | 'solana'
    chain_type              VARCHAR(30) NOT NULL,          -- 'classic-ledger' | 'evm' | 'svm' (unchecked on purpose: new families get onboarded by row)
    rpc_endpoint            TEXT NOT NULL,
    confirmations_required  INT NOT NULL DEFAULT 1 CHECK (confirmations_required >= 1),
    supports_memo           BOOLEAN NOT NULL DEFAULT false, -- Stellar memo / XRP dest tag / Cosmos memo; enforced by trigger
    active                  BOOLEAN NOT NULL DEFAULT true,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================================== assets

-- Assets are chain-scoped: same symbol (e.g. USDC) can exist on multiple chains
-- with different contract/issuer addresses and decimal precision.
CREATE TABLE assets (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    chain_id            UUID NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
    symbol              VARCHAR(20) NOT NULL,
    contract_or_issuer  VARCHAR(255), -- Stellar issuer / EVM contract addr / NULL for native asset
    decimals            INT NOT NULL CHECK (decimals >= 0), -- no default — every asset declares its own
    active              BOOLEAN NOT NULL DEFAULT true,

    -- NULLS NOT DISTINCT so ('ethereum','ETH',NULL) can only exist once.
    -- Plain UNIQUE treats NULLs as distinct and allows unlimited duplicate
    -- native assets. Pre-PG15 equivalent: plain UNIQUE for the non-null case +
    --   CREATE UNIQUE INDEX ON assets (chain_id, symbol) WHERE contract_or_issuer IS NULL;
    UNIQUE NULLS NOT DISTINCT (chain_id, symbol, contract_or_issuer),

    -- composite FK target so referencing tables can prove chain agreement
    UNIQUE (id, chain_id)
);

-- ============================================================== wallets

CREATE TABLE wallets (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    label          VARCHAR(255),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()  -- maintained by trigger
);
CREATE INDEX idx_wallets_user_id ON wallets(user_id);

-- ==================================================== monitored_accounts

-- NEW v3.0: the PHYSICAL layer — one row per on-chain address the ingester
-- scans, regardless of how many customers' funds arrive there. No fixed-length
-- constraint on `address`: Stellar (56), EVM (42), Solana base58 (32-44) all
-- fit. Stellar muxed (M...) addresses also fit unchanged, if you ever prefer
-- address-level multiplexing over memos.
CREATE TABLE monitored_accounts (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    chain_id    UUID NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
    address     VARCHAR(255) NOT NULL, -- EVM addresses lowercased by trigger (bottom of file)
    active      BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (chain_id, address),  -- also the ingester's match index
    UNIQUE (id, chain_id)        -- composite FK target
);

-- ======================================================= deposit_routes

-- NEW v3.0: the LOGICAL layer — a wallet's claim on funds arriving at a
-- monitored account.
--   memo IS NULL     -> whole-account route: everything on this account
--                       belongs to this wallet (the one-customer-one-address
--                       mode; at most one such route per account)
--   memo IS NOT NULL -> this (memo_type, memo) on a shared account belongs to
--                       this wallet (exchange-style: customers get a memo,
--                       not an address)
--
-- Ingester contract: ALWAYS record the transfer against the account (see
-- transactions), then resolve deposit_route_id = exact (memo_type, memo)
-- match, else the whole-account route, else NULL. Matching is a byte-exact
-- string compare — adapters must canonicalize encoding (hash memos: Horizon
-- hands you base64; pick base64 OR hex and never mix) and must NOT case-fold:
-- memo bytes are the identity on-chain.
--
-- memo_type is part of the identity because Stellar text memo "1001" and id
-- memo 1001 are different memos that canonicalize to the same string.
--
-- DELIBERATE CHANGE from v2.2: routes are asset-AGNOSTIC. The customer's memo
-- claims whatever supported asset arrives with it — a customer who sends the
-- wrong asset with the right memo still gets recorded and routed instead of
-- vanishing (the transfer row itself carries asset_id, so per-asset reporting
-- and crediting policy stay fully available app-side). If you need
-- asset-scoped routing for compliance, enforce it at credit time, not here.
CREATE TABLE deposit_routes (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    monitored_account_id  UUID NOT NULL,
    chain_id              UUID NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
    wallet_id             UUID NOT NULL REFERENCES wallets(id) ON DELETE CASCADE,
    memo_type             VARCHAR(20),  -- 'text' | 'id' | 'hash' | 'return' | 'dest_tag' | ... (adapter vocabulary)
    memo                  VARCHAR(255),
    active                BOOLEAN NOT NULL DEFAULT true,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),

    CHECK ((memo IS NULL) = (memo_type IS NULL)), -- both or neither

    -- one claim per (account, memo) pair; NULLS NOT DISTINCT also caps the
    -- whole-account route at one per account
    UNIQUE NULLS NOT DISTINCT (monitored_account_id, memo_type, memo),
    UNIQUE (id, chain_id), -- composite FK target for transactions

    -- the route's account must live on the route's own chain
    FOREIGN KEY (monitored_account_id, chain_id) REFERENCES monitored_accounts (id, chain_id) ON DELETE CASCADE
);
CREATE INDEX idx_deposit_routes_wallet_id ON deposit_routes(wallet_id);
CREATE INDEX idx_deposit_routes_account ON deposit_routes(monitored_account_id);

-- ======================================================= merkle_batches

CREATE TABLE merkle_batches (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    merkle_root      VARCHAR(64),  -- nullable — an open batch has no root yet; hex sha256, may span chains
    tx_count         INT NOT NULL DEFAULT 0 CHECK (tx_count >= 0),
    status           VARCHAR(20) NOT NULL DEFAULT 'open'
                     CHECK (status IN ('open', 'closed', 'anchored')),
    anchor_chain_id  UUID REFERENCES chains(id),  -- where the root was anchored
    anchor_tx_hash   VARCHAR(128),                -- the anchoring transaction
    opened_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at        TIMESTAMPTZ,
    anchored_at      TIMESTAMPTZ,

    -- lifecycle invariants instead of NOT NULL-with-placeholder
    CHECK (status = 'open' OR merkle_root IS NOT NULL),
    CHECK (status <> 'anchored' OR (anchor_chain_id IS NOT NULL AND anchor_tx_hash IS NOT NULL))
);

-- ======================================================== transactions

-- One row per *transfer event*, not per on-chain transaction. A single EVM tx
-- can emit many ERC-20 Transfer logs, a Stellar tx can carry multiple payment
-- ops, a Solana tx multiple instructions — event_index (log index / op index /
-- instruction index) disambiguates.
--
-- v3.0 linkage — two references with different jobs:
--   monitored_account_id (NOT NULL): the physical fact. Every transfer seen
--     on a monitored address gets recorded, unconditionally.
--   deposit_route_id (NULLABLE): the routing decision. Set when the ingester
--     resolved a route; NULL means unrouted — wrong/missing memo — which IS
--     the reconciliation queue (see partial index below). Ops resolves by
--     setting the route later; attribution is a stored insert/resolve-time
--     fact, never recomputed at query time, so editing routes can't silently
--     re-assign historical deposits.
CREATE TABLE transactions (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    chain_id              UUID NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
    monitored_account_id  UUID NOT NULL,
    deposit_route_id      UUID,
    asset_id              UUID NOT NULL,
    merkle_batch_id       UUID REFERENCES merkle_batches(id) ON DELETE SET NULL,
    tx_hash               VARCHAR(128) NOT NULL,
    event_index           INT NOT NULL DEFAULT 0 CHECK (event_index >= 0),

    -- some transfers carry two hashes — a Stellar fee-bump wraps an inner tx
    -- in an outer fee-paying tx (both searchable in Horizon); envelope
    -- patterns exist elsewhere too (e.g. ERC-4337 userOps inside a bundle).
    -- tx_hash holds the hash your adapter treats as canonical.
    outer_tx_hash         VARCHAR(128),

    from_address          VARCHAR(255) NOT NULL, -- EVM addresses lowercased by trigger
    to_address            VARCHAR(255) NOT NULL,

    -- memo attached to the enclosing transaction, AS DELIVERED ON-CHAIN — it
    -- may match no route; that mismatch is exactly what reconciliation needs
    -- to see. On Stellar the memo is per-TRANSACTION, not per-operation, so
    -- every event_index row of one tx carries the same value.
    memo_type             VARCHAR(20),
    memo                  VARCHAR(255),

    -- raw base units (stroops / wei / lamports), converted for display via
    -- assets.decimals at the edge. NUMERIC(78,0) covers the full uint256
    -- range, so no junk token with an absurd supply can overflow an insert.
    amount_raw            NUMERIC(78,0) NOT NULL CHECK (amount_raw >= 0),

    status                VARCHAR(20) NOT NULL DEFAULT 'pending'
                          CHECK (status IN ('pending', 'confirmed', 'failed', 'orphaned')), -- 'orphaned': reorged-out rows keep their audit trail until re-mined
    block_height          BIGINT,      -- nullable — mempool-seen txs have no block yet

    -- which exact block this row was parsed from. block_height alone can't
    -- detect a reorg (fork B can put a different block at the same height);
    -- adapters for reorg-prone chains should always set this. Instant-finality
    -- chains may skip it.
    block_hash            VARCHAR(128),
    confirmations         INT NOT NULL DEFAULT 0 CHECK (confirmations >= 0),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (chain_id, tx_hash, event_index),
    CHECK (status <> 'confirmed' OR block_height IS NOT NULL),
    CHECK ((memo IS NULL) = (memo_type IS NULL)),

    -- composite FKs — account, route, and asset must all belong to this row's
    -- chain_id. deposit_route_id is nullable, so its composite FK is simply
    -- skipped when unrouted (MATCH SIMPLE). Route deletion is RESTRICTed:
    -- routes with deposit history get deactivated, never deleted — which also
    -- (intentionally) blocks hard-deleting a wallet that has history.
    FOREIGN KEY (monitored_account_id, chain_id) REFERENCES monitored_accounts (id, chain_id) ON DELETE CASCADE,
    FOREIGN KEY (deposit_route_id, chain_id)     REFERENCES deposit_routes (id, chain_id)     ON DELETE RESTRICT,
    FOREIGN KEY (asset_id, chain_id)             REFERENCES assets (id, chain_id)             ON DELETE CASCADE
);
CREATE INDEX idx_transactions_account ON transactions(monitored_account_id);
CREATE INDEX idx_transactions_route ON transactions(deposit_route_id) WHERE deposit_route_id IS NOT NULL;
CREATE INDEX idx_transactions_unrouted ON transactions(chain_id, created_at) WHERE deposit_route_id IS NULL; -- the reconciliation queue, oldest first
CREATE INDEX idx_transactions_merkle_batch_id ON transactions(merkle_batch_id);
CREATE INDEX idx_transactions_chain_block ON transactions(chain_id, block_height);
CREATE INDEX idx_transactions_pending ON transactions(chain_id) WHERE status = 'pending'; -- confirmation-poller scan
CREATE INDEX idx_transactions_block_hash ON transactions(chain_id, block_hash) WHERE block_hash IS NOT NULL; -- reorg reconciliation ("which rows sat in orphaned block X?")
CREATE INDEX idx_transactions_outer_tx_hash ON transactions(chain_id, outer_tx_hash) WHERE outer_tx_hash IS NOT NULL; -- search by fee-bump/envelope hash
CREATE INDEX idx_transactions_memo ON transactions(chain_id, memo) WHERE memo IS NOT NULL; -- support lookups ("customer says they sent with memo 1001")

-- ======================================================== merkle_proofs

CREATE TABLE merkle_proofs (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    merkle_batch_id  UUID NOT NULL REFERENCES merkle_batches(id) ON DELETE CASCADE,
    transaction_id   UUID NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    proof_path       JSONB NOT NULL, -- array of sibling hashes + left/right positions
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (transaction_id)
);

-- ============================================================ webhooks

CREATE TABLE webhook_endpoints (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    url             TEXT NOT NULL,
    signing_secret  VARCHAR(255) NOT NULL,
    active          BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE webhook_events (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    webhook_endpoint_id   UUID NOT NULL REFERENCES webhook_endpoints(id) ON DELETE CASCADE,
    transaction_id        UUID REFERENCES transactions(id) ON DELETE SET NULL,
    merkle_batch_id       UUID REFERENCES merkle_batches(id) ON DELETE SET NULL, -- batch.settled events reference a batch, not a tx
    event_type            VARCHAR(50) NOT NULL, -- tx.confirmed | batch.settled | tx.failed
    payload               JSONB NOT NULL,       -- snapshot the body at enqueue time so retries resend identical bytes
    delivery_status       VARCHAR(20) NOT NULL DEFAULT 'pending'
                          CHECK (delivery_status IN ('pending', 'delivered', 'failed')),
    retry_count           INT NOT NULL DEFAULT 0,
    next_retry_at         TIMESTAMPTZ,
    last_attempted_at     TIMESTAMPTZ,
    delivered_at          TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_webhook_events_endpoint_id ON webhook_events(webhook_endpoint_id);
CREATE INDEX idx_webhook_events_due ON webhook_events(next_retry_at) WHERE delivery_status = 'pending'; -- retry-worker queue scan

-- ============================================================ triggers

-- keep updated_at honest
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TRIGGER trg_wallets_updated_at
    BEFORE UPDATE ON wallets
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Perf note: the chains lookup below is a plain PK SELECT (no row lock) on a
-- tiny, fully-cached table, and the ONE lookup enforces both chain rules.
-- The composite FK checks on these same inserts already run FOR KEY SHARE
-- lookups against much larger tables — this trigger is not the marginal cost.
-- Normalizing and validating in the Go adapters as well is good practice, but
-- keep this backstop unless profiling proves it hot.
--
-- Rule 1 — EVM addresses are case-insensitive (EIP-55 checksums are
-- display-only; the spec gives a canonical all-lowercase form), so store them
-- lowercased or unique constraints and match indexes split one address into
-- two identities. Solana base58 and Stellar strkeys are case-sensitive and
-- pass through untouched. Memos are NEVER case-folded: memo bytes are the
-- identity on-chain — no network specs case-insensitive memos, and base64
-- hash memos would be corrupted by folding.
-- Rule 2 — a memo may only be recorded against a chain whose registry row
-- says supports_memo. Raised as check_violation: it is a data-integrity rule,
-- just one that CHECK can't express across tables.
CREATE OR REPLACE FUNCTION enforce_chain_rules() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    v_chain RECORD;
BEGIN
    SELECT chain_type, supports_memo INTO v_chain
    FROM chains WHERE id = NEW.chain_id;

    IF v_chain.chain_type = 'evm' THEN
        IF TG_TABLE_NAME = 'monitored_accounts' THEN
            NEW.address := lower(NEW.address);
        ELSIF TG_TABLE_NAME = 'transactions' THEN
            NEW.from_address := lower(NEW.from_address);
            NEW.to_address   := lower(NEW.to_address);
        END IF;
    END IF;

    IF TG_TABLE_NAME IN ('deposit_routes', 'transactions') THEN
        IF NEW.memo IS NOT NULL AND NOT v_chain.supports_memo THEN
            RAISE EXCEPTION 'chain % does not support memos (rejected memo on %)',
                NEW.chain_id, TG_TABLE_NAME
                USING ERRCODE = 'check_violation';
        END IF;
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_monitored_accounts_chain_rules
    BEFORE INSERT OR UPDATE OF address, chain_id ON monitored_accounts
    FOR EACH ROW EXECUTE FUNCTION enforce_chain_rules();

CREATE TRIGGER trg_deposit_routes_chain_rules
    BEFORE INSERT OR UPDATE OF memo, memo_type, chain_id ON deposit_routes
    FOR EACH ROW EXECUTE FUNCTION enforce_chain_rules();

CREATE TRIGGER trg_transactions_chain_rules
    BEFORE INSERT OR UPDATE OF from_address, to_address, memo, memo_type, chain_id ON transactions
    FOR EACH ROW EXECUTE FUNCTION enforce_chain_rules();

-- ================================================================ seed

-- Seed: Stellar as the first supported chain (memo-capable)
INSERT INTO chains (name, chain_type, rpc_endpoint, confirmations_required, supports_memo)
VALUES ('stellar', 'classic-ledger', 'https://horizon.stellar.org', 1, true)
ON CONFLICT (name) DO NOTHING; -- Assumes 'name' or another field has a UNIQUE constraint

-- =====================================================================
-- ============================ ADMIN / OPS (v3.1) =====================
-- =====================================================================
-- Platform-operator side: staff identities, an append-only audit trail,
-- the reconciliation workflow, and the ingester's per-chain cursor.
--
-- Design decisions:
--   * admin_users is a SEPARATE table from users (customers). A role flag on
--     users would put admin privilege one UPDATE away from customer-reachable
--     data; a separate table is a separate auth surface with no privilege
--     escalation path through customer rows.
--   * admin_audit_log is append-only (trigger-enforced), and its target
--     reference (entity_type, entity_id) is deliberately FK-free: the audit
--     trail must survive deletion of whatever it describes.
--   * Admin rows are deactivated, never deleted — RESTRICT FKs enforce it,
--     same policy as deposit_routes.

CREATE TABLE admin_users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         VARCHAR(255) UNIQUE NOT NULL,
    display_name  VARCHAR(255),
    role          VARCHAR(20) NOT NULL DEFAULT 'read_only'
                  CHECK (role IN ('superadmin', 'ops', 'support', 'read_only')), -- swap for full RBAC tables if roles outgrow a column
    active        BOOLEAN NOT NULL DEFAULT true,
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()  -- maintained by trigger
);

CREATE TRIGGER trg_admin_users_updated_at
    BEFORE UPDATE ON admin_users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Every admin mutation goes here: who, what, against which entity, with a
-- before/after diff in `detail`. Consider seeding a dedicated 'system' actor
-- row for automated jobs so admin_user_id can stay NOT NULL.
CREATE TABLE admin_audit_log (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_user_id  UUID NOT NULL REFERENCES admin_users(id) ON DELETE RESTRICT,
    action         VARCHAR(100) NOT NULL,       -- 'user.kyc_update' | 'case.resolve' | 'chain.halt' | ...
    entity_type    VARCHAR(50),                 -- table / aggregate name
    entity_id      UUID,                        -- NO FK by design: must survive target deletion
    detail         JSONB NOT NULL DEFAULT '{}',
    ip_address     INET,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (entity_id IS NULL OR entity_type IS NOT NULL) -- an id without a type is meaningless
);
CREATE INDEX idx_audit_admin_time ON admin_audit_log(admin_user_id, created_at);
CREATE INDEX idx_audit_entity ON admin_audit_log(entity_type, entity_id, created_at);

CREATE OR REPLACE FUNCTION forbid_audit_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'admin_audit_log is append-only'
        USING ERRCODE = 'triggered_action_exception';
END;
$$;

CREATE TRIGGER trg_audit_append_only
    BEFORE UPDATE OR DELETE ON admin_audit_log
    FOR EACH ROW EXECUTE FUNCTION forbid_audit_mutation();
-- (TRUNCATE requires table ownership — keep the app's DB role unprivileged.)

-- Ops workflow on unrouted deposits. One case per transfer; the transfer stays
-- in the unrouted queue (deposit_route_id IS NULL) until routed OR its case is
-- resolved/written_off — a write-off is a legitimate terminal state that never
-- routes.
CREATE TABLE reconciliation_cases (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id        UUID UNIQUE NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    status                VARCHAR(20) NOT NULL DEFAULT 'open'
                          CHECK (status IN ('open', 'investigating', 'resolved', 'written_off')),
    assigned_admin_id     UUID REFERENCES admin_users(id) ON DELETE RESTRICT,
    resolution_note       TEXT,
    resolved_by_admin_id  UUID REFERENCES admin_users(id) ON DELETE RESTRICT,
    resolved_at           TIMESTAMPTZ,
    opened_at             TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- terminal states must say who and when
    CHECK (status IN ('open', 'investigating') OR (resolved_at IS NOT NULL AND resolved_by_admin_id IS NOT NULL))
);
CREATE INDEX idx_recon_cases_workqueue ON reconciliation_cases(opened_at) WHERE status IN ('open', 'investigating');

-- Per-chain ingester cursor + health. 1:1 extension of chains (PK = FK).
-- The adapter writes last_processed_* after each block/ledger — this is both
-- the ops heartbeat AND the restart checkpoint the schema previously lacked.
CREATE TABLE chain_sync_status (
    chain_id                  UUID PRIMARY KEY REFERENCES chains(id) ON DELETE CASCADE,
    last_processed_height     BIGINT NOT NULL DEFAULT 0,
    last_processed_block_hash VARCHAR(128),
    sync_status               VARCHAR(20) NOT NULL DEFAULT 'healthy'
                              CHECK (sync_status IN ('healthy', 'lagging', 'halted')),
    last_error                TEXT,
    created_at                TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT now()  -- maintained by trigger
);
CREATE TRIGGER trg_chain_sync_updated_at
    BEFORE UPDATE ON chain_sync_status
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ================================================ admin monitoring views
-- Read-only dashboard surfaces. Time-series metrics belong in your metrics
-- stack (Prometheus/Grafana); these are the OLTP-truth queries an admin UI
-- needs, and they deliberately lean on the partial indexes defined above.

-- Everything awaiting a routing decision, oldest first, with case status.
CREATE VIEW admin_v_reconciliation_queue AS
SELECT t.id AS transaction_id, c.name AS chain, ma.address, t.tx_hash, t.event_index,
       t.memo_type, t.memo, a.symbol, t.amount_raw, t.created_at,
       now() - t.created_at AS age,
       rc.id AS case_id, rc.status AS case_status, rc.assigned_admin_id
FROM transactions t
JOIN chains c              ON c.id  = t.chain_id
JOIN monitored_accounts ma ON ma.id = t.monitored_account_id
JOIN assets a              ON a.id  = t.asset_id
LEFT JOIN reconciliation_cases rc ON rc.transaction_id = t.id
WHERE t.deposit_route_id IS NULL
ORDER BY t.created_at;

-- One row per chain: cursor position, cursor age, and live backlog counts
-- (pending count uses idx_transactions_pending; unrouted uses idx_transactions_unrouted).
CREATE VIEW admin_v_chain_health AS
SELECT c.id AS chain_id, c.name, c.active,
       s.last_processed_height, s.last_processed_block_hash,
       s.sync_status, s.last_error,
       s.updated_at AS cursor_updated_at, now() - s.updated_at AS cursor_age,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.status = 'pending')          AS pending_transfers,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.deposit_route_id IS NULL)    AS unrouted_transfers
FROM chains c
LEFT JOIN chain_sync_status s ON s.chain_id = c.id;

-- Delivery health per endpoint, with the age of the oldest stuck event.
CREATE VIEW admin_v_webhook_health AS
SELECT we.id AS endpoint_id, u.email AS owner_email, we.url, we.active,
       count(*) FILTER (WHERE e.delivery_status = 'pending')   AS pending,
       count(*) FILTER (WHERE e.delivery_status = 'failed')    AS failed,
       count(*) FILTER (WHERE e.delivery_status = 'delivered') AS delivered,
       min(e.created_at) FILTER (WHERE e.delivery_status = 'pending') AS oldest_pending_at
FROM webhook_endpoints we
JOIN users u ON u.id = we.user_id
LEFT JOIN webhook_events e ON e.webhook_endpoint_id = we.id
GROUP BY we.id, u.email, we.url, we.active;

-- Confirmed volume by chain/asset over the trailing 24h (amount_raw is base
-- units — divide by 10^assets.decimals at the edge).
CREATE VIEW admin_v_daily_volume AS
SELECT c.name AS chain, a.symbol,
       count(*)          AS transfers_24h,
       sum(t.amount_raw) AS volume_raw_24h
FROM transactions t
JOIN chains c ON c.id = t.chain_id
JOIN assets a ON a.id = t.asset_id
WHERE t.status = 'confirmed' AND t.created_at > now() - interval '24 hours'
GROUP BY c.name, a.symbol;

-- ============================================================== 7. VIEW PRIVILEGES
-- Explicitly grant SELECT on existing tables and these newly created operational views 
-- to your runtime service accounts before finalizing the migration up block.
GRANT SELECT ON ALL TABLES IN SCHEMA public TO svc_api, svc_admin, svc_webhook;
GRANT SELECT ON admin_v_reconciliation_queue, admin_v_chain_health, admin_v_webhook_health, admin_v_daily_volume TO svc_api, svc_admin;

-- migrate:down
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

DROP FUNCTION IF EXISTS enforce_chain_rules();
DROP FUNCTION IF EXISTS set_updated_at();
DROP FUNCTION IF EXISTS forbid_audit_mutation();

