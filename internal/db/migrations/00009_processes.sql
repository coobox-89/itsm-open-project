-- +goose Up
-- Processes drawn in the visual designer, one per ticket type and workflow
-- model, and the ITIL fields of every ticket (impact, urgency, root cause,
-- rollback plan...). A process run logs its steps as an automation run
-- without an automation.
ALTER TABLE tickets ADD COLUMN fields jsonb NOT NULL DEFAULT '{}';

CREATE TABLE processes (
    tenant_id  uuid NOT NULL REFERENCES tenants(id),
    type       text NOT NULL CHECK (type IN ('incident', 'request', 'problem', 'change')),
    mode       text NOT NULL CHECK (mode IN ('itil', 'swarming')),
    graph      jsonb NOT NULL,
    updated_by text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, type, mode)
);
ALTER TABLE processes ENABLE ROW LEVEL SECURITY;
ALTER TABLE processes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON processes
    USING (tenant_id = current_setting('app.tenant_id', true)::uuid)
    WITH CHECK (tenant_id = current_setting('app.tenant_id', true)::uuid);
GRANT SELECT, INSERT, UPDATE, DELETE ON processes TO itsm_app;

ALTER TABLE automation_runs ALTER COLUMN automation_id DROP NOT NULL;
ALTER TABLE automation_runs ADD COLUMN process text NOT NULL DEFAULT '';
ALTER TABLE automation_runs ADD CONSTRAINT automation_runs_owner CHECK (automation_id IS NOT NULL OR process <> '');

-- +goose Down
DELETE FROM automation_runs WHERE automation_id IS NULL;
ALTER TABLE automation_runs DROP CONSTRAINT automation_runs_owner;
ALTER TABLE automation_runs DROP COLUMN process;
ALTER TABLE automation_runs ALTER COLUMN automation_id SET NOT NULL;
DROP TABLE processes;
ALTER TABLE tickets DROP COLUMN fields;
