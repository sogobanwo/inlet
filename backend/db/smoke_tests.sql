\set ON_ERROR_STOP on

-- ============================================================= fixtures
-- 'ethereum' is seeded by migration 000018 (with supports_memo=false and
-- block_time_seconds=12). Update rpc_endpoint to the smoke-test fixture URL
-- for deterministic tests; all other columns are already correct.
-- Pattern established by: XLM (migration 000006), chain_sync_status (migration 000004).
UPDATE chains SET rpc_endpoint = 'https://eth.example.com' WHERE name = 'ethereum';

INSERT INTO users (email) VALUES ('dev@example.com'), ('second@example.com');
INSERT INTO wallets (user_id, label)
SELECT id, 'customer-1' FROM users WHERE email = 'dev@example.com';
INSERT INTO wallets (user_id, label)
SELECT id, 'customer-2' FROM users WHERE email = 'second@example.com';

-- ETH native asset for 'ethereum' is now seeded by migration 000018 (decimals=18,
-- active=true) -- removed here to avoid a duplicate-key conflict on
-- assets_chain_id_symbol_contract_or_issuer_key. Every later T-check below
-- that looks up "WHERE symbol = 'ETH'" is unaffected by which migration/
-- fixture step created the row.
-- XLM for 'stellar' is now seeded by migration 000006 (with decimals=7,
-- active=true) -- removed here to avoid a duplicate-key conflict on
-- assets_chain_id_symbol_contract_or_issuer_key. Every later T-check below
-- that looks up "WHERE symbol = 'XLM'" is unaffected by which migration/
-- fixture step created the row.

-- T1: duplicate native asset rejected (NULLS NOT DISTINCT)
DO $$ BEGIN
    INSERT INTO assets (chain_id, symbol, contract_or_issuer, decimals)
    SELECT id, 'ETH', NULL, 18 FROM chains WHERE name = 'ethereum';
    RAISE EXCEPTION 'T1 FAILED: duplicate native asset was allowed';
EXCEPTION WHEN unique_violation THEN
    RAISE NOTICE 'T1 OK: duplicate native asset rejected';
END $$;

-- T2: mixed-case EVM account address stored lowercase by trigger
INSERT INTO monitored_accounts (chain_id, address)
SELECT id, '0xAbCdEf1234567890aBcDeF1234567890AbCdEf12' FROM chains WHERE name = 'ethereum';
DO $$
DECLARE v TEXT;
BEGIN
    SELECT address INTO v FROM monitored_accounts
    WHERE chain_id = (SELECT id FROM chains WHERE name = 'ethereum')
      AND lower(address) = lower('0xAbCdEf1234567890aBcDeF1234567890AbCdEf12');
    IF v IS NULL THEN
        RAISE EXCEPTION 'T2 FAILED: inserted account not found';
    ELSIF v = lower(v) THEN
        RAISE NOTICE 'T2 OK: EVM account address stored lowercase (%)', v;
    ELSE
        RAISE EXCEPTION 'T2 FAILED: stored as %', v;
    END IF;
END $$;

-- whole-account route for the ETH account -> customer-1
INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id)
SELECT ma.id, ma.chain_id, w.id
FROM monitored_accounts ma
JOIN chains c ON c.id = ma.chain_id AND c.name = 'ethereum'
JOIN wallets w ON w.label = 'customer-1';

-- T3: cross-chain ASSET mismatch rejected (ethereum tx pointing at a stellar asset)
DO $$
DECLARE eth_chain UUID; ma UUID; xlm UUID;
BEGIN
    SELECT id INTO eth_chain FROM chains WHERE name = 'ethereum';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = eth_chain;
    SELECT id INTO xlm FROM assets WHERE symbol = 'XLM';
    INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash,
                              event_index, from_address, to_address, amount_raw,
                              status, block_height)
    VALUES (eth_chain, ma, xlm, '0xhash1', 0, '0xa', '0xb', 1000, 'confirmed', 100);
    RAISE EXCEPTION 'T3 FAILED: cross-chain asset reference was allowed';
