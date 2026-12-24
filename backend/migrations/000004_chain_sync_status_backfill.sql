-- migrate:up

-- Backfill: baseline (000001) seeds `chains` but never seeded a matching
-- chain_sync_status row, so any chain inserted before this migration has no
-- cursor — the poller's TipHeight correctly errors on this rather than
-- silently defaulting to 0, which is how this gap was actually caught.
INSERT INTO chain_sync_status (chain_id, last_processed_height)
SELECT c.id, 0
FROM chains c
LEFT JOIN chain_sync_status s ON s.chain_id = c.id
WHERE s.chain_id IS NULL;

-- Structural fix, not just a one-time patch: every future chain onboarded
-- via INSERT INTO chains automatically gets a cursor row in the same
-- transaction, so this gap can't recur for EVM/Solana/whatever comes next.
-- Mirrors this schema's existing pattern of trigger-enforced invariants
-- (enforce_chain_rules, set_updated_at) rather than relying on app code to
-- remember a two-step onboarding process.
CREATE OR REPLACE FUNCTION seed_chain_sync_status() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO chain_sync_status (chain_id, last_processed_height)
    VALUES (NEW.id, 0)
    ON CONFLICT (chain_id) DO NOTHING;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_chains_seed_sync_status
    AFTER INSERT ON chains
    FOR EACH ROW EXECUTE FUNCTION seed_chain_sync_status();

-- migrate:down
DROP TRIGGER IF EXISTS trg_chains_seed_sync_status ON chains;
DROP FUNCTION IF EXISTS seed_chain_sync_status();
-- Backfilled rows are intentionally left in place on rollback — deleting
-- them would be destructive to real cursor state if this migration is ever
-- rolled back after the poller has been running against it.
