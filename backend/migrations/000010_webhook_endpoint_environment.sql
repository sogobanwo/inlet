-- migrate:up
ALTER TABLE webhook_endpoints ADD COLUMN environment VARCHAR(20) NOT NULL DEFAULT 'sandbox'
  CHECK (environment IN ('sandbox', 'production'));

-- migrate:down
ALTER TABLE webhook_endpoints DROP COLUMN IF EXISTS environment;
