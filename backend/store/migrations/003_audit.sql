ALTER TABLE audit_event
    ADD COLUMN workspace_id text,
    ADD COLUMN reason text,
    ADD COLUMN evidence_ref text;

CREATE INDEX audit_own_intents ON audit_event(environment_id, principal_id, event_id DESC)
    WHERE phase = 'intent' AND workspace_id IS NULL;
