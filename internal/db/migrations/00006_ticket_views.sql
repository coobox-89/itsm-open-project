-- +goose Up
-- Ticket lists that page and search on the server: the default order
-- (newest first) and the "recently updated" order read an index each.
CREATE INDEX tickets_tenant_created ON tickets (tenant_id, created_at DESC, id DESC);
CREATE INDEX tickets_tenant_updated ON tickets (tenant_id, updated_at DESC, id DESC);

-- The searchable text of a ticket (code, title, people, category,
-- description), lowercased and without the accents of Italian, kept by the
-- database so a search reads one column instead of rebuilding it per row.
ALTER TABLE tickets ADD COLUMN search_text text GENERATED ALWAYS AS (
    translate(lower(
        CASE type WHEN 'request' THEN 'REQ-' ELSE 'INC-' END || number::text || ' ' || title || ' ' ||
        requester || ' ' || assignee || ' ' || category || ' ' || description),
        'àáâäèéêëìíîïòóôöùúûü', 'aaaaeeeeiiiioooouuuu')
) STORED;

-- Saved views: a person's own named filter, search and order on the list.
CREATE TABLE saved_views (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    view       text NOT NULL,
    q          text NOT NULL DEFAULT '' CHECK (length(q) <= 200),
    sort       text NOT NULL DEFAULT 'recent',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, user_id, name)
);

ALTER TABLE saved_views ENABLE ROW LEVEL SECURITY;
ALTER TABLE saved_views FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON saved_views
    USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON saved_views TO itsm_app;

-- +goose Down
DROP TABLE saved_views;
ALTER TABLE tickets DROP COLUMN search_text;
DROP INDEX tickets_tenant_updated;
DROP INDEX tickets_tenant_created;
