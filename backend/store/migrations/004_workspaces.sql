-- Deployment opt-in per target. Administrator alone grants no Enterprise scope.
ALTER TABLE environment ADD COLUMN enterprise_workspaces boolean NOT NULL DEFAULT false;
CREATE TABLE workspace_grant (
    principal_id bigint NOT NULL,
    environment_id bigint NOT NULL,
    scope text NOT NULL CHECK (scope IN ('workspaces','ca_certificates') OR
        scope ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$'),
    PRIMARY KEY (principal_id,environment_id,scope),
    FOREIGN KEY (principal_id,environment_id) REFERENCES grant_binding ON DELETE CASCADE
);
ALTER TABLE preview ADD COLUMN workspace_id uuid;
ALTER TABLE preview ADD COLUMN global_resource text;
-- Keep 003 immutable for installations with a recorded checksum.
DROP INDEX audit_own_intents;
ALTER TABLE audit_event ALTER COLUMN workspace_id TYPE uuid USING workspace_id::uuid;
CREATE INDEX audit_own_intents ON audit_event(environment_id, principal_id, workspace_id, event_id DESC)
    WHERE phase = 'intent';
ALTER TABLE audit_event ADD COLUMN global_resource text;

-- Invalidate outstanding confirmations even after a revoke/regrant.
CREATE FUNCTION king_scope_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE environment SET revision=revision+1
    WHERE id IN (OLD.environment_id,NEW.environment_id);
    RETURN NULL;
END $$;
CREATE TRIGGER workspace_revision AFTER INSERT OR UPDATE OR DELETE ON workspace_grant
FOR EACH ROW EXECUTE FUNCTION king_scope_revision();

CREATE FUNCTION king_workspace_mode_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.revision := OLD.revision + 1;
    RETURN NEW;
END $$;
CREATE TRIGGER workspace_mode_revision BEFORE UPDATE OF enterprise_workspaces ON environment
FOR EACH ROW WHEN (OLD.enterprise_workspaces IS DISTINCT FROM NEW.enterprise_workspaces)
EXECUTE FUNCTION king_workspace_mode_revision();
