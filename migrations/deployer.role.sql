-- 1. Create the restricted Service Roles
CREATE ROLE svc_ingester WITH LOGIN PASSWORD 'use_a_secure_vault_secret_ingester';
CREATE ROLE svc_api      WITH LOGIN PASSWORD 'use_a_secure_vault_secret_api';
CREATE ROLE svc_admin    WITH LOGIN PASSWORD 'use_a_secure_vault_secret_admin';
CREATE ROLE svc_webhook  WITH LOGIN PASSWORD 'use_a_secure_vault_secret_webhook';

-- 2. Revoke default public schema privileges (Defensive Baseline)
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO svc_ingester, svc_api, svc_admin, svc_webhook;

-- 3. Ingester: Write-heavy append-only actor for ledger state
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA public TO svc_ingester;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE ON TABLES TO svc_ingester;

-- 4. API / Webhook Read-Only & Trigger Isolation
GRANT SELECT ON ALL TABLES IN SCHEMA public TO svc_api, svc_webhook;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO svc_api, svc_webhook;

-- 5. Admin: Controlled write path (excluding TRUNCATE/DROP via lack of ownership)
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO svc_admin;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO svc_admin;

-- 6. Sequence Privileges (Crucial for UUID / BIGSERIAL insertions)
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO svc_ingester, svc_admin;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO svc_ingester, svc_admin;

-- 7. View Privileges (Explicitly required for Admin Monitoring Surfaces)
GRANT SELECT ON ALL SEQUENCES IN SCHEMA public TO svc_api, svc_admin;
GRANT SELECT ON admin_v_reconciliation_queue, admin_v_chain_health, admin_v_webhook_health, admin_v_daily_volume TO svc_api, svc_admin;
