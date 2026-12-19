ALTER TABLE workspace_grant DROP CONSTRAINT workspace_grant_scope_check,
    ADD CONSTRAINT workspace_grant_scope_check CHECK (
        scope IN ('workspaces','ca_certificates','iam') OR
        scope ~ '^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$'
    );
