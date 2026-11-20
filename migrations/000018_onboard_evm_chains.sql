-- migrate:up

-- EVM-4: Onboard Ethereum + Polygon (registry rows, confirmations policy, assets)
-- EVM-2: Block headers tracking for reorg detection and walkback (§4.1, FR-REO-1/2)

-- 1. Onboard chains
INSERT INTO chains (name, chain_type, rpc_endpoint, confirmations_required, supports_memo, block_time_seconds)
VALUES
    ('ethereum', 'evm', 'http://localhost:8545', 12, false, 12),
    ('polygon',  'evm', 'http://localhost:8545', 128, false, 2)
ON CONFLICT (name) DO UPDATE
SET chain_type = EXCLUDED.chain_type,
    confirmations_required = EXCLUDED.confirmations_required,
    supports_memo = EXCLUDED.supports_memo,
    block_time_seconds = EXCLUDED.block_time_seconds;

-- 2. Seed native assets
INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
SELECT id, 'ETH', NULL, 18, true FROM chains WHERE name = 'ethereum'
ON CONFLICT (chain_id, symbol, contract_or_issuer) DO NOTHING;

INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
SELECT id, 'POL', NULL, 18, true FROM chains WHERE name = 'polygon'
ON CONFLICT (chain_id, symbol, contract_or_issuer) DO NOTHING;

-- 3. Seed common verified ERC-20 assets
INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
SELECT id, 'USDC', '0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48', 6, true FROM chains WHERE name = 'ethereum'
ON CONFLICT (chain_id, symbol, contract_or_issuer) DO NOTHING;

INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
SELECT id, 'USDC', '0x3c499c542cef5e3811e1192ce70d8cc03d5c3359', 6, true FROM chains WHERE name = 'polygon'
ON CONFLICT (chain_id, symbol, contract_or_issuer) DO NOTHING;

-- 4. EVM reorg walkback tracking table (§4.1)
CREATE TABLE IF NOT EXISTS chain_block_headers (
    chain_id    UUID NOT NULL REFERENCES chains(id) ON DELETE CASCADE,
    height      BIGINT NOT NULL,
    block_hash  VARCHAR(128) NOT NULL,
    parent_hash VARCHAR(128) NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (chain_id, height)
);

CREATE INDEX IF NOT EXISTS idx_chain_block_headers_hash ON chain_block_headers(chain_id, block_hash);

-- Grants
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_ingester') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE chain_block_headers TO svc_ingester;
    END IF;
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_admin') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE chain_block_headers TO svc_admin;
    END IF;
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_api') THEN
        GRANT SELECT ON TABLE chain_block_headers TO svc_api;
    END IF;
END
$$;

-- migrate:down

DROP TABLE IF EXISTS chain_block_headers;

DELETE FROM assets
WHERE chain_id IN (SELECT id FROM chains WHERE name IN ('ethereum', 'polygon'));

DELETE FROM chains
WHERE name IN ('ethereum', 'polygon');
