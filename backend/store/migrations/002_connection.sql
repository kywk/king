ALTER TABLE environment
    ADD COLUMN auth_type text NOT NULL DEFAULT '',
    ADD COLUMN header_name text NOT NULL DEFAULT '',
    ADD COLUMN connection_version bigint NOT NULL DEFAULT 0 CHECK (connection_version >= 0);
