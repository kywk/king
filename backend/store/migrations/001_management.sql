CREATE TABLE principal (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    issuer text NOT NULL, subject text NOT NULL, display_name text NOT NULL,
    disabled_at timestamptz, UNIQUE (issuer, subject)
);
CREATE TABLE environment (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug text NOT NULL UNIQUE CHECK (slug ~ '^[a-z][a-z0-9-]{0,62}$'),
    display_name text NOT NULL, base_url text NOT NULL,
    is_production boolean NOT NULL, secret_ref text NOT NULL,
    enabled boolean NOT NULL, revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0)
);
CREATE TABLE grant_binding (
    principal_id bigint NOT NULL REFERENCES principal,
    environment_id bigint NOT NULL REFERENCES environment,
    role text NOT NULL CHECK (role = 'Administrator'),
    revoked_at timestamptz,
    PRIMARY KEY (principal_id, environment_id)
);
CREATE VIEW active_grant AS
    SELECT g.principal_id, g.environment_id FROM grant_binding g
    JOIN principal p ON p.id=g.principal_id JOIN environment e ON e.id=g.environment_id
    WHERE g.revoked_at IS NULL AND p.disabled_at IS NULL AND e.enabled AND g.role='Administrator';

CREATE TABLE import_history (
    version bigint PRIMARY KEY, digest bytea NOT NULL, actor text NOT NULL,
    changes jsonb NOT NULL, applied_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE preference (
    principal_id bigint PRIMARY KEY REFERENCES principal,
    page_size integer NOT NULL DEFAULT 25 CHECK (page_size IN (10,25,50,100))
);
CREATE TABLE login_transaction (
    state_hash bytea PRIMARY KEY CHECK (length(state_hash)=32),
    browser_binding bytea NOT NULL CHECK (length(browser_binding)=32),
    nonce_hash bytea NOT NULL CHECK (length(nonce_hash)=32),
    protected_verifier bytea NOT NULL CHECK (length(protected_verifier)>0),
    return_path text NOT NULL, expires_at timestamptz NOT NULL
);
CREATE TABLE session (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token_hash bytea NOT NULL UNIQUE CHECK (length(token_hash)=32),
    principal_id bigint NOT NULL REFERENCES principal,
    csrf_secret_ref text NOT NULL CHECK (csrf_secret_ref<>''),
    last_seen timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL, revoked_at timestamptz
);
CREATE INDEX session_principal ON session(principal_id) WHERE revoked_at IS NULL;
CREATE TABLE preview (
    id_hash bytea PRIMARY KEY CHECK (length(id_hash)=32),
    session_id bigint NOT NULL REFERENCES session,
    environment_id bigint NOT NULL REFERENCES environment, revision bigint NOT NULL,
    key_version text NOT NULL CHECK (key_version<>''),
    request_mac bytea NOT NULL CHECK (length(request_mac)=32),
    before_mac bytea NOT NULL CHECK (length(before_mac)=32),
    expires_at timestamptz NOT NULL DEFAULT (clock_timestamp()+interval '120 seconds'),
    used_at timestamptz
);
CREATE INDEX preview_session ON preview(session_id) WHERE used_at IS NULL;
CREATE TABLE audit_event (
    event_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id text NOT NULL CHECK (request_id ~ '^[A-Za-z0-9_-]{1,128}$'),
    principal_id bigint NOT NULL REFERENCES principal,
    environment_id bigint NOT NULL REFERENCES environment, revision bigint NOT NULL,
    action text NOT NULL CHECK (action ~ '^[A-Za-z0-9_.:-]{1,128}$'),
    resource_id text NOT NULL CHECK (length(resource_id)<=256 AND resource_id ~ '^[A-Za-z0-9_.:-]+$'),
    phase text NOT NULL, outcome text NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (request_id,phase),
    CHECK ((phase='intent' AND outcome='pending') OR
           (phase='result' AND outcome IN ('succeeded','failed','unknown')) OR
           (phase='reconciled' AND outcome IN ('succeeded','failed')))
);
CREATE INDEX audit_environment_time ON audit_event(environment_id,occurred_at);
CREATE INDEX audit_intents ON audit_event(occurred_at) WHERE phase='intent';
REVOKE ALL ON audit_event FROM PUBLIC;
