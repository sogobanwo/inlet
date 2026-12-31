-- name: InsertBusinessCode :exec
INSERT INTO business_codes (token_hash, purpose, email, member_id, signup, code_hash, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: BusinessCodeForUpdate :one
SELECT purpose, email, member_id, signup, code_hash, attempts, sends, sent_at
FROM business_codes WHERE token_hash = $1 AND expires_at > now() FOR UPDATE;

-- name: CountBusinessCodeAttempt :exec
UPDATE business_codes SET attempts = attempts + 1 WHERE token_hash = $1;

-- name: ReplaceBusinessCode :exec
UPDATE business_codes SET code_hash = $2, expires_at = $3, sends = sends + 1, sent_at = now()
WHERE token_hash = $1;

-- name: DeleteBusinessCode :exec
DELETE FROM business_codes WHERE token_hash = $1;

-- name: DeleteExpiredBusinessCodes :exec
-- They are kept for an hour so that CountBusinessCodesSent can see them.
DELETE FROM business_codes WHERE expires_at < now() - interval '1 hour';

-- name: LockBusinessCodes :exec
SELECT pg_advisory_xact_lock(hashtext('business_codes ' || sqlc.arg(email)::text));

-- name: CountBusinessCodesSent :one
-- Sign-ups are counted apart from sign-ins: anyone can start a sign-up with
-- somebody else's email, and that must not lock them out.
SELECT COALESCE(sum(sends), 0)::int FROM business_codes
WHERE email = sqlc.arg(email) AND (purpose = 'signin') = sqlc.arg(is_sign_in)::bool AND sent_at > now() - interval '1 hour';

-- name: InsertBusinessDevice :exec
INSERT INTO business_devices (token_hash, member_id, expires_at) VALUES ($1, $2, $3);

-- name: IsBusinessDevice :one
SELECT EXISTS (
    SELECT 1 FROM business_devices WHERE token_hash = $1 AND member_id = $2 AND expires_at > now()
);

-- name: DeleteBusinessMemberDevices :exec
DELETE FROM business_devices WHERE member_id = $1;

-- name: DeleteExpiredBusinessDevices :exec
DELETE FROM business_devices WHERE expires_at <= now();

-- name: InsertBusinessEvent :exec
INSERT INTO business_events (user_id, actor_name, actor_email, action, detail) VALUES ($1, $2, $3, $4, $5);

-- name: ListBusinessEvents :many
SELECT id, actor_name, actor_email, action, detail, created_at
FROM business_events WHERE user_id = $1 ORDER BY created_at DESC, id LIMIT 100;

-- name: BusinessOwnerEmails :many
SELECT email FROM business_members WHERE user_id = $1 AND role = 'owner';

-- name: UnclaimedBusinessByEmail :one
-- An account staff added, which nobody can sign in to yet.
SELECT u.id, COALESCE(u.org_name, u.email)::text AS business_name
FROM users u
WHERE lower(u.email) = $1::text AND NOT EXISTS (SELECT 1 FROM business_members m WHERE m.user_id = u.id);

-- name: BusinessEmailTaken :one
SELECT (EXISTS (SELECT 1 FROM business_members m WHERE m.email = $1::text)
     OR EXISTS (SELECT 1 FROM users u WHERE lower(u.email) = $1::text))::bool AS taken;

-- name: MoveBusinessContact :exec
-- When the person an account is under leaves, it goes under whoever removed
-- them, and their email is free to use again.
UPDATE users SET email = sqlc.arg(to_email)
WHERE users.id = sqlc.arg(id) AND users.email = sqlc.arg(from_email)
  AND NOT EXISTS (SELECT 1 FROM users other WHERE other.email = sqlc.arg(to_email));

-- name: DeleteExpiredAdminCodes :exec
DELETE FROM admin_codes WHERE expires_at < now() - interval '1 hour';

-- name: CountAdminCodesSent :one
SELECT count(*)::int FROM admin_codes WHERE admin_user_id = $1 AND sent_at > now() - interval '1 hour';

-- name: InsertAdminCode :exec
INSERT INTO admin_codes (token_hash, admin_user_id, code_hash, expires_at) VALUES ($1, $2, $3, $4);

-- name: AdminCodeForUpdate :one
SELECT c.admin_user_id, c.code_hash, c.attempts
FROM admin_codes c JOIN admin_users u ON u.id = c.admin_user_id
WHERE c.token_hash = $1 AND c.expires_at > now() AND u.active FOR UPDATE OF c;

-- name: CountAdminCodeAttempt :exec
UPDATE admin_codes SET attempts = attempts + 1 WHERE token_hash = $1;

-- name: DeleteAdminCode :exec
DELETE FROM admin_codes WHERE token_hash = $1;

-- name: QueueEmail :exec
INSERT INTO email_outbox (to_email, subject, body_text, body_html, expires_at) VALUES ($1, $2, $3, $4, $5);

-- name: ClaimEmails :many
-- Moving next_attempt_at on hides a claimed email from other workers. If this one
-- dies, the email comes due again.
UPDATE email_outbox SET attempts = attempts + 1, next_attempt_at = now() + interval '2 minutes'
WHERE id IN (
    SELECT o.id FROM email_outbox o
    WHERE o.status = 'pending' AND o.next_attempt_at <= now() AND o.expires_at > now()
    ORDER BY o.next_attempt_at LIMIT 10 FOR UPDATE SKIP LOCKED
)
RETURNING id, to_email, subject, body_text, body_html, attempts;

-- name: FinishEmail :exec
UPDATE email_outbox SET status = $2, last_error = $3, body_text = '', body_html = '' WHERE id = $1;

-- name: RetryEmail :exec
UPDATE email_outbox SET last_error = $2, next_attempt_at = $3 WHERE id = $1;

-- name: ExpireEmails :execrows
UPDATE email_outbox SET status = 'failed', body_text = '', body_html = '',
    last_error = 'expired before it could be sent: ' || COALESCE(last_error, 'no attempt')
WHERE status = 'pending' AND expires_at <= now();

-- name: DeleteOldEmails :exec
DELETE FROM email_outbox WHERE created_at < now() - interval '30 days' AND status <> 'pending';
