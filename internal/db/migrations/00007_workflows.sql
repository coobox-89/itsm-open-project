-- +goose Up
-- ITIL workflows: four ticket types, each with its own stages. The stage is
-- the step of the workflow; status stays the lifecycle (new, in_progress,
-- pending, resolved, closed) that drives the SLA clock and the list views.
ALTER TABLE tickets DROP CONSTRAINT tickets_type_check;
ALTER TABLE tickets ADD CONSTRAINT tickets_type_check CHECK (type IN ('incident', 'request', 'problem', 'change'));

ALTER TABLE tickets ADD COLUMN stage text NOT NULL DEFAULT 'new' CHECK (stage ~ '^[a-z_0-9]{1,30}$');
UPDATE tickets SET stage = CASE
    WHEN status = 'new' THEN 'new'
    WHEN status = 'pending' THEN 'waiting'
    WHEN status = 'closed' THEN 'closed'
    WHEN type = 'request' AND status = 'in_progress' THEN 'fulfillment'
    WHEN type = 'request' AND status = 'resolved' THEN 'fulfilled'
    WHEN status = 'in_progress' THEN 'l1'
    ELSE 'resolved' END;

ALTER TABLE ticket_status_events ADD COLUMN stage text;

-- Lists and saved views can be limited to one type.
ALTER TABLE saved_views ADD COLUMN type text NOT NULL DEFAULT '';
CREATE INDEX tickets_tenant_type ON tickets (tenant_id, type, created_at DESC);

-- Codes of the new types are searchable too.
ALTER TABLE tickets DROP COLUMN search_text;
ALTER TABLE tickets ADD COLUMN search_text text GENERATED ALWAYS AS (
    translate(lower(
        CASE type WHEN 'request' THEN 'REQ-' WHEN 'problem' THEN 'PRB-' WHEN 'change' THEN 'CHG-' ELSE 'INC-' END ||
        number::text || ' ' || title || ' ' || requester || ' ' || assignee || ' ' || category || ' ' || description),
        'àáâäèéêëìíîïòóôöùúûü', 'aaaaeeeeiiiioooouuuu')
) STORED;

-- The swarm of a ticket: the experts working it together with the owner
-- (the assignee), used when the tenant runs the swarming model.
CREATE TABLE ticket_swarm (
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    ticket_id  uuid NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    member     text NOT NULL CHECK (length(member) BETWEEN 1 AND 120),
    added_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (ticket_id, member)
);

ALTER TABLE ticket_swarm ENABLE ROW LEVEL SECURITY;
ALTER TABLE ticket_swarm FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ticket_swarm
    USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON ticket_swarm TO itsm_app;

-- +goose Down
DROP TABLE ticket_swarm;
ALTER TABLE tickets DROP COLUMN search_text;
ALTER TABLE tickets ADD COLUMN search_text text GENERATED ALWAYS AS (
    translate(lower(
        CASE type WHEN 'request' THEN 'REQ-' ELSE 'INC-' END || number::text || ' ' || title || ' ' ||
        requester || ' ' || assignee || ' ' || category || ' ' || description),
        'àáâäèéêëìíîïòóôöùúûü', 'aaaaeeeeiiiioooouuuu')
) STORED;
DROP INDEX tickets_tenant_type;
ALTER TABLE saved_views DROP COLUMN type;
ALTER TABLE ticket_status_events DROP COLUMN stage;
ALTER TABLE tickets DROP COLUMN stage;
DELETE FROM tickets WHERE type IN ('problem', 'change');
ALTER TABLE tickets DROP CONSTRAINT tickets_type_check;
ALTER TABLE tickets ADD CONSTRAINT tickets_type_check CHECK (type IN ('incident', 'request'));