EXCEPTION WHEN foreign_key_violation THEN
    RAISE NOTICE 'T3 OK: cross-chain asset reference rejected';
END $$;

-- T3b: cross-chain ACCOUNT mismatch rejected (stellar tx pointing at the ethereum account)
DO $$
DECLARE stl UUID; ma UUID; xlm UUID;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts
    WHERE chain_id = (SELECT id FROM chains WHERE name = 'ethereum'); -- the ethereum account
    SELECT id INTO xlm FROM assets WHERE symbol = 'XLM';
    INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash,
                              event_index, from_address, to_address, amount_raw,
                              status, block_height)
    VALUES (stl, ma, xlm, 'stlhash1', 0, 'GAAA', 'GBBB', 1000, 'confirmed', 100);
    RAISE EXCEPTION 'T3b FAILED: cross-chain account reference was allowed';
EXCEPTION WHEN foreign_key_violation THEN
    RAISE NOTICE 'T3b OK: cross-chain account reference rejected';
END $$;

-- T4: two transfers sharing one tx_hash both accepted via event_index
DO $$
DECLARE eth_chain UUID; ma UUID; rt UUID; eth UUID;
BEGIN
    SELECT id INTO eth_chain FROM chains WHERE name = 'ethereum';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = eth_chain;
    SELECT id INTO rt FROM deposit_routes WHERE monitored_account_id = ma;
    SELECT id INTO eth FROM assets WHERE symbol = 'ETH';
    INSERT INTO transactions (chain_id, monitored_account_id, deposit_route_id, asset_id,
                              tx_hash, event_index, from_address, to_address, amount_raw,
                              status, block_height)
    VALUES (eth_chain, ma, rt, eth, '0xmulti', 0, '0xAA', '0xBB', 1, 'confirmed', 101),
           (eth_chain, ma, rt, eth, '0xmulti', 1, '0xAA', '0xCC', 2, 'confirmed', 101);
    RAISE NOTICE 'T4 OK: two transfers under one tx_hash accepted';
END $$;

-- T5: closing a batch without a root rejected; with a root accepted
INSERT INTO merkle_batches DEFAULT VALUES;
DO $$ BEGIN
    UPDATE merkle_batches SET status = 'closed', closed_at = now();
    RAISE EXCEPTION 'T5 FAILED: batch closed without a merkle_root';
EXCEPTION WHEN check_violation THEN
    RAISE NOTICE 'T5 OK: close without merkle_root rejected';
END $$;
UPDATE merkle_batches SET status = 'closed', closed_at = now(), merkle_root = repeat('ab', 32);
DO $$ BEGIN RAISE NOTICE 'T5b OK: close with merkle_root accepted'; END $$;

-- T6: mempool-pending tx without block_height allowed; confirmed without one rejected
DO $$
DECLARE eth_chain UUID; ma UUID; eth UUID;
BEGIN
    SELECT id INTO eth_chain FROM chains WHERE name = 'ethereum';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = eth_chain;
    SELECT id INTO eth FROM assets WHERE symbol = 'ETH';
    INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash,
                              from_address, to_address, amount_raw, status)
    VALUES (eth_chain, ma, eth, '0xmempool', '0xa', '0xb', 5, 'pending');
    RAISE NOTICE 'T6 OK: mempool-pending tx without block_height accepted';
END $$;

DO $$
DECLARE eth_chain UUID; ma UUID; eth UUID;
BEGIN
    SELECT id INTO eth_chain FROM chains WHERE name = 'ethereum';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = eth_chain;
    SELECT id INTO eth FROM assets WHERE symbol = 'ETH';
    INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash,
                              from_address, to_address, amount_raw, status)
    VALUES (eth_chain, ma, eth, '0xbad', '0xa', '0xb', 5, 'confirmed');
    RAISE EXCEPTION 'T6b FAILED: confirmed tx without block_height allowed';
EXCEPTION WHEN check_violation THEN
    RAISE NOTICE 'T6b OK: confirmed tx without block_height rejected';
