-- migrate:up
-- Six-digit codes sent by email. The browser holds a random token; the row is
-- found by its hash, and code_hash mixes that token in, so neither the token nor
-- the code can be worked out from this table.
CREATE TABLE business_codes (
    token_hash VARCHAR(64) PRIMARY KEY,
    purpose    VARCHAR(20) NOT NULL CHECK (purpose IN ('signup', 'signin', 'taken')),
    email      VARCHAR(255) NOT NULL,
    member_id  UUID REFERENCES business_members(id) ON DELETE CASCADE,
    signup     JSONB,                         -- the account to create once confirmed
    code_hash  VARCHAR(64) NOT NULL,
    attempts   INT NOT NULL DEFAULT 0,        -- wrong or right, across resends
    sends      INT NOT NULL DEFAULT 1,
    sent_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    CHECK ((purpose = 'signin') = (member_id IS NOT NULL)),
    CHECK ((purpose = 'signup') = (signup IS NOT NULL))
);
CREATE INDEX idx_business_codes_member_id ON business_codes(member_id);
CREATE INDEX idx_business_codes_expires_at ON business_codes(expires_at);

-- Browsers that have confirmed a code, so they aren't asked every time.
CREATE TABLE business_devices (
    token_hash VARCHAR(64) PRIMARY KEY,
    member_id  UUID NOT NULL REFERENCES business_members(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_business_devices_member_id ON business_devices(member_id);
CREATE INDEX idx_business_devices_expires_at ON business_devices(expires_at);

-- What people did in a business. Names are copied, so they outlive the person.
CREATE TABLE business_events (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    actor_name  VARCHAR(100) NOT NULL,
    actor_email VARCHAR(255) NOT NULL,
    action      VARCHAR(50) NOT NULL,
    detail      VARCHAR(400) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_business_events_user_time ON business_events(user_id, created_at DESC);

-- Emails are written in the same transaction as what they are about, then sent
-- by a worker that retries. Bodies hold codes and links, so they are cleared as
-- soon as an email is sent or given up on.
CREATE TABLE email_outbox (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    to_email        VARCHAR(255) NOT NULL,
    subject         VARCHAR(300) NOT NULL,
    body_text       TEXT NOT NULL,
    body_html       TEXT NOT NULL,
    status          VARCHAR(10) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed')),
    attempts        INT NOT NULL DEFAULT 0,
    last_error      TEXT,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL,     -- a late code is worse than none
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_email_outbox_due ON email_outbox(next_attempt_at) WHERE status = 'pending';
CREATE INDEX idx_email_outbox_created_at ON email_outbox(created_at);

-- Inlet's own staff confirm a code every time they sign in.
CREATE TABLE admin_codes (
    token_hash    VARCHAR(64) PRIMARY KEY,
    admin_user_id UUID NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    code_hash     VARCHAR(64) NOT NULL,
    attempts      INT NOT NULL DEFAULT 0,
    sent_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at    TIMESTAMPTZ NOT NULL
);
CREATE INDEX idx_admin_codes_admin_user_id ON admin_codes(admin_user_id);

REVOKE ALL ON business_codes, business_devices, business_events, email_outbox, admin_codes
    FROM svc_ingester, svc_webhook, svc_poller, svc_admin, svc_anchorer, svc_metrics;
GRANT SELECT, INSERT, UPDATE, DELETE ON business_codes, business_devices, email_outbox, admin_codes TO svc_api;
REVOKE UPDATE, DELETE ON business_events FROM svc_api;
GRANT SELECT, INSERT ON business_events TO svc_api;

-- migrate:down
DROP TABLE admin_codes;
DROP TABLE email_outbox;
DROP TABLE business_events;
DROP TABLE business_devices;
DROP TABLE business_codes;
