-- +goose Up
-- Conversation on a ticket: replies sent to the requester and internal notes.
CREATE TABLE ticket_comments (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    author     text NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('reply', 'note')),
    body       text NOT NULL CHECK (length(body) BETWEEN 1 AND 20000),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ticket_comments_ticket ON ticket_comments (ticket_id, created_at);

ALTER TABLE ticket_comments ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket_comments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ticket_comments
    USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
GRANT SELECT, INSERT ON ticket_comments TO itsm_app;

-- +goose Down
DROP TABLE ticket_comments;
