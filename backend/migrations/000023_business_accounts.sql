-- migrate:up
-- Businesses sign up and manage their own team and keys. A business is a row in
-- users: everything it owns already hangs off users.id.
CREATE TABLE business_members (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    email         VARCHAR(255) UNIQUE NOT NULL CHECK (email = lower(email)),
    display_name  VARCHAR(100) NOT NULL,
    password_hash TEXT NOT NULL,
    role          VARCHAR(20) NOT NULL CHECK (role IN ('owner', 'developer', 'viewer')),
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_business_members_user_id ON business_members(user_id);

-- Like admin_sessions: only the token's SHA-256 is stored.
CREATE TABLE business_sessions (
    token_hash VARCHAR(64) PRIMARY KEY,
    member_id  UUID NOT NULL REFERENCES business_members(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_business_sessions_member_id ON business_sessions(member_id);
CREATE INDEX idx_business_sessions_expires_at ON business_sessions(expires_at);

-- One open link per person and business. Using or cancelling it deletes the row.
CREATE TABLE business_invites (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    email      VARCHAR(255) NOT NULL CHECK (email = lower(email)),
    role       VARCHAR(20) NOT NULL CHECK (role IN ('owner', 'developer', 'viewer')),
    token_hash VARCHAR(64) UNIQUE NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, email)
);

-- So people can tell their keys apart. hint is the key's last four characters.
ALTER TABLE api_keys
    ADD COLUMN name VARCHAR(100),
    ADD COLUMN hint VARCHAR(4),
    ADD COLUMN created_by UUID REFERENCES business_members(id) ON DELETE SET NULL;
CREATE INDEX idx_api_keys_created_by ON api_keys(created_by);

-- Default privileges let other services read new tables. Only the API needs these.
REVOKE ALL ON business_members, business_sessions, business_invites
    FROM svc_ingester, svc_webhook, svc_poller, svc_admin, svc_anchorer, svc_metrics;
GRANT SELECT, INSERT, UPDATE, DELETE ON business_members, business_sessions, business_invites TO svc_api;

-- migrate:down
ALTER TABLE api_keys DROP COLUMN created_by, DROP COLUMN hint, DROP COLUMN name;
DROP TABLE business_invites;
DROP TABLE business_sessions;
DROP TABLE business_members;
