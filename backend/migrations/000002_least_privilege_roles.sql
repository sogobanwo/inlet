-- migrate:up

-- Create roles only if they don't already exist
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_api') THEN
        CREATE ROLE svc_api WITH LOGIN PASSWORD 'api_secret_change_me';
    END IF;

    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_ingester') THEN
        CREATE ROLE svc_ingester WITH LOGIN PASSWORD 'ingester_secret_change_me';
    END IF;

    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_admin') THEN
        CREATE ROLE svc_admin WITH LOGIN PASSWORD 'admin_secret_change_me';
    END IF;

    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'svc_webhook') THEN
        CREATE ROLE svc_webhook WITH LOGIN PASSWORD 'webhook_secret_change_me';
    END IF;
END
$$;

-- Rest of the script remains exactly the same...
GRANT USAGE ON SCHEMA public TO svc_api, svc_ingester, svc_admin, svc_webhook;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO svc_api, svc_ingester, svc_admin, svc_webhook;

ALTER TABLE admin_audit_log OWNER TO current_user;

GRANT SELECT, INSERT ON TABLE admin_audit_log TO svc_admin;
GRANT SELECT ON TABLE admin_audit_log TO svc_api;

ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE ON TABLES TO svc_api;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT ON TABLES TO svc_ingester;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE ON TABLES TO svc_webhook;

-- migrate:down
