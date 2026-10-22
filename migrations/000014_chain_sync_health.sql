-- migrate:up
-- updated_at is bumped by trigger on EVERY write (error records, halt/resume),
-- so it can't answer "how long since a block committed". This column is
-- written only by AdvanceCursor.
ALTER TABLE chain_sync_status ADD COLUMN cursor_advanced_at TIMESTAMPTZ NOT NULL DEFAULT now();

DROP VIEW IF EXISTS admin_v_chain_health;
CREATE VIEW admin_v_chain_health AS
SELECT c.id AS chain_id, c.name, c.active,
       s.last_processed_height, s.last_processed_block_hash,
       s.sync_status, s.last_error,
       s.cursor_advanced_at AS cursor_updated_at, now() - s.cursor_advanced_at AS cursor_age,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.status = 'pending')       AS pending_transfers,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.deposit_route_id IS NULL) AS unrouted_transfers
FROM chains c
LEFT JOIN chain_sync_status s ON s.chain_id = c.id;
GRANT SELECT ON admin_v_chain_health TO svc_api, svc_admin;

-- migrate:down
DROP VIEW IF EXISTS admin_v_chain_health;
CREATE VIEW admin_v_chain_health AS
SELECT c.id AS chain_id, c.name, c.active,
       s.last_processed_height, s.last_processed_block_hash,
       s.sync_status, s.last_error,
       s.updated_at AS cursor_updated_at, now() - s.updated_at AS cursor_age,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.status = 'pending')       AS pending_transfers,
       (SELECT count(*) FROM transactions t WHERE t.chain_id = c.id AND t.deposit_route_id IS NULL) AS unrouted_transfers
FROM chains c
LEFT JOIN chain_sync_status s ON s.chain_id = c.id;
GRANT SELECT ON admin_v_chain_health TO svc_api, svc_admin;
ALTER TABLE chain_sync_status DROP COLUMN IF EXISTS cursor_advanced_at;

