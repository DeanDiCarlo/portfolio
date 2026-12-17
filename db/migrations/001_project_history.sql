CREATE SCHEMA IF NOT EXISTS observatory;
REVOKE ALL ON SCHEMA observatory FROM PUBLIC;

CREATE TABLE IF NOT EXISTS observatory.project_history (
    slug text NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    source_revision text NOT NULL CHECK (source_revision ~ '^[0-9a-f]{40}$'),
    imported_at timestamptz NOT NULL DEFAULT transaction_timestamp(),
    stage text NOT NULL CHECK (stage IN ('Completed Study', 'In Staging', 'Local MVP', 'Discovery', 'Archived', 'Discontinued', 'In development')),
    scope_version integer CHECK (scope_version > 0),
    completion smallint CHECK (completion BETWEEN 0 AND 100),
    frozen boolean NOT NULL,
    PRIMARY KEY (slug, source_revision),
    CHECK (completion IS NULL OR scope_version IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS project_history_recent ON observatory.project_history(slug, imported_at DESC, source_revision DESC);
REVOKE ALL ON observatory.project_history FROM PUBLIC;
