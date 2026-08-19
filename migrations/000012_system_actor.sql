-- migrate:up
-- The system actor lets automated processes (ING-7's asset auto-
-- provisioning today; future ingester/dispatcher-originated writes) satisfy
-- admin_audit_log.admin_user_id's NOT NULL constraint without a human
-- staff member attached to the action. No password_hash — this actor can
-- never log in via POST /admin/login; it exists purely as an audit
-- attribution target for internal system actions.
INSERT INTO admin_users (email, display_name, role, active)
VALUES ('system@internal.inlet', 'System (automated)', 'read_only', true)
ON CONFLICT (email) DO NOTHING;

-- migrate:down
DELETE FROM admin_users WHERE email = 'system@internal.inlet';