END $$;

-- T7: uint256-max amount fits in NUMERIC(78,0)
DO $$
DECLARE eth_chain UUID; ma UUID; eth UUID;
BEGIN
    SELECT id INTO eth_chain FROM chains WHERE name = 'ethereum';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = eth_chain;
    SELECT id INTO eth FROM assets WHERE symbol = 'ETH';
    INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash,
                              event_index, from_address, to_address, amount_raw,
                              status, block_height)
    VALUES (eth_chain, ma, eth, '0xwhale', 0, '0xa', '0xb',
            115792089237316195423570985008687907853269984665640564039457584007913129639935, -- 2^256 - 1
            'confirmed', 102);
    RAISE NOTICE 'T7 OK: uint256 max value stored without overflow';
END $$;

-- T8: updated_at maintained by trigger
SELECT pg_sleep(0.05);
UPDATE wallets SET label = 'customer-1-renamed' WHERE label = 'customer-1';
DO $$
DECLARE c TIMESTAMPTZ; u TIMESTAMPTZ;
BEGIN
    SELECT created_at, updated_at INTO c, u FROM wallets WHERE label = 'customer-1-renamed';
    IF u > c THEN
        RAISE NOTICE 'T8 OK: updated_at advanced by trigger';
    ELSE
        RAISE EXCEPTION 'T8 FAILED: updated_at not maintained';
    END IF;
END $$;
UPDATE wallets SET label = 'customer-1' WHERE label = 'customer-1-renamed';

-- T9: reorg flow — confirmed row orphaned, then re-mined in place at a new height/hash
DO $$
DECLARE eth_chain UUID; ma UUID; eth UUID; h BIGINT; bh TEXT; st TEXT;
BEGIN
    SELECT id INTO eth_chain FROM chains WHERE name = 'ethereum';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = eth_chain;
    SELECT id INTO eth FROM assets WHERE symbol = 'ETH';
    INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
                              from_address, to_address, amount_raw, status, block_height, block_hash)
    VALUES (eth_chain, ma, eth, '0xreorg', 0, '0xa', '0xb', 7, 'confirmed', 200, '0xblocka');
    UPDATE transactions SET status = 'orphaned' WHERE tx_hash = '0xreorg';
    UPDATE transactions SET status = 'confirmed', block_height = 201, block_hash = '0xblockb', confirmations = 0
    WHERE tx_hash = '0xreorg';
    SELECT block_height, block_hash, status INTO h, bh, st FROM transactions WHERE tx_hash = '0xreorg';
    IF st = 'confirmed' AND h = 201 AND bh = '0xblockb' THEN
        RAISE NOTICE 'T9 OK: reorged tx orphaned then re-mined in place (block % / %)', h, bh;
    ELSE
        RAISE EXCEPTION 'T9 FAILED: % / % / %', st, h, bh;
    END IF;
END $$;

-- fixtures: shared Stellar custodial account + whole-account route for customer-1
INSERT INTO monitored_accounts (chain_id, address)
SELECT id, 'GA7QYNF7SOWQ3GLR2BGMZEHXAVIRZA4KVWLTJJFC7MGXUA74P7UJVSGZ'
FROM chains WHERE name = 'stellar';

INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id)
SELECT ma.id, ma.chain_id, w.id
FROM monitored_accounts ma
JOIN chains c ON c.id = ma.chain_id AND c.name = 'stellar'
JOIN wallets w ON w.label = 'customer-1';

