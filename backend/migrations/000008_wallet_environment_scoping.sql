-- migrate:up
ALTER TABLE wallets ADD COLUMN environment VARCHAR(20) NOT NULL DEFAULT 'sandbox'
  CHECK (environment IN ('sandbox', 'production'));

-- migrate:down
ALTER TABLE wallets DROP COLUMN IF EXISTS environment;
