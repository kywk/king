CREATE TABLE king_group_rule (
    environment_id bigint NOT NULL REFERENCES environment,
    issuer text NOT NULL,
    group_name text NOT NULL,
    PRIMARY KEY (environment_id, issuer, group_name)
);

-- Only verified ID token memberships approved for a specific slug enter the session.
ALTER TABLE session ADD COLUMN approved_groups jsonb NOT NULL DEFAULT '{}';

CREATE VIEW session_grant AS
    SELECT s.id AS session_id, s.principal_id, a.environment_id
    FROM session s JOIN active_grant a ON a.principal_id=s.principal_id
    UNION
    SELECT s.id, s.principal_id, g.environment_id
    FROM session s JOIN principal p ON p.id=s.principal_id
    JOIN king_group_rule g ON g.issuer=p.issuer
    JOIN environment e ON e.id=g.environment_id
    WHERE e.enabled AND p.disabled_at IS NULL AND (s.approved_groups -> e.slug) ? g.group_name;
