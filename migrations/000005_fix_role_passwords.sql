-- migrations/000005_fix_role_passwords.sql

-- migrate:up
-- 000001 and 000002 created these same four roles with two DIFFERENT sets
-- of passwords. Because 000001 runs first and CREATE ROLE ... IF NOT EXISTS
-- in 000002 then sees the role already exists, 000002's passwords never
-- actually took effect -- the roles silently kept 000001's passwords, which
-- don't match what docker-compose.yml's service blocks authenticate with.
-- ALTER ROLE is unconditionally idempotent (safe to reapply), unlike
-- CREATE ROLE, so this brings the real DB state in line with what every
-- service container has always expected.
ALTER ROLE svc_api WITH PASSWORD 'api_secret_change_me';
ALTER ROLE svc_ingester WITH PASSWORD 'ingester_secret_change_me';
ALTER ROLE svc_admin WITH PASSWORD 'admin_secret_change_me';
ALTER ROLE svc_webhook WITH PASSWORD 'webhook_secret_change_me';
-- GRANT permissions so services can actually interact with tables
GRANT USAGE ON SCHEMA public TO svc_api, svc_ingester, svc_admin, svc_webhook, svc_poller;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO svc_api, svc_ingester, svc_admin, svc_webhook, svc_poller;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO svc_api, svc_ingester, svc_admin, svc_webhook, svc_poller;
-- migrate:down
-- No meaningful down: reverting to the old passwords would just reintroduce
-- the mismatch this migration exists to fix.