-- T10: Stellar fee-bump — transfer findable by outer hash; strkey casing untouched
DO $$
DECLARE stl UUID; ma UUID; rt UUID; xlm UUID; n INT; addr TEXT;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO rt FROM deposit_routes WHERE monitored_account_id = ma AND memo IS NULL;
    SELECT id INTO xlm FROM assets WHERE symbol = 'XLM';
    SELECT address INTO addr FROM monitored_accounts WHERE id = ma;
    IF addr <> 'GA7QYNF7SOWQ3GLR2BGMZEHXAVIRZA4KVWLTJJFC7MGXUA74P7UJVSGZ' THEN
        RAISE EXCEPTION 'T10 FAILED: non-EVM address was rewritten to %', addr;
    END IF;
    INSERT INTO transactions (chain_id, monitored_account_id, deposit_route_id, asset_id,
                              tx_hash, event_index, from_address, to_address, amount_raw,
                              status, block_height, outer_tx_hash)
    VALUES (stl, ma, rt, xlm, 'innerhash01', 0, 'GAAA', 'GBBB', 10000000, 'confirmed', 5000, 'outerhash01');
    SELECT count(*) INTO n FROM transactions WHERE chain_id = stl AND outer_tx_hash = 'outerhash01';
    IF n = 1 THEN
        RAISE NOTICE 'T10 OK: fee-bump transfer findable by outer_tx_hash; strkey casing preserved';
    ELSE
        RAISE EXCEPTION 'T10 FAILED: outer hash lookup returned % rows', n;
    END IF;
END $$;

-- T11: memo rejected on a chain without memo support (trigger, not table CHECK —
-- memo_type is supplied so the row-level CHECK passes and only the trigger can object)
DO $$
DECLARE eth_chain UUID; ma UUID; w UUID;
BEGIN
    SELECT id INTO eth_chain FROM chains WHERE name = 'ethereum';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = eth_chain;
    SELECT id INTO w FROM wallets WHERE label = 'customer-2';
    INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id, memo_type, memo)
    VALUES (ma, eth_chain, w, 'id', '42');
    RAISE EXCEPTION 'T11 FAILED: memo route accepted on memo-less chain';
EXCEPTION WHEN check_violation THEN
    RAISE NOTICE 'T11 OK: memo route on memo-less chain rejected by trigger';
END $$;

-- T12: memo multiplexing — two wallets share one custodial account via distinct memos
DO $$
DECLARE stl UUID; ma UUID; w1 UUID; w2 UUID;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO w1 FROM wallets WHERE label = 'customer-1';
    SELECT id INTO w2 FROM wallets WHERE label = 'customer-2';
    INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id, memo_type, memo)
    VALUES (ma, stl, w1, 'id', '1001'),
           (ma, stl, w2, 'id', '1002');
    RAISE NOTICE 'T12 OK: two wallets share one account via distinct memos';
END $$;

-- T12b: duplicate (account, memo) claim rejected
DO $$
DECLARE stl UUID; ma UUID; w2 UUID;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO w2 FROM wallets WHERE label = 'customer-2';
    INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id, memo_type, memo)
    VALUES (ma, stl, w2, 'id', '1001');
    RAISE EXCEPTION 'T12b FAILED: duplicate (account, memo) claim accepted';
EXCEPTION WHEN unique_violation THEN
    RAISE NOTICE 'T12b OK: duplicate (account, memo) claim rejected';
END $$;

-- T12c: only one whole-account (memo IS NULL) route per account
-- (customer-1's whole-account route already exists from the T10 fixtures)
DO $$
DECLARE stl UUID; ma UUID; w2 UUID;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO w2 FROM wallets WHERE label = 'customer-2';
    INSERT INTO deposit_routes (monitored_account_id, chain_id, wallet_id)
    VALUES (ma, stl, w2);
    RAISE EXCEPTION 'T12c FAILED: second whole-account route accepted';
EXCEPTION WHEN unique_violation THEN
    RAISE NOTICE 'T12c OK: NULLS NOT DISTINCT blocks a second whole-account route';
END $$;

-- T13: memo without memo_type rejected on transactions (row CHECK)
DO $$
DECLARE stl UUID; ma UUID; xlm UUID;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO xlm FROM assets WHERE symbol = 'XLM';
    INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
                              from_address, to_address, amount_raw, status, block_height, memo)
    VALUES (stl, ma, xlm, 'memotest01', 0, 'GAAA', 'GBBB', 1, 'confirmed', 5001, '1001');
    RAISE EXCEPTION 'T13 FAILED: memo without memo_type accepted';
