-- migrate:up

-- assets had no created_at column — added here because the unverified-asset
-- policy (below) makes "how long has this sat unreviewed" a real
-- operational question once real ingest traffic starts auto-provisioning
-- rows, same reasoning as admin_v_reconciliation_queue's oldest-first
-- ordering for unrouted transfers. Write-once column; no updated_at
-- trigger needed since nothing here ever updates an existing asset row's
-- identity fields after insert.
ALTER TABLE assets ADD COLUMN created_at TIMESTAMPTZ NOT NULL DEFAULT now();

-- FR-AST-2: explicit decimals. All Stellar assets use 7 decimal places —
-- this is a Stellar protocol constant (every asset amount is a signed
-- 64-bit integer scaled by 10^7), not a per-asset lookup, so both the seed
-- rows here and any future auto-provisioned row (see ING-7 unknown-asset
-- policy) can state it with certainty rather than guess.
INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
SELECT id, 'XLM', NULL, 7, true FROM chains WHERE name = 'stellar'
ON CONFLICT (chain_id, symbol, contract_or_issuer) DO NOTHING;

-- USDC on Stellar mainnet, issued by Circle. Verified against Horizon's
-- live /assets endpoint via Stellar's own developer documentation
-- (https://developers.stellar.org/docs/tools/lab/api-explorer/horizon-endpoint),
-- not invented — seeding a wrong issuer address here would silently
-- misattribute real customer funds.
INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals, active)
SELECT id, 'USDC', 'GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN', 7, true
FROM chains WHERE name = 'stellar'
ON CONFLICT (chain_id, symbol, contract_or_issuer) DO NOTHING;

-- ING-7 unknown-asset policy: "record-and-flag." Since transactions.asset_id
-- is NOT NULL with a composite FK into assets, an unrecognized asset can't
-- be recorded without an assets row to point at — so "flag" means
-- auto-provisioning the asset row itself as active=false (unreviewed),
-- not flagging the transfer. This view surfaces exactly those rows for ops,
-- mirroring admin_v_reconciliation_queue's existing pattern for unrouted
-- transfers.
CREATE VIEW admin_v_unverified_assets AS
SELECT a.id AS asset_id, c.name AS chain, a.symbol, a.contract_or_issuer,
       a.decimals, a.created_at,
       now() - a.created_at AS age,
       count(t.id) AS transfer_count,
       sum(t.amount_raw) AS volume_raw
FROM assets a
JOIN chains c ON c.id = a.chain_id
LEFT JOIN transactions t ON t.asset_id = a.id
WHERE a.active = false
GROUP BY a.id, c.name, a.symbol, a.contract_or_issuer, a.decimals, a.created_at
ORDER BY a.created_at;

GRANT SELECT ON admin_v_unverified_assets TO svc_api, svc_admin;

-- migrate:down
DROP VIEW IF EXISTS admin_v_unverified_assets;
DELETE FROM assets WHERE symbol = 'USDC' AND contract_or_issuer = 'GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN';
DELETE FROM assets WHERE symbol = 'XLM' AND contract_or_issuer IS NULL
  AND chain_id = (SELECT id FROM chains WHERE name = 'stellar');
ALTER TABLE assets DROP COLUMN created_at;
