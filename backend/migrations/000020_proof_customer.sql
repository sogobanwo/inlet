-- migrate:up
-- A proof now also says which customer (wallet) was credited. Both values are
-- copied here when the batch closes, because the proof must keep matching what
-- was published. No foreign key, for the same reason. NULL on older proofs.
ALTER TABLE merkle_proofs
    ADD COLUMN customer_id UUID,
    ADD COLUMN salt VARCHAR(64),
    ADD CONSTRAINT merkle_proofs_customer_and_salt CHECK ((customer_id IS NULL) = (salt IS NULL));

-- Deposits still held for review have no customer yet. Take them out of the
-- open batch; they join a later one once credited.
WITH released AS (
    UPDATE transactions t
    SET merkle_batch_id = NULL
    FROM merkle_batches b
    WHERE b.id = t.merkle_batch_id AND b.status = 'open' AND t.deposit_route_id IS NULL
    RETURNING b.id AS batch_id
)
UPDATE merkle_batches b
SET tx_count = b.tx_count - r.n
FROM (SELECT batch_id, count(*) AS n FROM released GROUP BY batch_id) r
WHERE b.id = r.batch_id;

-- migrate:down
ALTER TABLE merkle_proofs
    DROP CONSTRAINT IF EXISTS merkle_proofs_customer_and_salt,
    DROP COLUMN IF EXISTS salt,
    DROP COLUMN IF EXISTS customer_id;