EXCEPTION WHEN check_violation THEN
    RAISE NOTICE 'T13 OK: memo without memo_type rejected';
END $$;

-- T13b: routed memo deposit — ingester matched memo 1001 to customer-1's route
DO $$
DECLARE stl UUID; ma UUID; rt UUID; xlm UUID; n INT;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO rt FROM deposit_routes WHERE monitored_account_id = ma AND memo = '1001';
    SELECT id INTO xlm FROM assets WHERE symbol = 'XLM';
    INSERT INTO transactions (chain_id, monitored_account_id, deposit_route_id, asset_id,
                              tx_hash, event_index, from_address, to_address, amount_raw,
                              status, block_height, memo_type, memo)
    VALUES (stl, ma, rt, xlm, 'memotest02', 0, 'GAAA', 'GBBB', 25000000, 'confirmed', 5002, 'id', '1001');
    SELECT count(*) INTO n FROM transactions WHERE chain_id = stl AND memo = '1001' AND deposit_route_id = rt;
    IF n = 1 THEN
        RAISE NOTICE 'T13b OK: memo deposit stored, routed, and queryable by memo';
    ELSE
        RAISE EXCEPTION 'T13b FAILED: routed memo lookup returned % rows', n;
    END IF;
END $$;

-- T14: unrouted deposit (unknown memo) recorded with deposit_route_id NULL and
-- visible in the reconciliation queue — no catch-all row needed
DO $$
DECLARE stl UUID; ma UUID; xlm UUID; n INT;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO xlm FROM assets WHERE symbol = 'XLM';
    INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
                              from_address, to_address, amount_raw, status, block_height,
                              memo_type, memo)
    VALUES (stl, ma, xlm, 'memotest03', 0, 'GAAA', 'GBBB', 5000000, 'confirmed', 5003, 'id', '9999');
    SELECT count(*) INTO n FROM transactions WHERE chain_id = stl AND deposit_route_id IS NULL;
    IF n = 1 THEN
        RAISE NOTICE 'T14 OK: wrong-memo deposit recorded and queued for reconciliation';
    ELSE
        RAISE EXCEPTION 'T14 FAILED: reconciliation queue has % rows', n;
    END IF;
END $$;

-- T14b: ops resolves the unrouted deposit; queue drains
DO $$
DECLARE stl UUID; ma UUID; rt UUID; n INT;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO rt FROM deposit_routes WHERE monitored_account_id = ma AND memo = '1001';
    UPDATE transactions SET deposit_route_id = rt WHERE tx_hash = 'memotest03';
    SELECT count(*) INTO n FROM transactions WHERE chain_id = stl AND deposit_route_id IS NULL;
    IF n = 0 THEN
        RAISE NOTICE 'T14b OK: resolved deposit left the reconciliation queue';
    ELSE
        RAISE EXCEPTION 'T14b FAILED: queue still has % rows', n;
    END IF;
END $$;

-- T15: routes with deposit history cannot be hard-deleted (RESTRICT)...
DO $$
DECLARE stl UUID; ma UUID; rt UUID;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO rt FROM deposit_routes WHERE monitored_account_id = ma AND memo = '1001';
    DELETE FROM deposit_routes WHERE id = rt;
    RAISE EXCEPTION 'T15 FAILED: route with deposit history was deleted';
EXCEPTION WHEN foreign_key_violation THEN
    RAISE NOTICE 'T15 OK: RESTRICT blocks deleting a route with history';
END $$;

-- T15b: ...deactivation is the supported off-boarding path
UPDATE deposit_routes SET active = false
WHERE memo = '1001';
DO $$ BEGIN RAISE NOTICE 'T15b OK: route deactivated instead of deleted'; END $$;

-- ======================================================= admin fixtures
INSERT INTO admin_users (email, display_name, role) VALUES ('ops@inlet.example', 'Ops One', 'ops');

