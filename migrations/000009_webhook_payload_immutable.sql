-- migrate:up
-- FR-WHK-2: retries must resend identical bytes. Mirrors admin_audit_log's
-- append-only trigger (000001) — makes payload immutability true by
-- construction, not just by the empirical byte-compare test (WHK-1).
-- delivery bookkeeping (delivery_status, retry_count, next_retry_at,
-- last_attempted_at, delivered_at) is explicitly NOT covered — that's
-- meant to change on every delivery attempt.
CREATE OR REPLACE FUNCTION forbid_webhook_payload_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.payload IS DISTINCT FROM OLD.payload THEN
        RAISE EXCEPTION 'webhook_events.payload is immutable once enqueued (FR-WHK-2)'
            USING ERRCODE = 'triggered_action_exception';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_webhook_events_payload_immutable
    BEFORE UPDATE OF payload ON webhook_events
    FOR EACH ROW EXECUTE FUNCTION forbid_webhook_payload_mutation();

-- migrate:down
DROP TRIGGER IF EXISTS trg_webhook_events_payload_immutable ON webhook_events;
DROP FUNCTION IF EXISTS forbid_webhook_payload_mutation();
