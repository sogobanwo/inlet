-- migrate:up
-- Signing out of the staff console ends the session at once.
GRANT DELETE ON admin_sessions TO svc_api;

-- migrate:down
REVOKE DELETE ON admin_sessions FROM svc_api;