INSERT INTO admin_audit_log (admin_user_id, action, entity_type, entity_id, detail, ip_address)
SELECT a.id, 'user.kyc_update', 'users', u.id, '{"from": "pending", "to": "verified"}', '10.0.0.5'
FROM admin_users a, users u
WHERE a.email = 'ops@inlet.example' AND u.email = 'dev@example.com';

-- T16: audit log rejects UPDATE (append-only trigger)
DO $$ BEGIN
    UPDATE admin_audit_log SET action = 'tampered';
    RAISE EXCEPTION 'T16 FAILED: audit row was updated';
EXCEPTION WHEN triggered_action_exception THEN
    RAISE NOTICE 'T16 OK: audit log UPDATE blocked (append-only)';
END $$;

-- T16b: audit log rejects DELETE
DO $$ BEGIN
    DELETE FROM admin_audit_log;
    RAISE EXCEPTION 'T16b FAILED: audit row was deleted';
EXCEPTION WHEN triggered_action_exception THEN
    RAISE NOTICE 'T16b OK: audit log DELETE blocked (append-only)';
END $$;

-- fixture: a fresh unrouted deposit + an open case on it
DO $$
DECLARE stl UUID; ma UUID; xlm UUID;
BEGIN
    SELECT id INTO stl FROM chains WHERE name = 'stellar';
    SELECT id INTO ma FROM monitored_accounts WHERE chain_id = stl;
    SELECT id INTO xlm FROM assets WHERE symbol = 'XLM';
    INSERT INTO transactions (chain_id, monitored_account_id, asset_id, tx_hash, event_index,
                              from_address, to_address, amount_raw, status, block_height,
                              memo_type, memo)
    VALUES (stl, ma, xlm, 'memotest04', 0, 'GAAA', 'GBBB', 3000000, 'confirmed', 5004, 'id', '8888');
END $$;
INSERT INTO reconciliation_cases (transaction_id)
SELECT id FROM transactions WHERE tx_hash = 'memotest04';

-- T17: resolving a case without resolver/timestamp rejected
DO $$ BEGIN
    UPDATE reconciliation_cases SET status = 'resolved';
    RAISE EXCEPTION 'T17 FAILED: case resolved without resolver';
EXCEPTION WHEN check_violation THEN
    RAISE NOTICE 'T17 OK: terminal case state requires resolver + timestamp';
END $$;

-- T17b: proper resolution accepted
UPDATE reconciliation_cases rc
SET status = 'written_off',
    resolution_note = 'sender unreachable; below refund threshold',
    resolved_at = now(),
    resolved_by_admin_id = (SELECT id FROM admin_users WHERE email = 'ops@inlet.example')
WHERE rc.transaction_id = (SELECT id FROM transactions WHERE tx_hash = 'memotest04');
DO $$ BEGIN RAISE NOTICE 'T17b OK: case written off with resolver + timestamp'; END $$;

-- T17c: one case per transfer
DO $$ BEGIN
    INSERT INTO reconciliation_cases (transaction_id)
    SELECT id FROM transactions WHERE tx_hash = 'memotest04';
    RAISE EXCEPTION 'T17c FAILED: duplicate case accepted';
EXCEPTION WHEN unique_violation THEN
    RAISE NOTICE 'T17c OK: duplicate case for one transfer rejected';
END $$;

-- T18: admins with history cannot be hard-deleted...
DO $$ BEGIN
    DELETE FROM admin_users WHERE email = 'ops@inlet.example';
    RAISE EXCEPTION 'T18 FAILED: admin with audit/case history deleted';
EXCEPTION WHEN foreign_key_violation THEN
    RAISE NOTICE 'T18 OK: RESTRICT blocks deleting an admin with history';
END $$;

-- T18b: ...deactivation is the off-boarding path
UPDATE admin_users SET active = false WHERE email = 'ops@inlet.example';
DO $$ BEGIN RAISE NOTICE 'T18b OK: admin deactivated instead of deleted'; END $$;
UPDATE admin_users SET active = true WHERE email = 'ops@inlet.example';

