-- +goose Up
-- Similar tickets: a full-text index of every ticket, always; and, where
-- the pgvector extension can be installed (Supabase, most managed
-- PostgreSQL), the embeddings computed by the AI provider for semantic
-- search. Without pgvector Alveo keeps using the full-text index.

ALTER TABLE tickets ADD COLUMN search tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('italian', coalesce(title, '')), 'A') ||
    setweight(to_tsvector('italian', coalesce(description, '')), 'B')
) STORED;
CREATE INDEX tickets_search ON tickets USING gin (search);

-- +goose StatementBegin
DO $$
BEGIN
    BEGIN
        CREATE EXTENSION IF NOT EXISTS vector;
    EXCEPTION WHEN OTHERS THEN
        RAISE NOTICE 'pgvector not available: similar tickets use full-text search';
        RETURN;
    END;
    CREATE TABLE ticket_embeddings (
        ticket_id   uuid PRIMARY KEY REFERENCES tickets(id) ON DELETE CASCADE,
        tenant_id   uuid NOT NULL REFERENCES tenants(id),
        model       text NOT NULL,
        source_hash text NOT NULL,
        embedding   vector NOT NULL,
        updated_at  timestamptz NOT NULL DEFAULT now()
    );
    CREATE INDEX ticket_embeddings_tenant ON ticket_embeddings (tenant_id, model);
    ALTER TABLE ticket_embeddings ENABLE ROW LEVEL SECURITY;
    ALTER TABLE ticket_embeddings FORCE ROW LEVEL SECURITY;
    CREATE POLICY tenant_isolation ON ticket_embeddings
        USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
        WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
    GRANT SELECT, INSERT, UPDATE, DELETE ON ticket_embeddings TO itsm_app;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS ticket_embeddings;
DROP INDEX tickets_search;
ALTER TABLE tickets DROP COLUMN search;
