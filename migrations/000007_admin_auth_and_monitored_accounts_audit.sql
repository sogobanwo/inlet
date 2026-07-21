-- migrate:up

-- password_hash nullable: existing seeded admins (e.g. smoke_tests.sql's
-- ops@inlet.example) have no password yet — provisioning a real credential
-- is a separate, deliberate ops action, not a side effect of this migration.
ALTER TABLE admin_users ADD COLUMN password_hash TEXT;

-- Mirrors api_keys' established shape exactly: raw token shown once,
-- only its SHA-256 hash stored, looked up by that hash. Sessions expire
-- rather than persisting forever.
CREATE TABLE admin_sessions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    token_hash    VARCHAR(255) UNIQUE NOT NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_admin_sessions_admin_user_id ON admin_sessions(admin_user_id);
-- Supports "delete all expired sessions" cleanup jobs without a full scan.
CREATE INDEX idx_admin_sessions_expires_at ON admin_sessions(expires_at);

GRANT SELECT, INSERT, DELETE ON admin_sessions TO svc_admin;
GRANT SELECT, UPDATE ON admin_users TO svc_admin; -- password_hash set/rotated, last_login_at bumped on login

-- svc_api (the only DB role cmd/api currently runs as) needs write access
-- to actually execute AdminMutationTx — monitored_accounts and
-- admin_audit_log both predate 000002's ALTER DEFAULT PRIVILEGES for
-- svc_api, so neither table inherited it. This is a deliberate, flagged
-- simplification: the stricter design routes admin mutations through
-- svc_admin on a separate connection/binary, which doesn't exist yet.
GRANT INSERT ON TABLE admin_audit_log TO svc_api;
GRANT INSERT, UPDATE ON TABLE monitored_accounts TO svc_api;

-- migrate:down
DROP TABLE IF EXISTS admin_sessions;
ALTER TABLE admin_users DROP COLUMN IF EXISTS password_hash;