-- T19: one cursor row per chain
UPDATE chain_sync_status
SET last_processed_height = 5004, last_processed_block_hash = 'stellarledgerhash'
WHERE chain_id = (SELECT id FROM chains WHERE name = 'stellar');
UPDATE chain_sync_status
SET last_processed_height = 202, last_processed_block_hash = '0xblockb'
WHERE chain_id = (SELECT id FROM chains WHERE name = 'ethereum');
DO $$ BEGIN
    INSERT INTO chain_sync_status (chain_id, last_processed_height)
    SELECT id, 1 FROM chains WHERE name = 'stellar';
    RAISE EXCEPTION 'T19 FAILED: duplicate cursor row accepted';
EXCEPTION WHEN unique_violation THEN
    RAISE NOTICE 'T19 OK: one ingester cursor per chain enforced';
END $$;

-- T19b: cursor updated_at advances on checkpoint write
SELECT pg_sleep(0.05);
UPDATE chain_sync_status SET last_processed_height = last_processed_height + 1;
DO $$
DECLARE bad INT;
BEGIN
    SELECT count(*) INTO bad FROM chain_sync_status WHERE updated_at <= created_at;
    IF bad = 0 THEN
        RAISE NOTICE 'T19b OK: cursor updated_at trigger-maintained';
    ELSE
        RAISE EXCEPTION 'T19b FAILED: % stale updated_at rows', bad;
    END IF;
END $$;

-- webhook fixture for the health view
INSERT INTO webhook_endpoints (user_id, url, signing_secret)
SELECT id, 'https://client.example/hook', 'whsec_test' FROM users WHERE email = 'dev@example.com';
INSERT INTO webhook_events (webhook_endpoint_id, transaction_id, event_type, payload)
SELECT we.id, t.id, 'tx.confirmed', '{"demo": true}'
FROM webhook_endpoints we, transactions t WHERE t.tx_hash = 'memotest02';

-- T20: reconciliation queue view — the four still-unrouted transfers
-- (0xmempool, 0xwhale, 0xreorg, memotest04), oldest first, with case status
DO $$
DECLARE n INT;
BEGIN
    SELECT count(*) INTO n FROM admin_v_reconciliation_queue;
    IF n = 4 THEN
        RAISE NOTICE 'T20 OK: reconciliation queue view shows 4 unrouted transfers';
    ELSE
        RAISE EXCEPTION 'T20 FAILED: queue view returned % rows', n;
    END IF;
END $$;

-- T20b: chain health view — stellar + ethereum + polygon, correct pending backlog for ethereum
-- (ethereum and polygon are seeded by migration 000018; stellar by migration 000001)
DO $$
DECLARE n INT; p BIGINT;
BEGIN
    SELECT count(*) INTO n FROM admin_v_chain_health;
    SELECT pending_transfers INTO p FROM admin_v_chain_health WHERE name = 'ethereum';
    IF n = 3 AND p = 1 THEN
        RAISE NOTICE 'T20b OK: chain health view shows 3 chains, 1 pending on ethereum';
    ELSE
        RAISE EXCEPTION 'T20b FAILED: rows=% eth_pending=%', n, p;
    END IF;
END $$;

-- T20c: webhook health view — one pending event on the endpoint
DO $$
DECLARE p BIGINT;
BEGIN
    SELECT pending INTO p FROM admin_v_webhook_health WHERE url = 'https://client.example/hook';
    IF p = 1 THEN
        RAISE NOTICE 'T20c OK: webhook health view shows 1 pending delivery';
    ELSE
        RAISE EXCEPTION 'T20c FAILED: pending=%', p;
    END IF;
END $$;

-- T20d: daily volume view — one (chain, asset) group per chain
DO $$
DECLARE n INT;
BEGIN
    SELECT count(*) INTO n FROM admin_v_daily_volume;
    IF n = 2 THEN
        RAISE NOTICE 'T20d OK: daily volume view aggregates eth/ETH and stellar/XLM';
    ELSE
        RAISE EXCEPTION 'T20d FAILED: % groups', n;
    END IF;
END $$;
